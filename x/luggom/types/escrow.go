package types

// EscrowTrade é a struct GERADA (genesis.pb.go, a partir de genesis.proto) —
// desde a 0A o tipo vive no proto gerado, com o MESMO formato de fio da antiga
// struct manual (campos 1–9). Este ficheiro manual foi substituído pela
// geração; fica só a constante e a nota. O enum EscrowStatus continua em
// tx.pb.go (gerado de tx.proto).

// DefaultEscrowTimeoutMinutes is the default trade timeout (60 min, §13.24).
const DefaultEscrowTimeoutMinutes = uint32(60)
