# Luggom Testnet-0A — R5.1 (binary fix)

> **Status:** R5.1 binary — the SAME R5 code (`d8bef6270bd0d4ac2e65ce777f2d9ff34b16ac9f`) built with
> one compile-time constant filled in. **No genesis change, no state change, no hard fork, no re-sync.**
> The R5 release (`f31c6fba…`) remains published as history and is NOT overwritten.

## Why R5.1

The R5 `luggomd` binary was built **without `-ldflags`**, so
`luggom/x/luggom/types.BusinessCoreAddress` compiled as `""`. The mining split is
fail-closed by design (`x/luggom/keeper/otc_vault.go`):

```
business core address is not configured: refusing to mint the business core slice
```

→ every `MsgMineTaxPayment` aborted at the split; no mining was possible on testnet0A.
The published R5 binary's `go version -m` has no `-ldflags` and no `vcs` lines at all —
the binary itself proves the root cause.

## What changes

Exactly one ldflag, pointing at the **Luggom Business Core (LBC) own wallet** (not the
founder wallet):

```
-X luggom/x/luggom/types.BusinessCoreAddress=luggom1ef3kd04xn5vl269aqutk3q270j7exhdhgv5p08
```

Build: clean tree at `d8bef6270bd0d4ac2e65ce777f2d9ff34b16ac9f`, go1.23.8,
`vcs.modified=false`.

| Artifact | SHA256 |
|---|---|
| `luggomd` (inside the tarball) | `bf91afed4416c460ba4d75edc614776a8a53104ede60748c6760127915811961` |
| `luggomd-0a-r5.1.tar.gz` | `62221893cb3183ba49c0360a18644770174829e8a5b93d1cd3484ccbd29dd66a` |
| `genesis.json` (unchanged) | `ac71cf7ed0e13ca362ebf1d63d4dcbc3e70a6b93ae39d5bb01e05a86bbe5c64b` |
| `genesis-draft.json` (unchanged) | `e3f90f8ad3214cd83490df7a210ee2b0208a99a1f2a9895e009c17360a1f757a` |

The binary is distributed as a **Release asset** (`luggomd-0a-r5.1.tar.gz`) — GitHub rejects
files >100 MB in git, and the tarball is 63 MB.
`SHA256SUMS.txt` here covers genesis + genesis-draft + the `luggomd` binary.

## Files in this folder

| File | Contents |
|---|---|
| `README.md` | this file |
| `SHA256SUMS.txt` | checksums: `genesis.json`, `genesis-draft.json`, `luggomd` |
| `go-version-m-luggomd.txt` | full expected `go version -m` of the R5.1 binary (shows `-ldflags` with the `-X`, `vcs.revision`, `vcs.modified=false`) |
| `RELEASE-NOTES-R5.1.md` | full release notes (cause, what changes, what does not, golden rule) |

## Verify after download

```sh
tar -xzf luggomd-0a-r5.1.tar.gz
chmod +x luggomd
sha256sum luggomd
# expected: bf91afed4416c460ba4d75edc614776a8a53104ede60748c6760127915811961
go version -m ./luggomd | grep -E 'ldflags|vcs\.'
# expected:
#   build	-ldflags="-checklinkname=0 -X luggom/x/luggom/types.BusinessCoreAddress=luggom1ef3kd04xn5vl269aqutk3q270j7exhdhgv5p08"
#   build	vcs.revision=d8bef6270bd0d4ac2e65ce777f2d9ff34b16ac9f
#   build	vcs.modified=false
```

## How to swap (validators)

1. Confirm your current binary first:
   `sha256sum $(readlink -f $(which luggomd))`
   - `f31c6fbad782edba1ba8cdedc3cc22061ad2beba275978bf81f300ac9a241c14` = official R5 → proceed.
   - Any OTHER hash → **report in the group before doing anything** (mixed binaries can halt the chain at the first mining tx).
2. Download the R5.1 Release asset, verify the hash above.
3. Stop your unit → replace the `luggomd` binary → start. **No re-sync, no state loss.**
   Confirmation: height advancing, `catching_up=false`.
4. **Mining stays blocked until all 17 validators are on R5.1.** Do not mine before
   everyone confirms.

## Golden rule

Mining is **blocked until all 17 validators run R5.1**. Old and new binaries are
identical until a mining tx reaches the split; at that moment a mixed set would compute
different state. Do not mine during the rollout window.

## Privacy note

This folder contains public release documentation only: no CPF/CNPJ, no bank data, no
screenshots, no logs, no keys.
