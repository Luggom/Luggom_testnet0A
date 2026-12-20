package luggom

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	sdkmath "cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"

	"luggom/x/luggom/types"
)

// Comandos CLI da 0A (N-13): Redemption, LockAtom/UnlockAtom, gate de reserva.
// Registados em GetTxCmd (cli_tx.go) — o autocli não os expõe sozinho.

// NewRedemptionCliCmd — queima LUG (mín. 10) e recebe BTC pelo TWAP local
// LUG/USDCTest (pricing = min(TWAP24, TWAP1h × 1.25), guarda N2), com retenção
// progressiva 15%..75% e cap 25%/30d.
func NewRedemptionCliCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "redemption [amount]",
		Short: "Redeem LUG for BTC: burn LUG (min 10); TWAP 24h/1h LUG/USDCTest, N2 ask guard, progressive retention 15%..75%, 25%/30d cap",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			lugStr, _ := cmd.Flags().GetString(flagLugAmount)
			lug, ok := sdkmath.NewIntFromString(strings.TrimSpace(lugStr))
			if !ok {
				return fmt.Errorf("lug-amount: %q não é um inteiro (uluggom, 18 casas)", lugStr)
			}
			btcDenom, _ := cmd.Flags().GetString(flagBtcDenom)
			minStr, _ := cmd.Flags().GetString(flagMinBtcOut)
			var minOut sdkmath.Int
			if strings.TrimSpace(minStr) != "" {
				var ok2 bool
				minOut, ok2 = sdkmath.NewIntFromString(strings.TrimSpace(minStr))
				if !ok2 {
					return fmt.Errorf("min-btc-out: %q não é um inteiro (satoshis)", minStr)
				}
			}
			msg := &types.MsgRedemption{
				Redeemer:  clientCtx.GetFromAddress().String(),
				LugAmount: lug,
				BtcDenom:  strings.TrimSpace(btcDenom),
				MinBtcOut: minOut,
			}
			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), msg)
		},
	}
	cmd.Flags().String(flagLugAmount, "", "LUG a queimar, em uluggom (mín. 10 LUG = 10000000000000000000)")
	cmd.Flags().String(flagBtcDenom, "", "denom do BTC da reserva (vazio = params)")
	cmd.Flags().String(flagMinBtcOut, "", "mínimo em BTC (satoshis) que aceita receber — proteção de slippage")
	_ = cmd.MarkFlagRequired(flagLugAmount)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// NewLockAtomCliCmd — trava ATOM como qualificador (allowlist, mín. 250).
func NewLockAtomCliCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lock-atom",
		Short: "Lock ATOM as savings qualifier (allowlist denom, min 250 ATOM)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			denom, _ := cmd.Flags().GetString(flagAtomDenom)
			amtStr, _ := cmd.Flags().GetString(flagAmount)
			amt, ok := sdkmath.NewIntFromString(strings.TrimSpace(amtStr))
			if !ok {
				return fmt.Errorf("amount: %q não é um inteiro (unidades base)", amtStr)
			}
			msg := &types.MsgLockAtom{
				Depositor: clientCtx.GetFromAddress().String(),
				Denom:     strings.TrimSpace(denom),
				Amount:    amt,
			}
			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), msg)
		},
	}
	cmd.Flags().String(flagAtomDenom, "", "denom ATOM na allowlist (uatom / ibc/<64hex> da 0A)")
	cmd.Flags().String(flagAmount, "", "montante em unidades base (250 ATOM = 250000000)")
	_ = cmd.MarkFlagRequired(flagAtomDenom)
	_ = cmd.MarkFlagRequired(flagAmount)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// NewUnlockAtomCliCmd — devolve o ATOM travado (nunca confisca).
func NewUnlockAtomCliCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "unlock-atom",
		Short: "Unlock the ATOM qualifier (returns the locked ATOM)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			msg := &types.MsgUnlockAtom{
				Depositor: clientCtx.GetFromAddress().String(),
			}
			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), msg)
		},
	}
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// NewReserveGateProposeCliCmd — propõe um movimento da reserva (authority).
func NewReserveGateProposeCliCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reserve-gate-propose",
		Short: "Propose a BTC reserve movement (gov authority only; execution is disabled until the x/gov tally wiring exists, N-02)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			code, _ := cmd.Flags().GetString(flagDestinationCode)
			amtStr, _ := cmd.Flags().GetString(flagAmountBtc)
			burnStr, _ := cmd.Flags().GetString(flagLugBurnAmount)
			amt, ok1 := sdkmath.NewIntFromString(strings.TrimSpace(amtStr))
			if strings.TrimSpace(amtStr) != "" && !ok1 {
				return fmt.Errorf("amount-btc: %q não é um inteiro (satoshis)", amtStr)
			}
			burn, ok2 := sdkmath.NewIntFromString(strings.TrimSpace(burnStr))
			if strings.TrimSpace(burnStr) != "" && !ok2 {
				return fmt.Errorf("lug-burn-amount: %q não é um inteiro (uluggom)", burnStr)
			}
			btcDenom, _ := cmd.Flags().GetString(flagBtcDenom)
			msg := &types.MsgReserveGatePropose{
				Authority:       clientCtx.GetFromAddress().String(),
				DestinationCode: strings.TrimSpace(code),
				AmountBtc:       amt,
				BtcDenom:        strings.TrimSpace(btcDenom),
				LugBurnAmount:   burn,
			}
			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), msg)
		},
	}
	cmd.Flags().String(flagDestinationCode, "", "custody | buyback | emergency (hardcoded, nunca EOA)")
	cmd.Flags().String(flagAmountBtc, "", "BTC a mover (satoshis); emergency exige 0")
	cmd.Flags().String(flagLugBurnAmount, "", "queima proporcional de LUG (uluggom); emergency/custody exigem 0")
	cmd.Flags().String(flagBtcDenom, "", "denom do BTC da reserva (vazio = params)")
	_ = cmd.MarkFlagRequired(flagDestinationCode)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// NewReserveGateExecuteCliCmd — executa (DESABILITADO, N-02: recusa sempre).
func NewReserveGateExecuteCliCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reserve-gate-execute",
		Short: "Execute a reserve-gate proposal (DISABLED until the x/gov tally wiring exists — N-02)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			idStr, _ := cmd.Flags().GetString(flagProposalID)
			var id uint64
			if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
				return fmt.Errorf("proposal-id: %q não é um inteiro", idStr)
			}
			msg := &types.MsgReserveGateExecute{
				Authority:  clientCtx.GetFromAddress().String(),
				ProposalId: id,
			}
			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), msg)
		},
	}
	cmd.Flags().String(flagProposalID, "", "ID da proposta do gate")
	_ = cmd.MarkFlagRequired(flagProposalID)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// NewReserveGateCancelCliCmd — cancela uma proposta pendente (authority).
func NewReserveGateCancelCliCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reserve-gate-cancel",
		Short: "Cancel a pending reserve-gate proposal (gov authority only)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			idStr, _ := cmd.Flags().GetString(flagProposalID)
			var id uint64
			if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
				return fmt.Errorf("proposal-id: %q não é um inteiro", idStr)
			}
			msg := &types.MsgReserveGateCancel{
				Authority:  clientCtx.GetFromAddress().String(),
				ProposalId: id,
			}
			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), msg)
		},
	}
	cmd.Flags().String(flagProposalID, "", "ID da proposta do gate")
	_ = cmd.MarkFlagRequired(flagProposalID)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}
