package peer

import (
	"crypto/sha256"

	"golang.org/x/xerrors"
)

type TxType uint8

type NameCoinTX interface {

	//Transaction validation
	ValidateFormatTx(tx *Transaction) error               // Validate that a transaction is well formed (e.g correct field present for a name_new tx)
	ValidateStateTx(tx *Transaction, height uint64) error // Validate that the transaction is valid regarding the blockchain state

	//Processing of the transactions
	ProcessNameNewEntry(tx *Transaction, commitHeight uint64) error
	ProcessNameFirstUpdatate(tx *Transaction, registeredHeight uint64) error
	ProcessNameUpdate(tx *Transaction)
	ApplyTx(tx *Transaction) error // Apply the transaction to namecoin state

	//Transaction action
	RegisterDomain(name string, fee uint8) error
	Transfer(name string, from string, to string, fee uint8) error
	Renew(name string, fee uint8) error
	Sign(tx *Transaction) (*Transaction, error) // Cryptographically signs a transaction with privat keys of node
}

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
const ExpirationDelay uint64 = 360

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

// Validate the format of transaction
func (tx *Transaction) ValidateBasicNameNewTx() error {

	if tx.Type != TxNameNew {
		return xerrors.Errorf("Not a name_new tx")
	}

	//required field
	if len(tx.NameHash) == 0 {
		return xerrors.Errorf("name_new must include NameHash")
	}
	if tx.FromOwner == "" {
		return xerrors.Errorf("name_new must include FromOwner")
	}

	if len(tx.Signature) == 0 {
		return xerrors.Errorf("name_new must include Signature")
	}

	//forbidden fields
	if tx.DomainName != "" {
		return xerrors.Errorf("name_new must NOT include domain name")
	}
	if tx.Value != "" {
		return xerrors.Errorf("name_new must NOT include value")
	}
	if len(tx.Salt) != 0 {
		return xerrors.Errorf("name_new must Not include Salt")
	}
	if tx.ToOwner != "" {
		return xerrors.Errorf("Name_new must NOT include ToOwner")
	}

	return nil
}
func (tx *Transaction) ValidateBasicNameFirstUpdateTx() error {

	if tx.Type != TxNameFirstUpdate {
		return xerrors.Errorf("Not a name_firstupdate tx")
	}

	//required field
	if tx.DomainName == "" {
		return xerrors.Errorf("name_firstupdate must include Domain Name")
	}
	if len(tx.Salt) == 0 {
		return xerrors.Errorf("name_firstupdate must include Salt")
	}
	if len(tx.Signature) == 0 {
		return xerrors.Errorf("name_firstupdate must include Signature")
	}
	if tx.Fee < uint64(NameFirstUpdateFee) {
		return xerrors.Errorf("name_firstupdate insufficient fee")
	}
	if len(tx.Value) == 0 {
		return xerrors.Errorf("name_firstupdate doesn't link domain to metadata")
	}
	hash := ComputeTxNameHash(tx.DomainName, tx.Salt)

	if string(tx.NameHash) != string(hash) {
		return xerrors.Errorf("namefirstupdate wrong hash")
	}

	return nil
}

func (tx *Transaction) ValidateBasicNameUpdateTx() error {

	if tx.Type != TxNameUpdate {
		return xerrors.Errorf("Not a name_update tx")
	}

	if len(tx.Signature) == 0 {
		return xerrors.Errorf("name_update must include Signature")
	}
	return nil
}

// Validate the formatting of the tx (required/forbidden fields/consistency)
func (tx *Transaction) ValidateFormatTx() error {

	switch tx.Type {

	case TxNameNew:
		return tx.ValidateBasicNameNewTx()

	case TxNameFirstUpdate:
		return tx.ValidateBasicNameFirstUpdateTx()
	case TxNameUpdate:
		return tx.ValidateBasicNameUpdateTx()
	default:
		return xerrors.Errorf("unknown transaction type %d", tx.Type)
	}
}
func ComputeTxNameHash(domain string, salt []byte) []byte {
	h := sha256.New()

	// Write salt bytes
	h.Write(salt)

	// Write domain name bytes
	h.Write([]byte(domain))

	return h.Sum(nil)
}
