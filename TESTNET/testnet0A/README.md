# Luggom Testnet-0A — gentx package

> **Status: DRAFT for gentx collection — this is NOT the final genesis.**
> Do not start a node with `genesis-draft.json`. The final genesis will be published after all gentxs are validated.

- **Chain ID:** `luggom-testnet0a`
- **Genesis time (final):** 2026-12-21T00:00:00Z
- **Gentx deadline:** 2026-12-20 18:00 UTC
- **Bond per validator:** 200 LUG (200.000.000.000.000.000.000 uluggom) + 1 LUG fee already funded in the draft genesis (201 LUG total per validator account).

## Files in this folder

| File | SHA256 |
|---|---|
| `genesis-draft.json` | `552d2881dccac728ef06d5ba2db2bf4f27120d6a43d4c4cdeb85a97229cea170` |
| `SHA256SUMS.txt` | checksums for the draft genesis and the `luggomd` binary |

The `luggomd` binary (156 MB raw / 63 MB `.tar.gz`) is published as a **Release asset** on this repository (GitHub rejects files >100 MB in git):
- Binary SHA256: `ef125024593ff0467bb416c64e6fe1040b0675aab7e428a86d6c4c247d88c030`

Download `luggomd-0a.tar.gz` from the Release, then:

```sh
tar -xzf luggomd-0a.tar.gz
chmod +x luggomd
sha256sum genesis-draft.json luggomd
```

## How to generate your gentx

1. Verify the checksums above.
2. Back up your current genesis (keep your own keys):
   ```sh
   cp ~/.luggom/config/genesis.json ~/.luggom/config/genesis.test01.bak
   ```
3. Replace the genesis with the draft, but **keep your own** `node_key.json` and `priv_validator_key.json`:
   ```sh
   cp genesis-draft.json ~/.luggom/config/genesis.json
   ```
4. Confirm your key matches the address you submitted (funded with 201 LUG in the draft):
   ```sh
   luggomd keys show <YOUR_KEY_NAME> -a --home ~/.luggom
   ```
5. Generate the gentx (200 LUG self-delegation):
   ```sh
   luggomd genesis gentx <YOUR_KEY_NAME> 200000000000000000000uluggom \
     --chain-id luggom-testnet0a --home ~/.luggom \
     --keyring-backend <test|file|os> \
     --moniker "<YOUR_MONIKER>" \
     --commission-rate 0.10 --commission-max-rate 0.20 --commission-max-change-rate 0.01
   ```
6. Send **only** the generated `gentx-*.json` by **private message (DM)** to the coordinator before **2026-12-20 18:00 UTC**.

**Never send:** mnemonic, seed phrase, private key, `node_key.json` or `priv_validator_key.json`. Do **not** run `collect-gentxs` — the coordinator collects all gentxs and publishes the final genesis.

If you already generated a gentx for `luggom-testnet0a`, DM it instead of regenerating — existing valid signatures will be reused.

Keep validating `luggom-test01` until the Dec 21 switch-over. Do not start testnet0A with the draft genesis.
