package types

// BusinessCoreAddress is the Luggom Business Core wallet — the x/group policy
// address that receives 7% of every mint (0A, decisão de 13/dez). Direct
// credit, no cliff, no vesting.
//
// It is a COMPILED constant, set at build time with:
//
//	-ldflags "-X luggom/x/luggom/types.BusinessCoreAddress=luggom1..."
//
// Changing it therefore requires a binary upgrade, never a governance vote.
//
// Empty is fail-closed: the split refuses to mint the Business Core slice.
var BusinessCoreAddress = ""
