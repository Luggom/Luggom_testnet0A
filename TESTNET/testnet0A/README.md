# Luggom Testnet-0A — gentx package (R5 draft)

> **Status: R5 final genesis — 16 validators, launch 2026-12-23T12:00:00Z.**
> Start validators with `genesis.json` (NOT `genesis-draft.json`) at genesis time. All 16 gentxs validated at boot (InitGenesis/DeliverTx).

- **Chain ID:** `luggom-testnet0a`
- **Genesis time (final):** 2026-12-23T12:00:00Z
- **Bond per validator:** 200 LUG (200000000000000000000 uluggom) + 1 LUG fee already funded in the draft genesis (201 LUG total per validator account).
- **R5 params:** fields 46–51 from the new binary defaults (`otc_tranche1` 250M LUG @ $0.25, `otc_tranche2` 250M LUG @ $0.50, `redemption_otc_spread_cap_bps` 0, `redemption_twap_fast_band_bps` 2500) and `otc_vault.otc_sold_total = "0"`. Balances/supply unchanged from the approved allocation.

## Files in this folder

| File | SHA256 |
|---|---|
| `genesis.json` (FINAL) | `ac71cf7ed0e13ca362ebf1d63d4dcbc3e70a6b93ae39d5bb01e05a86bbe5c64b` |
| `genesis-draft.json` | `e3f90f8ad3214cd83490df7a210ee2b0208a99a1f2a9895e009c17360a1f757a` |
| `SHA256SUMS.txt` | checksums for the final genesis, draft genesis and the `luggomd` binary |
| `gentxs/` | all 16 gentxs in the final genesis (12 external + 4 VPS), boot-validated |

The `luggomd` binary (156 MB raw / 63 MB `.tar.gz`) is published as a **Release asset** on this repository (GitHub rejects files >100 MB in git):
- Binary SHA256: `f31c6fbad782edba1ba8cdedc3cc22061ad2beba275978bf81f300ac9a241c14`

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
6. Send **only** the generated `gentx-*.json` by **private message (DM)** to the coordinator.

**Never send:** mnemonic, seed phrase, private key, `node_key.json` or `priv_validator_key.json`. Do **not** run `collect-gentxs` — the coordinator collects all gentxs and publishes the final genesis.

If you already generated a gentx for `luggom-testnet0a` against the previous (R4) draft, keep it and DM the coordinator — valid signatures are reused without re-signing. A gentx signed for a different chain-id will fail at boot and must be regenerated with `--chain-id luggom-testnet0a`.

Keep validating `luggom-test01` until the Dec 21 switch-over. Do not start testnet0A with the draft genesis.
