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

// BlockMsg is used to share blocks between nodes for longest chain consensus
type BlockMsg struct {
	Block BlockData
}

// ChainRequestMsg is used by new peers to request the blockchain from existing peers
type ChainRequestMsg struct {
	// RequestID is a unique identifier for this request
	RequestID string
}

// ChainResponseMsg is used to respond to chain requests with the full blockchain
type ChainResponseMsg struct {
	// RequestID matches the request
	RequestID string
	// Blocks contains the full blockchain from genesis to tip
	Blocks []BlockData
}

// BlockData represents a blockchain block for sharing between nodes
type BlockData struct {
	Index        int
	Timestamp    int64
	PrevHash     []byte
	Hash         []byte
	Nonce        uint64
	Miner        string
	Transactions []BlockTransaction
}

// BlockTransaction represents a transaction in a shared block
type BlockTransaction struct {
	ID   []byte
	Data []byte
}

// Transaction implements NameCoinTX
type Transaction struct {

	// Transaction type: 0: "name_new"; 1: "name_firsupdate"; 2: "name_update"
	Type TxType

	// Fee paid in token with the transaction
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
