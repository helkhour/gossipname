package types

import (
	"crypto/sha256"
	"fmt"

	"golang.org/x/xerrors"
)

func (msg TxMsg) NewEmpty() Message {
	return &TxMsg{}
}

func (msg TxMsg) Name() string {
	return "txmsg"
}

func (msg TxMsg) String() string {
	return fmt.Sprintf("{txmsg %d from %s}", msg.tx.Type, msg.tx.FromOwner)

}

func (msg TxMsg) HTML() string {
	return ""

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
	if tx.NameHash == nil {
		return xerrors.Errorf("namefirstupdate no hash")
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
