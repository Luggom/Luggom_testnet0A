package types

import sdkmath "cosmossdk.io/math"

// PreSalePosition é a struct GERADA (genesis.pb.go, a partir de genesis.proto)
// — desde a 0A o tipo vive no proto gerado, com o MESMO formato de fio da
// antiga struct manual. Este ficheiro mantém só o helper de vesting.

// VestedAt devolve o LUG já vestido à hora `now` (Unix). Linear: 0 antes do
// início, TotalLug no fim, proporcional no meio. Nunca abaixo de zero nem acima
// do total.
func (p PreSalePosition) VestedAt(now int64) sdkmath.Int {
	if p.TotalLug.IsNil() || !p.TotalLug.IsPositive() {
		return sdkmath.ZeroInt()
	}
	if now <= p.StartTime {
		return sdkmath.ZeroInt()
	}
	if now >= p.EndTime {
		return p.TotalLug
	}
	span := p.EndTime - p.StartTime
	if span <= 0 {
		return p.TotalLug
	}
	return p.TotalLug.MulRaw(now - p.StartTime).QuoRaw(span)
}
