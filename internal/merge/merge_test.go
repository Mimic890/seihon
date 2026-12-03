package merge

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/Mimic890/seihon/internal/cbz"
)

func jpegPage(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for x := 0; x < 4; x++ {
		for y := 0; y < 4; y++ {
			img.Set(x, y, color.RGBA{R: shade, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

type page struct {
	name string
	data []byte
}

func writeChapter(t *testing.T, path string, pages []page) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, p := range pages {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Store})
		if err != nil {
			t.Fatalf("create entry: %v", err)
		}
		if _, err := fw.Write(p.data); err != nil {
			t.Fatalf("write entry: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write chapter: %v", err)
	}
}

func volumeDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	return dir
}

func chapter(t *testing.T, dir, name string, shades ...uint8) string {
	t.Helper()
	path := filepath.Join(dir, name)
	pages := make([]page, 0, len(shades))
	for i, s := range shades {
		pages = append(pages, page{name: "01.jpg", data: jpegPage(t, s)})
		_ = i
	}
	// Name the pages so the reader keeps them in order.
	for i := range pages {
		pages[i].name = string(rune('a'+i)) + ".jpg"
	}
	writeChapter(t, path, pages)
	return path
}

func TestPlanKeepsFolderAsOneVolume(t *testing.T) {
	dir := volumeDir(t, "01. Том 1")
	chapter(t, dir, "01. Глава 1.cbz", 1)
	chapter(t, dir, "02. Глава 2.cbz", 2)
	chapter(t, dir, "10. Глава 10.cbz", 3)

	volumes, err := Plan(dir, Options{})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(volumes) != 1 {
		t.Fatalf("got %d volumes, want 1", len(volumes))
	}
	if volumes[0].Name != "Том 1" {
		t.Fatalf("volume name is %q, want %q", volumes[0].Name, "Том 1")
	}
	want := []string{"01. Глава 1.cbz", "02. Глава 2.cbz", "10. Глава 10.cbz"}
	if len(volumes[0].Chapters) != len(want) {
		t.Fatalf("got %d chapters, want %d", len(volumes[0].Chapters), len(want))
	}
	for i := range want {
		if filepath.Base(volumes[0].Chapters[i]) != want[i] {
			t.Fatalf("chapter %d is %s, want %s", i, filepath.Base(volumes[0].Chapters[i]), want[i])
		}
	}
}

func TestPlanGroupsByVolumeNumber(t *testing.T) {
	dir := volumeDir(t, "series")
	chapter(t, dir, "Title_-_1_-_1.cbz", 1)
	chapter(t, dir, "Title_-_1_-_7.cbz", 2)
	chapter(t, dir, "Title_-_2_-_9.cbz", 3)

	volumes, err := Plan(dir, Options{Pattern: regexp.MustCompile(`_-_(\d+)_-`), NameTemplate: "Том {volume}"})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(volumes) != 2 {
		t.Fatalf("got %d volumes, want 2", len(volumes))
	}
	if volumes[0].Name != "Том 1" || volumes[1].Name != "Том 2" {
		t.Fatalf("unexpected names %q %q", volumes[0].Name, volumes[1].Name)
	}
	if len(volumes[0].Chapters) != 2 {
		t.Fatalf("volume 1 holds %d chapters, want 2", len(volumes[0].Chapters))
	}
}

func TestRunDryRunTouchesNothing(t *testing.T) {
	dir := volumeDir(t, "02. Том 2")
	chapter(t, dir, "01.cbz", 1)
	chapter(t, dir, "02.cbz", 2)

	before := len(mustReadDir(t, dir))
	results, err := Run([]string{dir}, Options{DryRun: true})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 1 || results[0].Written {
		t.Fatalf("dry run wrote something: %+v", results)
	}
	if got := len(mustReadDir(t, dir)); got != before {
		t.Fatalf("directory changed in a dry run: %d entries, was %d", got, before)
	}
}

func TestRunMergesAndKeepsSources(t *testing.T) {
	dir := volumeDir(t, "03. Том 3")
	chapter(t, dir, "01.cbz", 1, 2)
	chapter(t, dir, "02.cbz", 3)

	results, err := Run([]string{dir}, Options{DryRun: false})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("merge failed: %+v", results)
	}
	if !results[0].Written || results[0].Pages != 3 || results[0].Chapters != 2 {
		t.Fatalf("unexpected result: %+v", results[0])
	}

	output := filepath.Join(dir, "Том 3.cbz")
	pages, err := cbz.Read(output)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if len(pages) != 3 {
		t.Fatalf("output holds %d pages, want 3", len(pages))
	}
	if _, err := os.Stat(filepath.Join(dir, "_chapters", "01.cbz")); err != nil {
		t.Fatalf("source was not moved to _chapters: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "01.cbz")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("source is still in the volume folder")
	}
}

func TestRunSkipsSingleChapter(t *testing.T) {
	dir := volumeDir(t, "04. Том 4")
	chapter(t, dir, "01.cbz", 1)

	results, err := Run([]string{dir}, Options{DryRun: false})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 1 || !results[0].Skipped {
		t.Fatalf("expected a skip, got %+v", results)
	}
	if _, err := os.Stat(filepath.Join(dir, "Том 4.cbz")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a volume was written for a single chapter")
	}
}

func TestRunFailsOnBrokenChapterAndWritesNothing(t *testing.T) {
	dir := volumeDir(t, "05. Том 5")
	chapter(t, dir, "01.cbz", 1)
	writeChapter(t, filepath.Join(dir, "02.cbz"), []page{{name: "01.jpg", data: []byte("broken")}})

	results, err := Run([]string{dir}, Options{DryRun: false})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("expected an error, got %+v", results)
	}
	entries := mustReadDir(t, dir)
	for _, e := range entries {
		if filepath.Ext(e) == ".cbz" && e == "Том 5.cbz" {
			t.Fatal("a broken volume was written")
		}
	}
}

func TestRunIgnoresItsOwnOutput(t *testing.T) {
	dir := volumeDir(t, "06. Том 6")
	chapter(t, dir, "01.cbz", 1)
	chapter(t, dir, "02.cbz", 2)
	// A previous run left the merged volume next to the chapters.
	if err := os.WriteFile(filepath.Join(dir, "Том 6.cbz"), []byte("old"), 0o644); err != nil {
		t.Fatalf("seed output: %v", err)
	}

	volumes, err := Plan(dir, Options{})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	for _, c := range volumes[0].Chapters {
		if filepath.Base(c) == "Том 6.cbz" {
			t.Fatal("the output archive was treated as a chapter")
		}
	}
}

func TestRunKeepsSourcesInCustomDir(t *testing.T) {
	dir := volumeDir(t, "08. Том 8")
	chapter(t, dir, "01.cbz", 1)
	chapter(t, dir, "02.cbz", 2)
	keep := filepath.Join(t.TempDir(), "backup")

	if _, err := Run([]string{dir}, Options{DryRun: false, KeepDir: keep}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(keep, "01.cbz")); err != nil {
		t.Fatalf("chapter was not moved to the custom keep dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "_chapters")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("_chapters was created although a keep dir was given")
	}
}

func TestRunDeleteSource(t *testing.T) {
	dir := volumeDir(t, "07. Том 7")
	chapter(t, dir, "01.cbz", 1)
	chapter(t, dir, "02.cbz", 2)

	if _, err := Run([]string{dir}, Options{DryRun: false, DeleteSource: true}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "_chapters")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("_chapters was created although sources were deleted")
	}
	if _, err := os.Stat(filepath.Join(dir, "01.cbz")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("source archives were kept")
	}
	if _, err := os.Stat(filepath.Join(dir, "Том 7.cbz")); err != nil {
		t.Fatalf("volume missing: %v", err)
	}
}

func mustReadDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}
