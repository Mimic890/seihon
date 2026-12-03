# seihon

**Merge the chapter archives of a manga volume into one `.cbz`.**

`seihon` (製本, bookbinding) takes a folder where each chapter is a separate comic archive and
produces a single volume archive next to them. It is built for libraries that store every chapter
as its own file: readers that show one continuous volume, and progress tracking that counts a book
as read only when the last page is reached, both need a single file.

The tool assumes nothing about the file names beyond the number inside them, decodes CP866 names,
keeps the bytes untouched and verifies the result page by page before the volume appears.

## What it guarantees

- **No re-encoding.** Pages are copied byte for byte from the chapters and stored without
  compression. A merged volume is read back and compared against the sources with SHA-256, page by
  page, in order. Any difference aborts the merge.
- **Dry run by default.** Without `--yes` `seihon` only prints what it would do.
- **Atomic output.** The archive is written under a temporary name and renamed only after
  verification passes, so a crash or a bad chapter never leaves a half volume behind.
- **Sources are kept.** Chapters are moved into a `_chapters` subfolder of the volume, one move away
  from being restored. `--delete-source` opts out. If the folder is inside a library that a server
  indexes, point `--keep-dir` outside that library: apps that watch a library react to files
  disappearing and may clean up what they no longer see.
- **Bad input is reported, not guessed.** A page that is not a readable image, an empty archive or a
  folder with a single chapter stops that volume with an error and a non-zero exit code.

## Install

```sh
go install github.com/Mimic890/seihon/cmd/seihon@latest
```

Or build from a checkout:

```sh
make build      # bin/seihon
```

## Usage

```sh
# report what would happen, touch nothing
seihon "manga/Раб спецотряда/01. Том 1"

# write the volume
seihon --yes "manga/Раб спецотряда/01. Том 1"

# several volumes at once
seihon --yes volumes/*

# one flat folder that holds chapters of several volumes
seihon --yes --pattern 'Том (\d+)' --name 'Том {volume}' manga/Раб_спецотряда
```

A folder is one volume: its `.cbz` files are the chapters, sorted by number. The output is named
after the folder with the leading `NN.` numbering removed, so `01. Том 1` becomes `Том 1.cbz`;
`--name` overrides that, and `{volume}` is replaced with the volume name.

With `--pattern` the folder is split instead: the regexp must contain one capture group holding the
volume number, and each group becomes its own archive.

| flag | meaning |
|---|---|
| `--yes` | actually write; without it nothing is touched |
| `--pattern` | regexp with one capture group to group a flat folder by volume |
| `--name` | output name, `{volume}` is substituted |
| `--keep-dir` | where to move chapters after a merge (default `_chapters`; relative paths resolve against the volume folder) |
| `--delete-source` | delete chapters after a verified merge instead of moving them |
| `--version` | print the version |
| `-h` | help |

Exit codes: `0` success, `1` at least one volume failed, `2` bad usage.

## How pages are ordered

Pages inside a chapter are sorted the way a person reads file names: `9.jpg` comes before `10.jpg`,
and `001.jpg` before `002.jpg`. If the archive names are not valid UTF-8 they are decoded as CP866
(the encoding Windows archivers write for Cyrillic names); if even that fails the archive order is
used, because a sort over broken names would scramble the volume without telling anyone.

Chapters are ordered the same way, so `Глава 9` precedes `Глава 10` and a `000. Пролог` file comes
first.

## What it does

```
01. Том 1/                    01. Том 1/
├── 01. Глава 1.cbz     ──►    ├── Том 1.cbz      (all pages, in order)
├── 02. Глава 2.cbz            └── _chapters/
└── 03. Глава 3.cbz                ├── 01. Глава 1.cbz
                                   └── 02. Глава 2.cbz
```

A folder holding a single chapter is skipped: there is nothing to merge and an extra file would only
confuse the library.

## Development

```sh
make test     # go test -race ./...
make lint     # gofmt check + go vet
make cover    # coverage summary
```

CI runs formatting, vet, tests and a build on every push and pull request.

## License

MIT
