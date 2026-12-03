// Command seihon merges chapter archives of a manga volume into one .cbz.
//
// It is dry run by default: without --yes it only reports what would happen.
// Every merge is verified page by page against the sources before the volume
// gets its final name, and the sources are kept in a _chapters subfolder.
package main

import (
	"flag"
	"fmt"
	"os"
	"regexp"

	"github.com/Mimic890/seihon/internal/merge"
)

var version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	var (
		pattern      = flag.String("pattern", "", "regexp with one capture group holding the volume number; when set, archives in a folder are grouped by volume")
		nameTemplate = flag.String("name", "", `output name, "{volume}" is replaced with the volume name (default: folder name)`)
		apply        = flag.Bool("yes", false, "write the volumes; without it seihon only reports")
		keepDir      = flag.String("keep-dir", "", "where to move chapters after a verified merge (default: _chapters next to the volume; relative paths are resolved against the volume folder)")
		deleteSource = flag.Bool("delete-source", false, "delete chapters after a verified merge")
		showVersion  = flag.Bool("version", false, "print the version and exit")
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), `seihon %s - merge manga chapters into a volume archive

usage:
  seihon [flags] <folder>...

Each folder is one volume: its .cbz files are the chapters, sorted by number.
With --pattern the folder is split into several volumes by a number in the name.

examples:
  seihon "manga/Раб спецотряда/01. Том 1"           # dry run, report only
  seihon --yes "manga/Раб спецотряда/01. Том 1"     # write the volume
  seihon --yes --pattern 'Том (\d+)' --name 'Том {volume}' manga/Раб спецотряда
  seihon --yes --delete-source volumes/*

flags:
`, version)
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Printf("seihon %s\n", version)
		return 0
	}

	dirs := flag.Args()
	if len(dirs) == 0 {
		flag.Usage()
		return 2
	}

	opt := merge.Options{
		NameTemplate: *nameTemplate,
		KeepDir:      *keepDir,
		DeleteSource: *deleteSource,
		DryRun:       !*apply,
		Out:          os.Stdout,
	}
	if *pattern != "" {
		re, err := regexp.Compile(*pattern)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seihon: bad --pattern: %v\n", err)
			return 2
		}
		if re.NumSubexp() < 1 {
			fmt.Fprintln(os.Stderr, "seihon: --pattern needs one capture group, for example 'Том (\\d+)'")
			return 2
		}
		opt.Pattern = re
	}

	results, err := merge.Run(dirs, opt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "seihon: %v\n", err)
		return 1
	}

	failed := 0
	for _, r := range results {
		switch {
		case r.Err != nil:
			failed++
			fmt.Printf("%s: error: %v\n", r.Name, r.Err)
		case r.Skipped:
			fmt.Printf("%s: skipped (%s)\n", r.Name, r.Output)
		default:
			state := "would write"
			if r.Written {
				state = "written"
			}
			fmt.Printf("%s: %d chapters, %d pages, %s -> %s (%s)\n",
				r.Name, r.Chapters, r.Pages, humanBytes(r.Bytes), baseName(r.Output), state)
		}
	}
	if opt.DryRun {
		fmt.Println("dry run: nothing was written, pass --yes to merge")
	}
	if failed > 0 {
		return 1
	}
	return 0
}

func baseName(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[i+1:]
		}
	}
	return path
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
