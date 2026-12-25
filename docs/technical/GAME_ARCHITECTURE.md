# Game architecture

The Japanese PlayStation the Best release uses a resident executable and a set of scene-specific executable overlays. Dialogue, graphics and sound data are loaded separately. The distinction between the resident code and an overlay is important when modifying the game: the same virtual address can contain different code after a scene change.

## Disc layout

The disc has a MODE2/2352 data track and a separate audio track. Its boot configuration, `SYSTEM.CNF`, points to `SLPM_86.053;1`. The executable and ordinary game data are represented by ISO9660 directory entries. The `.DA` descriptor for track 2 under `CDROM/DADIR/` refers to external audio, rather than a readable file within the data track.

Some relevant paths are listed below. Sizes and logical block addresses (LBAs) refer to the original disc, before patching.

| Path | LBA | Size (bytes) | Purpose |
| --- | ---: | ---: | --- |
| `SYSTEM.CNF` | 23 | 67 | Boot configuration |
| `SLPM_86.053` | 24 | 667648 | Resident PS-X executable |
| `CDROM/EXEDIR/DATE2.EXN` | 37514 | 196608 | Scene overlay, including karaoke code |
| `CDROM/EXEDIR/ENDING.EXN` | 37610 | 196608 | Ending overlay |
| `CDROM/SERIFU/ENDING.BIN` | 44551 | 34816 | Ending dialogue and associated tables |
| `CDROM/TARA_OBJ/KARAKASI.BIN` | 48386 | 4096 | Karaoke text data |

The `CDROM/EXEDIR/` directory contains 26 `.EXN` files of 196608 bytes each. `CDROM/SERIFU/` holds dialogue resources, including character-specific date banks and shared dialogue banks. Some text, such as the lyrics displayed during the bad ending, is embedded in an executable overlay rather than stored in a separate dialogue bank. The file extension alone does not determine the format of its contents.

## Mapping file offsets to memory

The PS-X EXE header occupies the first `0x800` bytes of `SLPM_86.053`. Its initial program counter is `0x800420D0`, and the payload is loaded at `0x80041000`. A file offset in that payload can therefore be converted into a virtual address using the following relationship:

```text
resident address = 0x80041000 + (file offset - 0x800)
                 = 0x80040800 + file offset
```

This explains why the Go code uses `0x80040800` as its file-offset conversion base. It is not the load address of the executable payload itself.

The scene overlays are loaded directly at `0x80132000`. For these files, the relationship is simpler:

```text
overlay address = 0x80132000 + file offset
```

For example, the ending subtitle visibility branch is located at offset `0x5A04` in `ENDING.EXN`, corresponding to `0x80137A04` while that overlay is loaded. It is distinct from code at the same address in another overlay.

When a dialogue bank is relocated within its allocated space, its own load base must be used. The base is part of the dialogue block definition, rather than a universal address for every `.BIN` file. See [Text encoding](TEXT_ENCODING.md) for the corresponding pointer and string-placement rules.

## Loading executable overlays

The resident overlay loader reads 96 sectors of 2048 bytes into the scene slot. Its state byte is at `0x800B6D34`. The original control flow has four states:

| State | Meaning |
| ---: | --- |
| 0 | Idle |
| 1 | Reading the overlay |
| 2 | Checking the loaded bytes |
| 3 | Ready for dispatch |

The code issues a disc read, polls the completion flag and checks the overlay using the resident routine at `0x8004636C`. On success, the loader calls the cache-flush routine before setting state 3. On failure it returns to state 0 and clears the previous LBA instead of dispatching the loaded overlay.

Each original `.EXN` in the supported edition is 96 sectors long. Its last four bytes hold a big-endian 16-bit sum of the preceding bytes, followed by the marker `12 10` (hexadecimal). The native loader compares the sum; it does not test the final marker. The toolchain checks both the marker and the sum and recalculates the sum after modifying an overlay. A compensating change can preserve this additive checksum, so source identity is checked separately using cryptographic hashes.

The resident code owns common services, including text parsing and the renderer. Scene-specific code chooses the appropriate content and calls those services. A modification must account for the currently loaded overlay, the original call sites and any shared resident routines that it uses.

## Raw sectors and file placement

The toolchain reads ISO9660 file data in logical blocks of 2048 bytes from the raw 2352-byte sectors. A normal Mode 2 Form 1 sector has the following layout:

| Sector offset | Length | Contents |
| --- | ---: | --- |
| `0x000` | 12 | Synchronization pattern |
| `0x00C` | 4 | Sector header |
| `0x010` | 8 | Subheader and its duplicate |
| `0x018` | 2048 | User data |
| `0x818` | 4 | Error detection code (EDC) |
| `0x81C` | 172 | P parity |
| `0x8C8` | 104 | Q parity |

The ISO reader also accounts for the supported disc's unusual first `CDROM` directory sector, where the subheader copies differ. This is a read-side compatibility provision. It does not authorize rewriting malformed sectors as ordinary Form 1 data.

The normal build keeps the original file extents and lengths for fixed resources and streamed media. Authorized dialogue banks that outgrow their original capacity may expand into the blank Form 1 donor region at the end of Track 1 (LBAs 298369 to 298498, up to 130 sectors), updating only their ISO directory extents and authenticated overlay loaders. The writer modifies the relevant user-data bytes in a copy of the data track, regenerates EDC/ECC for the changed Form 1 sectors and verifies the result. Streamed media LBAs and the separate audio track are retained unchanged. The [build system](BUILD_SYSTEM.md) describes how the verified image and companion BPS patch archive are produced.

## Implementation references

- [`internal/ps1/iso9660.go`](../../internal/ps1/iso9660.go): ISO9660 paths, extents and data reads.
- [`internal/ps1/sector.go`](../../internal/ps1/sector.go): sector data, EDC/ECC and overlay trailer checksums.
- [`internal/n20arch/loading_integrity.go`](../../internal/n20arch/loading_integrity.go): overlay loader instructions and state transitions.
- [`internal/n20arch/reachability.go`](../../internal/n20arch/reachability.go): scene-to-overlay mapping.
