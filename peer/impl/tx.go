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
