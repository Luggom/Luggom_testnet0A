# Release testnet0A R5.1

> The **R5 release remains intact** as history
> (`f31c6fbad782edba1ba8cdedc3cc22061ad2beba275978bf81f300ac9a241c14`,
> `luggomd-0a-r5.tar.gz`). R5.1 is a **NEW** release (title/tag: `testnet0A R5.1`),
> with the binary distributed as a Release asset (`luggomd-0a-r5.1.tar.gz`).
> See also `README.md` in this folder.

## Root cause (finding from the reviewer)
R5 was built **without `-ldflags`**, so the constant
`luggom/x/luggom/types.BusinessCoreAddress` compiled as `""`; every mining tx aborted at
the split ("business core address is not configured") — fail-closed by design. The
finding is confirmed by the binary itself: `go version -m` of the **published R5** has no
`-ldflags` line and no `vcs` line (`R5_vcs_lines=0`, `R5_ldflags_lines=0`), while R5.1
shows the LBC `-X` (and the `vcs.*` lines).

## What changes
SAME R5 code (`d8bef6270bd0d4ac2e65ce777f2d9ff34b16ac9f`), only the compile-time constant:

```
-X luggom/x/luggom/types.BusinessCoreAddress=luggom1ef3kd04xn5vl269aqutk3q270j7exhdhgv5p08
```

LBC address validated: 20 bytes, HRP `luggom`, Bech32 Acc
`luggom1ef3kd04xn5vl269aqutk3q270j7exhdhgv5p08`.
Built from a clean tree (clean clone at `d8bef62`, `vcs.modified=false`) with go1.23.8.

- `luggomd` binary: SHA256 `bf91afed4416c460ba4d75edc614776a8a53104ede60748c6760127915811961`
- `luggomd-0a-r5.1.tar.gz`: SHA256 `62221893cb3183ba49c0360a18644770174829e8a5b93d1cd3484ccbd29dd66a`
- `genesis.json`: SHA256 `ac71cf7ed0e13ca362ebf1d63d4dcbc3e70a6b93ae39d5bb01e05a86bbe5c64b`
- `genesis-draft.json`: SHA256 `e3f90f8ad3214cd83490df7a210ee2b0208a99a1f2a9895e009c17360a1f757a`

## What does NOT change
- No genesis, state or hard-fork change.
- No on-chain consensus/API changes; the only build difference is the ldflag above.
- The R5 release (`f31c6fba…`) remains historical and is NOT overwritten.
- The earlier local build `3d903ad4…` was discarded and is not part of this package.

## Expected `go version -m` (relevant lines; full output in `go-version-m-luggomd.txt`)
```
path    luggom/cmd/luggomd
mod     luggom   (devel)
build   -buildmode=exe
build   -ldflags="-checklinkname=0 -X luggom/x/luggom/types.BusinessCoreAddress=luggom1ef3kd04xn5vl269aqutk3q270j7exhdhgv5p08"
build   vcs=git
build   vcs.revision=d8bef6270bd0d4ac2e65ce777f2d9ff34b16ac9f
build   vcs.time=2026-12-22T17:45:28Z
build   vcs.modified=false
```

## Golden rule
**Mining is blocked until all 17 validators are uniform on R5.1** (4 internal validators
rolling, one at a time + 13 external validators confirming their hash). The production
API/notary/extractor must be rebuilt with the declared-document flow (AES-256-GCM vault) —
operator side, not a validator artifact; local reference hashes in `OPERATOR-REBUILDS.sha256`.

## Local package contents
- `luggomd-0a-r5.1.tar.gz` (the `luggomd` binary at the archive root)
- `genesis.json` (final official)
- `genesis-draft.json` (official)
- `SHA256SUMS.txt` (genesis + genesis-draft + luggomd)
- `go-version-m-luggomd.txt`
- `OPERATOR-REBUILDS.sha256` (operator side; not published as a validator binary)
