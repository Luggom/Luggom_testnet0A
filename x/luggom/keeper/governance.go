package keeper

// NOTA (R-20, 0A): este ficheiro continha GetFounderVotingPower (devolvia
// sempre "not yet implemented") e CanVeto (sem callers) — código morto
// removido na 0A. O peso de voto real vive em x/luggom/govtally (wrap.go) e no
// patch do tally ponderado (deps/cosmos-sdk/x/gov/keeper/luggom_weighted_tally.go),
// com o piso do fundador da decisão R-07. Ligar um veto de fundador exigiria
// implementar GetFounderVotingPower de verdade — não ressuscitar stubs.
