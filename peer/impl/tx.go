package impl

import (
	"fmt"

	"golang.org/x/xerrors"
)

type TxType uint8

// dummy interface to get the current height of blockchain
type BlockChain struct {
	height uint64
}

func (b *BlockChain) getHeight() uint64 {
	return b.height
}

var b BlockChain

const (
	TxNameNew TxType = iota
	TxNameFirstUpdate
	TxNameUpdate
)

// Dummy const, should be updated to meaningful values
const NameNewFee uint64 = 2
const NameFirstUpdateFee uint8 = 2
const NameUpdateFee uint8 = 2
const MinCommitDelay uint64 = 10
const MaxCommitDelay uint64 = 64

type NameCoinTX interface {

	//Transaction validation
	ValidateBasic() error // Validate that a transaction is well formed (e.g correct field present for a name_new tx)
	ValidateTx() error    // Validate that the transaction is valid regarding the blockchain state

	//Information about transaction
	GetType() TxType
	GetOwner() string

	//Transaction action
	BroadcastTx()   // Broadcast a transaction
	ApplyTx() error // Apply the transaction to the blockchain
	Sign() error
}

// Transaction implements NameCoinTX
type Transaction struct {
	NameCoinTX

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

// Create a name_new transaction
func NewNameNewTx(from string, nameHash []byte, fee uint64, signature []byte) *Transaction {
	return &Transaction{
		Type:      TxNameNew,
		FromOwner: from,
		NameHash:  nameHash,
		Fee:       fee,
		Signature: signature,
	}
}

// Create a name_firstupdate tx
func NewNameFirstUpdateTx(from string, domain string, salt []byte, value string, fee uint64, signature []byte) *Transaction {
	nameHash := ComputeNameHash(domain, salt)
	return &Transaction{
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		FromOwner:  from,
		DomainName: domain,
		Salt:       salt,
		Value:      value,
		Fee:        fee,
		Signature:  signature,
	}
}

// Create a name_update tx
func NewNameUpdateTx(from string, domain string, value string, fee uint64, signature []byte) *Transaction {
	return &Transaction{
		Type:       TxNameUpdate,
		FromOwner:  from,
		DomainName: domain,
		Value:      value,
		Fee:        fee,
		Signature:  signature,
	}
}

// Implement NamecoinTx interface
// returns the tx type
func (tx *Transaction) GetType() TxType {
	return tx.Type
}

// return creator of the tx, this is NOT the domain owner
func (tx *Transaction) GetOwner() string {
	return tx.FromOwner
}

func (tx TxType) String() string {
	switch tx {
	case TxNameNew:
		return "name_new"
	case TxNameFirstUpdate:
		return "name_firstupdate"
	case TxNameUpdate:
		return "name_update"

	default:
		return fmt.Sprintf("UnknownTxType(%d)", tx)
	}
}

// Validate the formatting of the tx (required/forbidden fields/consistency)
func (tx *Transaction) ValidateFormatTx() error {

	switch tx.Type {

	case TxNameNew:
		return tx.validateBasicNameNewTx()

	case TxNameFirstUpdate:
		return tx.validateBasicNameFirstUpdateTx()
	case TxNameUpdate:
		return tx.validateBasicNameUpdateTx()
	default:
		return fmt.Errorf("unknown transaction type %d", tx.Type)
	}
}

// Validate tx in functions of the state of the blockchain and past transactions
// currHeight is the current height of the blockchain
func (s *NameCoinState) ValidateStateTx(tx *Transaction, currHeight uint64) error {

	switch tx.Type {

	case TxNameNew:
		return s.validateStateNameNewTx(tx)
	case TxNameFirstUpdate:
		return s.validateStateNameFirstUpdateTx(tx, currHeight)
	case TxNameUpdate:
		return s.validateStateNameUpdateTx(tx, currHeight)
	default:
		return xerrors.Errorf("unknown transaction type %d", tx.Type)
	}
}
