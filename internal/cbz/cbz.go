// Package cbz reads and writes comic book archives (.cbz).
//
// Reading never re-encodes anything: pages are kept as the exact bytes stored
// in the archive and only their order is decided. Writing stores those bytes
// again, so a merged volume is byte-for-byte a concatenation of its chapters.
package cbz

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/Mimic890/seihon/internal/natsort"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

// Page is one image of a comic archive.
type Page struct {
	// Name is the file name inside the source archive.
	Name string
	// Data holds the image bytes exactly as stored.
	Data []byte
	// Sum is the SHA-256 of Data.
	Sum [sha256.Size]byte
}

// ErrNoPages reports an archive that holds no images at all.
var ErrNoPages = errors.New("cbz: archive holds no images")

var pageExts = map[string]string{
	".jpg":  ".jpg",
	".jpeg": ".jpg",
	".png":  ".png",
	".webp": ".webp",
	".gif":  ".gif",
	".bmp":  ".bmp",
	".avif": ".avif",
}

// Read returns the pages of the archive at path in reading order.
//
// Order is decided by the page names when they survive decoding. Archives
// written on Windows often carry names in CP866, which is not valid UTF-8; those
// are decoded before sorting. If a name cannot be decoded at all the archive
// order is trusted instead, because a sort over broken names would scramble
// the volume silently.
func Read(path string) ([]Page, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("cbz: open %s: %w", filepath.Base(path), err)
	}
	defer func() { _ = zr.Close() }()

	type entry struct {
		file  *zip.File
		name  string
		order int
	}
	var entries []entry
	broken := false
	for i, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
		if strings.HasPrefix(name, "__MACOSX/") || strings.HasPrefix(name, ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if _, ok := pageExts[ext]; !ok {
			continue
		}
		clean, ok := decodeName(name)
		if !ok {
			broken = true
		}
		entries = append(entries, entry{file: f, name: clean, order: i})
	}
	if len(entries) == 0 {
		return nil, ErrNoPages
	}

	if !broken {
		sort.SliceStable(entries, func(i, j int) bool {
			if natsort.Less(entries[i].name, entries[j].name) {
				return true
			}
			if natsort.Less(entries[j].name, entries[i].name) {
				return false
			}
			return entries[i].order < entries[j].order
		})
	}

	pages := make([]Page, 0, len(entries))
	for _, e := range entries {
		rc, err := e.file.Open()
		if err != nil {
			return nil, fmt.Errorf("cbz: read %s: %w", e.name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return nil, fmt.Errorf("cbz: read %s: %w", e.name, err)
		}
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			return nil, fmt.Errorf("cbz: %s is not a readable image: %w", e.name, err)
		}
		page := Page{Name: e.name, Data: data}
		page.Sum = sha256.Sum256(data)
		pages = append(pages, page)
	}
	return pages, nil
}

// decodeName returns a UTF-8 name and whether it could be decoded.
func decodeName(name string) (string, bool) {
	if utf8.ValidString(name) {
		return name, true
	}
	decoded, err := charmap.CodePage866.NewDecoder().String(name)
	if err != nil || !utf8.ValidString(decoded) {
		return name, false
	}
	return decoded, true
}

// Write stores pages, in the given order, as a comic archive at w.
// No page is re-encoded: the bytes are copied and the archive is stored
// without compression.
func Write(w io.Writer, pages []Page) error {
	if len(pages) == 0 {
		return ErrNoPages
	}
	zw := zip.NewWriter(w)
	for i, p := range pages {
		ext := pageExts[strings.ToLower(filepath.Ext(p.Name))]
		name := fmt.Sprintf("%05d%s", i+1, ext)
		header := &zip.FileHeader{Name: name, Method: zip.Store}
		fw, err := zw.CreateHeader(header)
		if err != nil {
			return fmt.Errorf("cbz: write %s: %w", name, err)
		}
		if _, err := fw.Write(p.Data); err != nil {
			return fmt.Errorf("cbz: write %s: %w", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("cbz: close archive: %w", err)
	}
	return nil
}

// Verify re-reads the archive at path and checks that it holds exactly the
// expected pages, in the same order. A mismatch means the merge lost, added or
// reordered a page, and the volume must not be published.
func Verify(path string, want []Page) error {
	got, err := Read(path)
	if err != nil {
		return err
	}
	if len(got) != len(want) {
		return fmt.Errorf("verify: %s has %d pages, expected %d", filepath.Base(path), len(got), len(want))
	}
	for i := range want {
		if got[i].Sum != sha256.Sum256(want[i].Data) {
			return fmt.Errorf("verify: %s page %d differs from source %s", filepath.Base(path), i+1, want[i].Name)
		}
	}
	return nil
}

// WriteFile writes pages to path atomically: the archive is built next to the
// target under a temporary name and only renamed when verification passes.
func WriteFile(path string, pages []Page) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".seihon-*.cbz")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if err := Write(tmp, pages); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := Verify(tmpName, pages); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	// CreateTemp leaves 0600 behind; a library file has to be readable by the
	// server that indexes it.
	if err := os.Chmod(path, 0o644); err != nil {
		return err
	}
	return nil
}
