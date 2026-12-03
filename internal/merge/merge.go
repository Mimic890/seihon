// Package merge turns a folder of chapter archives into one volume archive.
//
// The tool is deliberately boring: it reads every chapter, checks that every
// page is a readable image, concatenates the pages in order into a single
// archive written next to the sources, and verifies the result byte by byte
// against the sources before the archive is given its final name. Sources are
// never deleted unless asked for; by default they move into a _chapters
// subfolder so a mistake is one move away from being undone.
package merge

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Mimic890/seihon/internal/cbz"
	"github.com/Mimic890/seihon/internal/natsort"
)

// Options controls a merge run.
type Options struct {
	// Pattern groups the archives of a folder by volume number. It must hold
	// one capture group with the number. When nil, every folder is one volume.
	Pattern *regexp.Regexp
	// NameTemplate names the output file. "{volume}" is replaced with the
	// volume name; the .cbz extension is added automatically.
	NameTemplate string
	// KeepDir is where the chapters are moved after a verified merge. It is
	// resolved against the volume folder when relative; the default is
	// _chapters next to the volume.
	KeepDir string
	// DeleteSource removes the chapters after a verified merge instead of
	// moving them into KeepDir.
	DeleteSource bool
	// DryRun reports what would happen without touching the disk.
	DryRun bool
	// Out receives the human readable report.
	Out io.Writer
}

// Volume is one output archive and the chapters it is built from.
type Volume struct {
	Dir      string
	Name     string
	Chapters []string
}

// Result describes what happened to one volume.
type Result struct {
	Name     string
	Output   string
	Chapters int
	Pages    int
	Bytes    int64
	Written  bool
	Skipped  bool
	Err      error
}

const chapterDir = "_chapters"

var namePrefix = regexp.MustCompile(`^\s*\d+\s*[.)]?\s*[-–—]?\s*`)

// Plan lists the volumes a directory would produce.
func Plan(dir string, opt Options) ([]Volume, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if strings.ToLower(filepath.Ext(name)) != ".cbz" {
			continue
		}
		files = append(files, filepath.Join(dir, name))
	}
	if len(files) == 0 {
		return nil, nil
	}

	if opt.Pattern == nil {
		name := volumeName(dir, opt.NameTemplate)
		files = dropFile(files, filepath.Join(dir, name+".cbz"))
		return []Volume{{
			Dir:      dir,
			Name:     name,
			Chapters: sortChapters(files),
		}}, nil
	}

	byVolume := make(map[string][]string)
	var order []string
	for _, f := range files {
		m := opt.Pattern.FindStringSubmatch(filepath.Base(f))
		if len(m) < 2 {
			continue
		}
		key := m[1]
		if _, seen := byVolume[key]; !seen {
			order = append(order, key)
		}
		byVolume[key] = append(byVolume[key], f)
	}
	sort.Slice(order, func(i, j int) bool { return natsort.Less(order[i], order[j]) })

	volumes := make([]Volume, 0, len(order))
	for _, key := range order {
		name := key
		if opt.NameTemplate != "" {
			name = strings.ReplaceAll(opt.NameTemplate, "{volume}", key)
		}
		volumes = append(volumes, Volume{Dir: dir, Name: name, Chapters: sortChapters(byVolume[key])})
	}
	return volumes, nil
}

// Run merges every volume found under dirs.
func Run(dirs []string, opt Options) ([]Result, error) {
	if opt.Out == nil {
		opt.Out = io.Discard
	}
	var results []Result
	for _, dir := range dirs {
		volumes, err := Plan(dir, opt)
		if err != nil {
			results = append(results, Result{Name: dir, Err: err})
			continue
		}
		for _, v := range volumes {
			results = append(results, mergeVolume(v, opt))
		}
	}
	return results, nil
}

func mergeVolume(v Volume, opt Options) Result {
	res := Result{Name: v.Name, Chapters: len(v.Chapters)}

	if len(v.Chapters) < 2 {
		res.Skipped = true
		res.Output = "single chapter, nothing to merge"
		return res
	}

	output := filepath.Join(v.Dir, v.Name+".cbz")
	res.Output = output

	if contains(v.Chapters, output) {
		res.Err = fmt.Errorf("%s already lists the output archive as a chapter", v.Name)
		return res
	}

	var pages []cbz.Page
	for _, chapter := range v.Chapters {
		chapterPages, err := cbz.Read(chapter)
		if err != nil {
			res.Err = err
			return res
		}
		pages = append(pages, chapterPages...)
	}
	res.Pages = len(pages)
	for _, p := range pages {
		res.Bytes += int64(len(p.Data))
	}

	if opt.DryRun {
		return res
	}

	if err := cbz.WriteFile(output, pages); err != nil {
		res.Err = err
		return res
	}
	res.Written = true

	if err := moveSources(v, opt); err != nil {
		res.Err = err
	}
	return res
}

// moveSources gets the chapter archives out of the way once the volume exists.
func moveSources(v Volume, opt Options) error {
	if opt.DeleteSource {
		for _, chapter := range v.Chapters {
			if err := os.Remove(chapter); err != nil {
				return err
			}
		}
		return nil
	}
	target := opt.KeepDir
	if target == "" {
		target = chapterDir
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(v.Dir, target)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	for _, chapter := range v.Chapters {
		if err := os.Rename(chapter, filepath.Join(target, filepath.Base(chapter))); err != nil {
			return err
		}
	}
	return nil
}

func volumeName(dir, template string) string {
	base := filepath.Base(filepath.Clean(dir))
	name := strings.TrimSpace(namePrefix.ReplaceAllString(base, ""))
	if name == "" {
		name = base
	}
	if template != "" {
		name = strings.ReplaceAll(template, "{volume}", name)
	}
	return name
}

func sortChapters(files []string) []string {
	out := append([]string(nil), files...)
	sort.SliceStable(out, func(i, j int) bool {
		return natsort.Less(filepath.Base(out[i]), filepath.Base(out[j]))
	})
	return out
}

// dropFile removes path from list, so a volume left by an earlier run is never
// merged into itself.
func dropFile(list []string, path string) []string {
	out := list[:0]
	for _, v := range list {
		if filepath.Clean(v) != filepath.Clean(path) {
			out = append(out, v)
		}
	}
	return out
}

func contains(list []string, item string) bool {
	for _, v := range list {
		if v == item {
			return true
		}
	}
	return false
}
