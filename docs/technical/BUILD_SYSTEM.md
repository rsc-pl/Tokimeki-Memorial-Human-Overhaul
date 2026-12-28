# Build system

The public toolchain builds an English CUE/BIN image from the original Japanese disc, the translation data and the display settings. The normal build path is implemented in Go, including the text encoder, renderer assembly, executable modifications and raw sector writer. It retains the original disc layout and uses separate staging directories to protect the input image and any completed output.

## Inputs and launcher

Run `./tokimemo` from the project checkout to open the terminal interface (TUI). The launcher checks the Go toolchain and hashes the public source files and compiler environment. It recompiles its executable when these inputs change. The image is built by the current executable; after updating the source, close an already running TUI and launch it again.

The default original-disc search location is `.local/rom/`. The build accepts an explicit CUE path as well. The supported Japanese disc uses a separate MODE2/2352 data BIN and audio BIN. The input files are read-only to the normal builder.

The translation files under `translation/` supply the original and translated strings, dialogue blocks and indexed graphic replacements. Optional editable composite graphics (such as `graphics/title_logo.png`) are converted natively to the game's PlayStation CLUT during composition. The public display configuration is stored in `config/ending_subtitles.json`. The executable does not need external reverse-engineering reports to compile or build the game.

In addition to building images, the launcher and TUI include `tokimemo export-graphics` and `tokimemo preview-graphics` for exporting and previewing composite PlayStation graphics, and `tokimemo export-readme` for generating raw-link Markdown and forum BBCode copies of the project README.

## Composition

The production composition entry point is `fullenglish.ComposeEnglishWithSummary` (also wrapped by `fullenglish.ComposeEnglish`). The build first checks the disc and snapshots the CUE, tracks, translation JSON files and referenced image files. The translation loader resolves each record to its corresponding game file. The composer applies the English data and integrates the game-code changes in memory.

The packages have the following responsibilities:

| Package | Responsibility |
| --- | --- |
| `cmd/tokimemo` | Command entry points, terminal interface and staged image building |
| `internal/patchplan` | Loading translation definitions and planning file edits |
| `internal/script` | Encoding text and placing strings and dialogue |
| `internal/graphics` | Graphics replacements, title version badge and pair-font renderer |
| `internal/mips` | Assembling MIPS code used in executable modifications |
| `internal/namepatch`, `internal/playername` | Name table changes and display-name conversion |
| `internal/n20arch` | Resident and overlay code integration, with source checks |
| `internal/fullenglish` | Composing the translation with the executable, dialogue storage and name modifications |
| `internal/ps1` | ISO9660 access, sector integrity and disc writing |
| `internal/bps` | Generating verified BPS1 patches for Track 1 distribution |
| `internal/switchpatch` | Nintendo Switch UnityFS, EVSC, MessagePack, metadata, font, UI prefab, splash, manual, karaoke and `.pchtxt` patching |

The composer checks both layouts for the relevant `GEKO.EXN` name data: the bare-name variant and the variant with `-san`. The current builder returns the bare-name variant only after both pass the offline checks. The build rechecks the CUE, tracks, translation JSON and referenced PNG snapshots after composition. The display configuration is validated separately when the composer reads it.

## Writing and verification

Planned files must already exist in the source ISO directory. Ordinary files retain their original lengths, while authorized expanded dialogue banks (event, date and selected auxiliary banks) may grow into the blank Form 1 donor region at the end of Track 1 (`LBA 298369` to `298498`, up to 130 sectors) with their ISO directory extents and overlay loaders updated together. The builder reads the original bytes, records the source and output hashes and copies the original CUE/BIN tracks into a temporary staging directory.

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

The sector writer replaces the planned file bytes and writes any relocated dialogue banks. It checks for overlapping sector writes and verifies integrity, regenerates the EDC and ECC fields for modified Form 1 sectors, and checks the result by reading the written data back. The staged build is audited against the original disc layout. The integrated path additionally verifies the telephone greeting code from the actual staged track, records a SHA-256 digest of the staged data track and writes a companion BPS1 patch archive (`.zip` containing the Track 1 `.bps` patch and a `README.txt` with target checksums) inside the output directory.

A completed build is replaced only after explicit authorization and validation of the prior image. The verified staging directory is published as a unit. If composition, writing or verification fails, the previous completed output is preserved. The builder also checks the input files again after writing, before publication.

## Nintendo Switch LayeredFS and ExeFS build

The Go toolchain also builds a LayeredFS RomFS and ExeFS `.pchtxt` patch for *Tokimeki Memorial: Forever with You Emotional* (Title ID `01005F201D534000`, update `v1.1.0`) without external dependencies:

- `tokimemo switch-validate` checks `translation/switch/templates.json`, `delta.json`, `manual.json`, `minigame_splashes.json`, `karaoke.json` and `legal.json` without needing game files.
- `tokimemo switch-build` reads an extracted v1.1.0 RomFS (by default `.local/switch/work/romfs`), links EVSC4.00 scripts directly against the PlayStation `translation/*.json` corpus plus Switch templates and delta overrides, adjusts `PSFont` and `DF-HeiSeiMaruGothic-W4` glyph metrics, patches UI prefabs and MessagePack/metadata tables, encodes Tegra block-linear textures (UI assets, title logos, version badge from `version.txt`, 12-page manual and minigame/magazine/warning splashes), patches karaoke lyrics and legal notices, and copies `patches/switch/v1.1.0.pchtxt` into the output `exefs/` directory.
- `tokimemo switch-export-graphics` and `tokimemo switch-preview-manual` export editable Switch textures and render local manual page previews.

The Switch output is written into `.local/build/switch-english/` in emulator layout (`romfs/` + `exefs/`) or Atmosphere layout (`--layout=atmosphere`), leaving the extracted source RomFS read-only.

See [Technical validation](VALIDATION.md) for the distinction between file-level checks and gameplay verification.

## Implementation references

- [`tokimemo`](../../tokimemo): launcher, compilation cache and concurrent-launch lock.
- [`cmd/tokimemo/integratedbuild.go`](../../cmd/tokimemo/integratedbuild.go): integrated PlayStation image build and verification.
- [`cmd/tokimemo/switchbuild.go`](../../cmd/tokimemo/switchbuild.go) and [`internal/switchpatch/builder.go`](../../internal/switchpatch/builder.go): Nintendo Switch LayeredFS/ExeFS build pipeline.
- [`cmd/tokimemo/bpsbundle.go`](../../cmd/tokimemo/bpsbundle.go) and [`internal/bps/bps.go`](../../internal/bps/bps.go): BPS1 patch creation and ZIP packaging.
- [`cmd/tokimemo/customgraphics.go`](../../cmd/tokimemo/customgraphics.go) and [`cmd/tokimemo/exportreadme.go`](../../cmd/tokimemo/exportreadme.go): composite graphic export/preview and README export commands.
- [`internal/fullenglish/public_compose.go`](../../internal/fullenglish/public_compose.go): normal PlayStation composition entry point.
- [`internal/patchplan/loader.go`](../../internal/patchplan/loader.go): translation input loading.
- [`internal/ps1/write.go`](../../internal/ps1/write.go): verified data-track writing.
