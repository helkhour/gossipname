package types

type TxType uint8

// Dummy const, should be updated to meaningful values
const NameNewFee uint64 = 2
const NameFirstUpdateFee uint8 = 2
const NameUpdateFee uint8 = 2
const MinCommitDelay uint64 = 10
const MaxCommitDelay uint64 = 64
const ExpirationDelay uint64 = 360

const (
	TxNameNew TxType = iota
	TxNameFirstUpdate
	TxNameUpdate
)

type TxMsg struct {
	Tx Transaction
}

// Transaction implements NameCoinTX
type Transaction struct {

	// Transaction type: 0: "name_new"; 1: "name_firsupdate"; 2: "name_update"
	Type TxType

	// Fee paid in tolen with the transaction
	Fee uint64

	// Fields in the transaction vary by type

	// Salted hash of the name: name_new
	NameHash []byte

	// name_firstupdate + name_update
	// (revealed at name_firstupdate)
	// Salt for replay protection
	DomainName string
	Value      string //IP address or data (arbitrary)
	Salt       []byte

	FromOwner string
	ToOwner   string

	//Security: authentification + mitigation against replay attacks
	Signature []byte
}
