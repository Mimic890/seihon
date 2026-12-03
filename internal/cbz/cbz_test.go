package cbz

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func jpegPage(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for x := 0; x < 4; x++ {
		for y := 0; y < 4; y++ {
			img.Set(x, y, color.RGBA{R: shade, G: 0, B: 0, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func pngPage(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 3, 3))
	for x := 0; x < 3; x++ {
		for y := 0; y < 3; y++ {
			img.Set(x, y, color.RGBA{G: shade, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

type entry struct {
	name string
	data []byte
}

func writeArchive(t *testing.T, path string, entries []entry) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store})
		if err != nil {
			t.Fatalf("create entry: %v", err)
		}
		if _, err := fw.Write(e.data); err != nil {
			t.Fatalf("write entry: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write archive: %v", err)
	}
}

func TestReadSortsPagesNaturally(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chapter.cbz")
	// Written out of order on purpose: a lexical sort would put 10 before 2.
	writeArchive(t, path, []entry{
		{"10.jpg", jpegPage(t, 10)},
		{"2.jpg", jpegPage(t, 2)},
		{"1.jpg", jpegPage(t, 1)},
	})

	pages, err := Read(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	want := []string{"1.jpg", "2.jpg", "10.jpg"}
	if len(pages) != len(want) {
		t.Fatalf("got %d pages, want %d", len(pages), len(want))
	}
	for i := range want {
		if pages[i].Name != want[i] {
			t.Fatalf("page %d is %s, want %s", i, pages[i].Name, want[i])
		}
	}
}

func TestReadSkipsNonImageEntries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chapter.cbz")
	writeArchive(t, path, []entry{
		{"ComicInfo.xml", []byte("<ComicInfo/>")},
		{"01.jpg", jpegPage(t, 1)},
		{"__MACOSX/._01.jpg", []byte("junk")},
		{".hidden.jpg", jpegPage(t, 2)},
		{"sub/02.png", pngPage(t, 3)},
	})

	pages, err := Read(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2: %+v", len(pages), pages)
	}
}

// TestReadDecodesCP866Names covers archives written on Windows: the names are
// stored in CP866, which is not valid UTF-8 and would otherwise sort as garbage.
func TestReadDecodesCP866Names(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chapter.cbz")

	encode := func(name string) string {
		out, err := charmap.CodePage866.NewEncoder().String(name)
		if err != nil {
			t.Fatalf("encode cp866: %v", err)
		}
		return out
	}
	writeArchive(t, path, []entry{
		{encode("Страница 10.jpg"), jpegPage(t, 10)},
		{encode("Страница 2.jpg"), jpegPage(t, 2)},
	})

	pages, err := Read(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	if pages[0].Name != "Страница 2.jpg" {
		t.Fatalf("names were not decoded and sorted: %q", pages[0].Name)
	}
	if pages[1].Name != "Страница 10.jpg" {
		t.Fatalf("page 2 is %q, want %q", pages[1].Name, "Страница 10.jpg")
	}
}

func TestReadRejectsBrokenImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chapter.cbz")
	writeArchive(t, path, []entry{
		{"01.jpg", jpegPage(t, 1)},
		{"02.jpg", []byte("this is not a jpeg")},
	})

	if _, err := Read(path); err == nil {
		t.Fatal("expected an error for a page that is not an image")
	}
}

func TestReadReportsEmptyArchive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chapter.cbz")
	writeArchive(t, path, []entry{{"ComicInfo.xml", []byte("<ComicInfo/>")}})

	if _, err := Read(path); !errors.Is(err, ErrNoPages) {
		t.Fatalf("got %v, want ErrNoPages", err)
	}
}

func TestWriteStoresPagesWithoutRecompression(t *testing.T) {
	first := Page{Name: "a.jpg", Data: jpegPage(t, 1)}
	second := Page{Name: "b.png", Data: pngPage(t, 2)}
	var buf bytes.Buffer
	if err := Write(&buf, []Page{first, second}); err != nil {
		t.Fatalf("write: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("got %d entries, want 2", len(zr.File))
	}
	if zr.File[0].Method != zip.Store {
		t.Fatalf("page 1 uses method %d, want Store", zr.File[0].Method)
	}
	if zr.File[0].Name != "00001.jpg" || zr.File[1].Name != "00002.png" {
		t.Fatalf("unexpected names %q %q", zr.File[0].Name, zr.File[1].Name)
	}
}

func TestVerifyDetectsReorderedAndMissingPages(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "volume.cbz")
	one := Page{Name: "1.jpg", Data: jpegPage(t, 1)}
	two := Page{Name: "2.jpg", Data: jpegPage(t, 2)}
	if err := WriteFile(path, []Page{one, two}); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := Verify(path, []Page{one, two}); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := Verify(path, []Page{two, one}); err == nil {
		t.Fatal("expected an error for swapped pages")
	}
	if err := Verify(path, []Page{one}); err == nil {
		t.Fatal("expected an error for a missing page")
	}
}

func TestWriteFileMakesTheVolumeWorldReadable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "volume.cbz")
	if err := WriteFile(path, []Page{{Name: "1.jpg", Data: jpegPage(t, 1)}}); err != nil {
		t.Fatalf("write: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o644 {
		t.Fatalf("volume mode is %o, want 644", got)
	}
}

func TestWriteFileLeavesNothingBehindOnFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "volume.cbz")
	if err := WriteFile(path, nil); err == nil {
		t.Fatal("expected an error for an empty page list")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}
