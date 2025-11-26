package impl

import (
	"fmt"
)

type TxType uint8

const (
	TxNameNew TxType = iota
	TxNameFirstUpdate
	TxNameUpdate
)

type NameCoinTX interface {
	GetType() TxType
	GetOwner() string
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
	Nonce     uint64 // To prevent replay attacks

}

func NewNameNewTx(from string, nameHash []byte, fee uint64, nonce uint64) *Transaction {
	return &Transaction{
		Type:      TxNameNew,
		FromOwner: from,
		NameHash:  nameHash,
		Fee:       fee,
		Nonce:     nonce,
	}
}

func NewNameFirstUpdateTx(from string, domain string, salt []byte, value string, fee uint64, nonce uint64) *Transaction {
	return &Transaction{
		Type:       TxNameFirstUpdate,
		FromOwner:  from,
		DomainName: domain,
		Salt:       salt,
		Value:      value,
		Fee:        fee,
		Nonce:      nonce,
	}
}

func NewNameUpdateTx(from string, domain string, value string, fee uint64, nonce uint64) *Transaction {
	return &Transaction{
		Type:       TxNameUpdate,
		FromOwner:  from,
		DomainName: domain,
		Value:      value,
		Fee:        fee,
		Nonce:      nonce,
	}
}

// Implement NamecoinTx interface

func (tx *Transaction) GetType() TxType {
	return tx.Type
}

func (tx *Transaction) GetOwner() string {
	return tx.FromOwner
}

func (k TxType) String() string {
	switch k {
	case TxNameNew:
		return "name_new"
	case TxNameFirstUpdate:
		return "name_firstupdate"
	case TxNameUpdate:
		return "name_update"

	default:
		return fmt.Sprintf("UnknownTxType(%d)", k)
	}
}
