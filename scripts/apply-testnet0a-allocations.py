#!/usr/bin/env python3
"""Aplica SOMENTE as duas alocações de teste da testnet0A no genesis:

  - 10 BTCtest (8 decimais)      -> denom proposto "btctest", 1_000_000_000 base units
  - 1.000.000 USDCTest (6 dec.)  -> denom proposto "usdctest", 1_000_000_000_000 base units

Não cria tokenfactory, faucet ou MsgMint; só grava saldos/supply no app_state.bank
do genesis informado. Os denoms são de teste nativos (não IBC inventado). A tabela
de distribuição proposta deve ser aprovada pelo dono antes de fechar o genesis final.

Uso:
  python3 scripts/apply-testnet0a-allocations.py --genesis /caminho/genesis.json \
      --btctest-address luggom1... --usdctest-address luggom1...
"""
import argparse
import json
import sys

BTCTEST_DENOM = "btctest"
BTCTEST_DECIMALS = 8
BTCTEST_AMOUNT = 10 * 10**BTCTEST_DECIMALS  # 1_000_000_000

USDCTEST_DENOM = "usdctest"
USDCTEST_DECIMALS = 6
USDCTEST_AMOUNT = 1_000_000 * 10**USDCTEST_DECIMALS  # 1_000_000_000_000


def die(msg):
    raise SystemExit(f"ERRO: {msg}")


def check_address(addr, label):
    addr = (addr or "").strip()
    if not addr.startswith("luggom1") or len(addr) < 20:
        die(f"{label} inválido (esperado endereço bech32 luggom1...): {addr!r}")
    return addr


def add_balance(bank, address, denom, amount):
    balances = bank.setdefault("balances", [])
    for entry in balances:
        for coin in entry.get("coins", []):
            if coin.get("denom") == denom:
                die(f"já existe alocação de {denom} em {entry.get('address')}; recusando duplicar")
    balances.append({"address": address, "coins": [{"denom": denom, "amount": str(amount)}]})


def add_supply(bank, denom, amount):
    supply = bank.setdefault("supply", [])
    for coin in supply:
        if coin.get("denom") == denom:
            die(f"supply de {denom} já existe ({coin.get('amount')}); a alocação de teste deve ser somente no genesis")
    supply.append({"denom": denom, "amount": str(amount)})


def main():
    parser = argparse.ArgumentParser(description="Aloca somente BTCtest/USDCTest de teste no genesis 0A")
    parser.add_argument("--genesis", required=True, help="caminho do genesis.json")
    parser.add_argument("--btctest-address", required=True, help="endereço que recebe 10 BTCtest")
    parser.add_argument("--usdctest-address", required=True, help="endereço que recebe 1.000.000 USDCTest")
    args = parser.parse_args()

    btc_addr = check_address(args.btctest_address, "--btctest-address")
    usdc_addr = check_address(args.usdctest_address, "--usdctest-address")

    with open(args.genesis, "r", encoding="utf-8") as f:
        genesis = json.load(f)

    app_state = genesis.get("app_state")
    if not isinstance(app_state, dict):
        die("genesis sem app_state")
    for module_name in app_state:
        low = module_name.lower()
        if "tokenfactory" in low or "faucet" in low:
            die(f"módulo proibido na 0A: {module_name} (sem tokenfactory/faucet/mint de teste)")
    bank = app_state.get("bank")
    if not isinstance(bank, dict):
        die("genesis sem app_state.bank")

    add_balance(bank, btc_addr, BTCTEST_DENOM, BTCTEST_AMOUNT)
    add_balance(bank, usdc_addr, USDCTEST_DENOM, USDCTEST_AMOUNT)
    add_supply(bank, BTCTEST_DENOM, BTCTEST_AMOUNT)
    add_supply(bank, USDCTEST_DENOM, USDCTEST_AMOUNT)

    with open(args.genesis, "w", encoding="utf-8") as f:
        json.dump(genesis, f, indent=2)
        f.write("\n")

    print("Alocações de teste 0A aplicadas (somente no genesis):")
    print(f"  {BTCTEST_DENOM}: {BTCTEST_AMOUNT} base units = 10.{'0'*BTCTEST_DECIMALS} BTCtest -> {btc_addr}")
    print(f"  {USDCTEST_DENOM}: {USDCTEST_AMOUNT} base units = 1000000.{'0'*USDCTEST_DECIMALS} USDCTest -> {usdc_addr}")


if __name__ == "__main__":
    try:
        main()
    except json.JSONDecodeError as e:
        print(f"ERRO: genesis JSON inválido: {e}", file=sys.stderr)
        sys.exit(1)
