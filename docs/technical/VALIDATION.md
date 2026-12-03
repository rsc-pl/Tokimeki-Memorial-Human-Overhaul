# Technical validation

The toolchain validates the input, the proposed modifications and the resulting disc image separately. The source checks protect against applying a modification to the wrong game data. Composition checks ensure that the changes can coexist. Physical verification checks that the staged track actually contains the intended files.

## Source identity and preimages

The normal English composition targets the Japanese PlayStation the Best release. The resident executable and scene overlays are checked against known source hashes. A matching filename or a sequence of zero bytes does not establish that a code modification is suitable for a resource.

Code patches check the original instruction words, the relevant surrounding code and the boundaries of the affected region. Where a previous composition stage is expected to modify the same routine, the next stage checks the appropriate intermediate bytes. This keeps the order of composition explicit. The ending visibility modification, for instance, verifies the entire selected visibility routine against the original overlay and checks both the branch instruction and its delay slot before replacing the branch.

Translation replacements also check their source values. Fixed strings verify the encoded Japanese bytes and terminator, dialogue relocation checks the original pointer and storage layout, and graphic edits verify the original pixel indices. See [Text encoding](TEXT_ENCODING.md) and [Graphics](GRAPHICS.md) for the respective checks.

## Executable modifications

The Go assembler produces little-endian MIPS instruction words from the supplied assembly and resolves labels and branch targets. The integration routines check the size of the generated code against its reserved extent. An available region must also be suitable for the particular consumer and its lifetime. The game loads different overlays into the same address range, so a free region in one overlay cannot be treated as permanent resident storage.

The underlying name-relocation plan has a separate manifest verification step. It records individual old and new instruction words and the sizes and hashes of injected payloads. The verifier checks the original and resulting words, rejects overlapping regions, checks that the declared payloads occupy authenticated zero areas and compares the complete executable and overlay bytes. Changes outside the declared regions and recognized checksum fields fail the comparison. Subsequent integrated modifications have their own source checks and composition requirements.

Offline execution of native instructions can test a specific conversion, queue or renderer operation. Such a test should identify the exact code and data used, its input state, expected output and any services supplied by the test environment. For example, the ending outline tests inspect the emitted sprite packets and their coordinates, including the fallback when the buffer lacks reserve. They do not measure the performance of a physical GPU. The resulting four-direction appearance was separately checked during an actual ending.

## File checksums

Some game files have a four-byte trailer. The last two bytes are the marker `12 10` in hexadecimal. The preceding two bytes contain the sum of all earlier bytes, reduced modulo 65536 and stored in big-endian order.

```text
[payload bytes] [sum high] [sum low] [12] [10]
```

For a synthetic payload of hexadecimal bytes `01 02 FF`, the sum is `0x0102`. Its trailer is `01 02 12 10`. The composer recognizes a valid original trailer, preserves the marker and recalculates the checksum after applying the edits. It rejects a replacement that changes the original trailer as ordinary data. A file checksum is distinct from the SHA-256 used to identify the original or resulting complete file.

## Disc sectors

The file writer preserves the original 2352-byte sector structure, including the synchronization bytes, address and subheaders, and recalculates the integrity information after changing the 2048-byte payload. The complete sector layout is listed in [Game architecture](GAME_ARCHITECTURE.md).

The EDC is calculated over offsets `0x010` through `0x817`, and stored little-endian. The ECC generation temporarily treats the four address and mode bytes as zero, calculates P parity followed by Q parity, then restores those original bytes. Verification regenerates the integrity fields on a copy and compares them with the stored fields.

The sector writer checks that every target sector is Mode 2 Form 1 before the first write. This preflight cannot prevent a later storage or I/O error, which is why the writer operates on a separate staged copy. The build reopens the staged image, checks the planned file contents and sector integrity and compares the resulting layout with the source. It publishes only a completed, verified staging directory. The source tracks and a previously completed build remain outside the scope of a failed composition or staged write.

## Evidence from gameplay

Successful composition establishes that the supplied source and translation can be combined under the toolchain's checks. It does not establish the behaviour of every event. The in-game results described in these manuals refer to the scenes and properties actually checked, such as the opening dialogue scroll and the automatic ending subtitles. The original event timing and rendering code may depend on the state of a running game, which cannot be inferred from a file hash.

For a reproducible visual check, build from the intended source and settings, start the new image and load an ordinary memory-card save near the relevant scene. An emulator save state can retain old executable code or cached graphics in memory. Loading a state made with another image is therefore not a reliable way to isolate the behaviour of a new executable modification.

## Implementation references

- [`internal/fullenglish/integrated_manifest_validation.go`](../../internal/fullenglish/integrated_manifest_validation.go): base relocation manifest and byte-delta verification.
- [`internal/n20arch/ending_subtitles.go`](../../internal/n20arch/ending_subtitles.go): guarded code modification and native packet assumptions.
- [`internal/patchplan/plan.go`](../../internal/patchplan/plan.go): source and destination hashes, trailer checks and in-memory edits.
- [`internal/ps1/sector.go`](../../internal/ps1/sector.go): trailer checksum, EDC and ECC.
- [`internal/ps1/write.go`](../../internal/ps1/write.go): sector-write preflight and regeneration.
- [`cmd/tokimemo/integratedbuild.go`](../../cmd/tokimemo/integratedbuild.go): staged build and readback verification.
