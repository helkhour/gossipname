package impl

import (
	"fmt"

	"go.dedis.ch/cs438/peer"

	"golang.org/x/xerrors"
)

// dummy interface to get the current height of blockchain
type BlockChain struct {
	height uint64
}

func (b *BlockChain) getHeight() uint64 {
	return b.height
}

var b BlockChain

// Create a name_new transaction
func NewNameNewTx(from string, nameHash []byte, fee uint64, signature []byte) *peer.Transaction {
	return &peer.Transaction{
		Type:      peer.TxNameNew,
		FromOwner: from,
		NameHash:  nameHash,
		Fee:       fee,
		Signature: signature,
	}
}

// Create a name_firstupdate tx
func NewNameFirstUpdateTx(from string, domain string,
	salt []byte,
	value string,
	fee uint64,
	sign []byte) *peer.Transaction {

	nameHash := peer.ComputeTxNameHash(domain, salt)
	return &peer.Transaction{
		Type:       peer.TxNameFirstUpdate,
		NameHash:   nameHash,
		FromOwner:  from,
		DomainName: domain,
		Salt:       salt,
		Value:      value,
		Fee:        fee,
		Signature:  sign,
	}
}

// Create a name_update tx
func NewNameUpdateTx(from string, domain string, value string, fee uint64, signature []byte) *peer.Transaction {
	return &peer.Transaction{
		Type:       peer.TxNameUpdate,
		FromOwner:  from,
		DomainName: domain,
		Value:      value,
		Fee:        fee,
		Signature:  signature,
	}
}

// Implement NamecoinTx interface
// returns the tx type
func (n *node) GetTxType(tx *peer.Transaction) peer.TxType {
	return tx.Type
}

// return creator of the tx, this is NOT the domain owner
func (n *node) GetTxOwner(tx *peer.Transaction) string {
	return tx.FromOwner
}

func (n *node) String(tx *peer.Transaction) string {
	switch tx.Type {
	case peer.TxNameNew:
		return "name_new"
	case peer.TxNameFirstUpdate:
		return "name_firstupdate"
	case peer.TxNameUpdate:
		return "name_update"

	default:
		return fmt.Sprintf("UnknownTxType(%d)", tx.Type)
	}
}

// Validate tx in functions of the state of the blockchain and past transactions
// currHeight is the current height of the blockchain
func (n *node) ValidateStateTx(tx *peer.Transaction, currHeight uint64) error {

	switch tx.Type {

	case peer.TxNameNew:
		return n.validateStateNameNewTx(tx)
	case peer.TxNameFirstUpdate:
		return n.validateStateNameFirstUpdateTx(tx, currHeight)
	case peer.TxNameUpdate:
		return n.validateStateNameUpdateTx(tx, currHeight)
	default:
		return xerrors.Errorf("unknown transaction type %d", tx.Type)
	}
}

//Transaction logic

func (n *node) ProcessNameNewEntry(tx *peer.Transaction, commitHeight uint64) error {

	// Validation of the name_new tx

	// Modification of the transactions state, commit
	err := setNameNewEntry(n, tx, commitHeight)
	return err
}
func (n *node) ProcessNameFirstUpdatate(tx *peer.Transaction, registerHeight uint64) error {
	// Validation of the transaction

	// Updates the domain name entry
	err := setNameFirstUpdateEntry(n, tx, registerHeight)
	return err
}

func (n *node) ProcessNameUpdate(tx *peer.Transaction) error {

	// Validation of the transaction

	// Update of the transactions State
	return nil
}

func (n *node) RegisterDomain(name string, fee uint8) error {

	//Create a name_new transaction

	//Broadcast the transaction

	//wait a few blocks

	//Create a name_firstupdate

	// Broadcast name_firstupdate

	return nil
}

func (n *node) Transfer(name string, from string, to string, fee uint8) error {

	// Create a name_update Tx

	// Broadcast the name_update transaction

	return nil

}

func (n *node) Renew(name string, fee uint8) error {

	// Create a name_update Tx

	// Broadcast name_update Tx

	return nil

}

func (n *node) ApplyTx(tx *peer.Transaction) error {

	//switch case on the tx Type

	//call handler for given type

	return nil
}

func (n *node) Sign(tx *peer.Transaction) (*peer.Transaction, error) {

	return nil, nil
}
