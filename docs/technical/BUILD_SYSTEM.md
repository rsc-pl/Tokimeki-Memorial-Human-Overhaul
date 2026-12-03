# Build system

The public toolchain builds an English CUE/BIN image from the original Japanese disc, the translation data and the display settings. The normal build path is implemented in Go, including the text encoder, renderer assembly, executable modifications and raw sector writer. It retains the original disc layout and uses separate staging directories to protect the input image and any completed output.

## Inputs and launcher

Run `./tokimemo` from the project checkout to open the terminal interface (TUI). The launcher checks the Go toolchain and hashes the public source files and compiler environment. It recompiles its executable when these inputs change. The image is built by the current executable; after updating the source, close an already running TUI and launch it again.

The default original-disc search location is `.local/rom/`. The build accepts an explicit CUE path as well. The supported Japanese disc uses a separate MODE2/2352 data BIN and audio BIN. The input files are read-only to the normal builder.

The translation files under `translation/` supply the original and translated strings, dialogue blocks and graphic replacements. The public display configuration is stored in `config/ending_subtitles.json`. The executable does not need external reverse-engineering reports to compile or build the game.

## Composition

The production composition entry point is `fullenglish.ComposeEnglish`. The build first checks the disc and snapshots the CUE, tracks, translation JSON files and referenced image files. The translation loader resolves each record to its corresponding game file. The composer applies the English data and integrates the game-code changes in memory.

The packages have the following responsibilities:

| Package | Responsibility |
| --- | --- |
| `cmd/tokimemo` | Command entry points, terminal interface and staged image building |
| `internal/patchplan` | Loading translation definitions and planning file edits |
| `internal/script` | Encoding text and placing strings and dialogue |
| `internal/graphics` | Graphics replacements and pair-font renderer |
| `internal/mips` | Assembling MIPS code used in executable modifications |
| `internal/namepatch`, `internal/playername` | Name table changes and display-name conversion |
| `internal/n20arch` | Resident and overlay code integration, with source checks |
| `internal/fullenglish` | Composing the translation with the executable and name-related modifications |
| `internal/ps1` | ISO9660 access, sector integrity and disc writing |

The composer checks both layouts for the relevant `GEKO.EXN` name data: the bare-name variant and the variant with `-san`. The current builder returns the bare-name variant only after both pass the offline checks. The build rechecks the CUE, tracks, translation JSON and referenced PNG snapshots after composition. The display configuration is validated separately when the composer reads it.

## Writing and verification

The planned files must already exist in the source ISO directory and have exactly the original lengths. The builder reads their original bytes, records the source and output hashes and copies the original CUE/BIN tracks into a temporary staging directory.

```text
Original CUE/BIN + translation data + display settings
                        |
                  Go composition
                        |
           validated in-memory file plan
                        |
           staged copies of original tracks
                        |
            Form 1 data sector replacement
                        |
               physical image verification
                        |
                   published output
```

The sector writer replaces only the planned file bytes. It checks for overlapping sector writes and verifies integrity, regenerates the EDC and ECC fields for modified Form 1 sectors, and checks the result by reading the written data back. The staged build is audited against the original disc layout. The integrated path additionally verifies the telephone greeting code from the actual staged track. It records a SHA-256 digest of the staged data track.

A completed build is replaced only after explicit authorization and validation of the prior image. The verified staging directory is published as a unit. If composition, writing or verification fails, the previous completed output is preserved. The builder also checks the input files again after writing, before publication.

See [Technical validation](VALIDATION.md) for the distinction between file-level checks and gameplay verification.

## Implementation references

- [`tokimemo`](../../tokimemo): launcher, compilation cache and concurrent-launch lock.
- [`cmd/tokimemo/integratedbuild.go`](../../cmd/tokimemo/integratedbuild.go): integrated image build and verification.
- [`internal/fullenglish/public_compose.go`](../../internal/fullenglish/public_compose.go): normal composition entry point.
- [`internal/patchplan/loader.go`](../../internal/patchplan/loader.go): translation input loading.
- [`internal/ps1/write.go`](../../internal/ps1/write.go): verified data-track writing.
