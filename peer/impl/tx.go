package impl

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"

	"go.dedis.ch/cs438/types"
	"golang.org/x/xerrors"
)

// dummy interface to get the current height of blockchain
//type BlockChain struct {
//	height uint64
//}
//
//func (b *BlockChain) getHeight() uint64 {
//	return b.height
//}

//var b BlockChain

// Create a name_new transaction
func NewNameNewTx(from string, nameHash []byte, fee uint64, signature []byte) *types.Transaction {
	return &types.Transaction{
		Type:      types.TxNameNew,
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
	sign []byte) *types.Transaction {

	nameHash := types.ComputeTxNameHash(domain, salt)
	return &types.Transaction{
		Type:       types.TxNameFirstUpdate,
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
func NewNameUpdateTx(from string, domain string, value string, fee uint64, signature []byte) *types.Transaction {
	return &types.Transaction{
		Type:       types.TxNameUpdate,
		FromOwner:  from,
		DomainName: domain,
		Value:      value,
		Fee:        fee,
		Signature:  signature,
	}
}

// Implement NamecoinTx interface
// returns the tx type
func (n *node) GetTxType(tx *types.Transaction) types.TxType {
	return tx.Type
}

// return creator of the tx, this is NOT the domain owner
func (n *node) GetTxOwner(tx *types.Transaction) string {
	return tx.FromOwner
}

func (n *node) String(tx *types.Transaction) string {
	switch tx.Type {
	case types.TxNameNew:
		return "name_new"
	case types.TxNameFirstUpdate:
		return "name_firstupdate"
	case types.TxNameUpdate:
		return "name_update"

	default:
		return fmt.Sprintf("UnknownTxType(%d)", tx.Type)
	}
}

// Validate tx in functions of the state of the blockchain and past transactions
// currHeight is the current height of the blockchain
func (n *node) ValidateStateTx(tx *types.Transaction, currHeight uint64) error {

	switch tx.Type {

	case types.TxNameNew:
		return n.validateStateNameNewTx(tx)
	case types.TxNameFirstUpdate:
		return n.validateStateNameFirstUpdateTx(tx, currHeight)
	case types.TxNameUpdate:
		return n.validateStateNameUpdateTx(tx, currHeight)
	default:
		return xerrors.Errorf("unknown transaction type %d", tx.Type)
	}
}

//Transaction logic

func (n *node) ProcessNameNewEntry(tx *types.Transaction, commitHeight uint64) error {

	// Validation of the name_new tx
	err := tx.ValidateFormatTx()
	if err != nil {
		return xerrors.Errorf("tx format error: %w", err)
	}
	err = n.ValidateStateTx(tx, uint64(n.GetBlockchain().LastBlock().Index))
	if err != nil {
		return xerrors.Errorf("tx state error: %w", err)
	}

	// Modification of the transactions state, commit
	err = setNameNewEntry(n, tx, commitHeight)
	return err
}
func (n *node) ProcessNameFirstUpdatate(tx *types.Transaction, registerHeight uint64) error {
	// Validation of the transaction
	err := tx.ValidateFormatTx()
	if err != nil {
		return xerrors.Errorf("tx format error:")
	}

	err = n.ValidateStateTx(tx, registerHeight)
	if err != nil {
		return xerrors.Errorf("tx state error: %w", err)
	}

	// Updates the domain name entry
	err = setNameFirstUpdateEntry(n, tx, registerHeight)
	if err != nil {
		return xerrors.Errorf("Error updating domain: %w", err)
	}
	//delete the commit entry
	deleteCommitEntry(n, tx.NameHash)

	return err
}

func (n *node) ProcessNameUpdate(tx *types.Transaction) error {

	// Validation of the transaction
	err := tx.ValidateFormatTx()
	if err != nil {
		return xerrors.Errorf("tx format error:")
	}

	err = n.ValidateStateTx(tx, uint64(n.GetBlockchain().LastBlock().Index))
	if err != nil {
		return xerrors.Errorf("tx state error: %w", err)
	}
	// Update of the transactions State
	// replace the value store in domain and extend Expiration by
	// Expiration Delay
	updateDomain(n, tx.DomainName, tx.Value, uint64(n.GetBlockchain().LastBlock().Index))

	return nil
}

func (n *node) RegisterDomain(name string, fee uint64) error {

	// Create a name_new transaction
	// Compute name hash of the name and a random salt

	salt := make([]byte, 32)
	_, err := rand.Read(salt)

	if err != nil {
		return err
	}

	nameHash := types.ComputeTxNameHash(name, salt)

	signature := n.Sign(name)

	txNameNew := NewNameNewTx(n.conf.Socket.GetAddress(), nameHash, fee, signature)
	// Validate the format of the transaction
	err = txNameNew.ValidateFormatTx()

	if err != nil {
		return xerrors.Errorf("tx format error: %w", err)
	}
	// Embed the transaction within a msg
	txMsg := &types.TxMsg{Tx: *txNameNew}

	transportMsg, err := n.conf.MessageRegistry.MarshalMessage(txMsg)

	if err != nil {
		return xerrors.Errorf("Error marshalling tx msg: %w", err)
	}
	// Broadcast the transaction
	n.Broadcast(transportMsg)

	// Wait a few blocks (this should be blocking)
	n.waitBlocks()
	// Create a name_firstupdate
	txFirstUpdate := NewNameFirstUpdateTx(n.conf.Socket.GetAddress(),
		name,
		salt,
		n.conf.Socket.GetAddress(),
		fee,
		signature)
	txFiUpMsg := &types.TxMsg{Tx: *txFirstUpdate}

	transportMsgFU, err := n.conf.MessageRegistry.MarshalMessage(txFiUpMsg)
	if err != nil {
		return xerrors.Errorf("error marshalling name_firstupdate tx : %w", err)
	}

	// Broadcast name_firstupdate
	n.Broadcast(transportMsgFU)

	return nil
}

func (n *node) Transfer(name string, from string, to string, fee uint64) error {

	// Create a name_update Tx
	txNameUpdate := NewNameUpdateTx(from, name, to, fee, n.Sign(n.conf.Socket.GetAddress()))

	err := txNameUpdate.ValidateFormatTx()
	if err != nil {
		return xerrors.Errorf("error formating tx: %w", err)
	}
	err = n.ValidateStateTx(txNameUpdate, uint64(n.GetBlockchain().LastBlock().Index))
	if err != nil {
		return xerrors.Errorf("error tx state: %w", err)
	}

	txMsg := &types.TxMsg{Tx: *txNameUpdate}

	transportMsg, err := n.conf.MessageRegistry.MarshalMessage(txMsg)

	if err != nil {
		return xerrors.Errorf("error marshalling name_update: %w", err)
	}
	// Broadcast the name_update transaction
	n.Broadcast(transportMsg)

	return nil

}

func (n *node) Renew(name string, fee uint64) error {
	// Retrieve current value for domain
	// eithe assume its IP or go in dns ?
	// I guess we can assume its the node IP
	// as we sign each transaction

	// Create a name_update Tx
	addr := n.conf.Socket.GetAddress()
	txNameUpdate := NewNameUpdateTx(addr, name, addr, fee, n.Sign(addr))
	// Broadcast name_update Tx
	txMsg := &types.TxMsg{Tx: *txNameUpdate}
	transportMsg, err := n.conf.MessageRegistry.MarshalMessage(txMsg)

	if err != nil {
		return xerrors.Errorf("error marshalling tx msg: %w", err)
	}

	n.Broadcast(transportMsg)

	return nil

}

func (n *node) ApplyTx(tx *types.Transaction) error {

	//switch case on the tx Type
	switch tx.Type {
	case types.TxNameNew:
		err := n.ProcessNameNewEntry(tx, uint64(n.GetBlockchain().LastBlock().Index))
		if err != nil {
			return xerrors.Errorf("error processing tx name_new: %w", err)
		}
	case types.TxNameFirstUpdate:
		err := n.ProcessNameFirstUpdatate(tx, uint64(n.GetBlockchain().LastBlock().Index))

		if err != nil {
			return xerrors.Errorf("error processing tx name_firstupdate: %w", err)
		}
	case types.TxNameUpdate:
		err := n.ProcessNameUpdate(tx)

		if err != nil {
			return xerrors.Errorf("error process tx name_update: %w", err)
		}
	default:
		return xerrors.Errorf("Unknown type: %w", tx.Type)
	}

	return nil
}

// For now hashs the addr with "privateKey"
// Should be updated to a mechanism of public/private key for true security
func (n *node) Sign(addr string) []byte {

	h := sha256.New()

	// Write salt bytes
	h.Write([]byte(addr))
	key := "privateKey"
	h.Write([]byte(key))
	signature := h.Sum(nil)

	return signature
}
