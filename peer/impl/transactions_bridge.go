package impl

import (
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/peer/impl/transactions"
	"go.dedis.ch/cs438/types"
	"golang.org/x/xerrors"
)

func (n *node) txMgr() *transactions.Manager {
	if n.txManager == nil {
		n.txManager = transactions.NewManager(transactions.Config{
			Registry:   n.conf.MessageRegistry,
			Broadcast:  n.Broadcast,
			Address:    n.getAddress,
			Blockchain: n.GetBlockchain,
			Logger:     plog,
		})
	}
	return n.txManager
}

func (n *node) getAddress() string {
	if n.conf.Socket == nil {
		return ""
	}
	return n.conf.Socket.GetAddress()
}

func (n *node) ValidateFormatTx(tx *types.Transaction) error {
	if tx == nil {
		return xerrors.Errorf("nil transaction")
	}
	return tx.ValidateFormatTx()
}

func (n *node) ValidateStateTx(tx *types.Transaction, currHeight uint64) error {
	return n.txMgr().ValidateStateTx(tx, currHeight)
}

func (n *node) ProcessNameNewEntry(tx *types.Transaction, commitHeight uint64) error {
	return n.txMgr().ProcessNameNewEntry(tx, commitHeight)
}

func (n *node) ProcessNameFirstUpdatate(tx *types.Transaction, registeredHeight uint64) error {
	return n.txMgr().ProcessNameFirstUpdatate(tx, registeredHeight)
}

func (n *node) ProcessNameUpdate(tx *types.Transaction) error {
	return n.txMgr().ProcessNameUpdate(tx)
}

func (n *node) ApplyTx(tx *types.Transaction) error {
	return n.txMgr().ApplyTx(tx)
}

func (n *node) RegisterDomain(name string, fee uint64) error {
	return n.txMgr().RegisterDomain(name, fee)
}

func (n *node) Transfer(name string, from string, to string, fee uint64) error {
	return n.txMgr().Transfer(name, from, to, fee)
}

func (n *node) Renew(name string, fee uint64) error {
	return n.txMgr().Renew(name, fee)
}

func (n *node) Sign(addr string) []byte {
	return n.txMgr().Sign(addr)
}

// Transaction constructors
func NewNameNewTx(from string, nameHash []byte, fee uint64, signature []byte) *types.Transaction {
	return transactions.NewNameNewTx(from, nameHash, fee, signature)
}

func NewNameFirstUpdateTx(from string, domain string, salt []byte, value string, fee uint64, sign []byte) *types.Transaction {
	return transactions.NewNameFirstUpdateTx(from, domain, salt, value, fee, sign)
}

func NewNameUpdateTx(from string, domain string, value string, fee uint64, signature []byte) *types.Transaction {
	return transactions.NewNameUpdateTx(from, domain, value, fee, signature)
}

func (n *node) GetTxType(tx *types.Transaction) types.TxType {
	return n.txMgr().GetTxType(tx)
}

func (n *node) GetTxOwner(tx *types.Transaction) string {
	return n.txMgr().GetTxOwner(tx)
}

func (n *node) String(tx *types.Transaction) string {
	return n.txMgr().String(tx)
}

// Helpers used across the package and tests (kept for compatibility).
func getPendingTxState(n *node) *transactions.PendingTxState {
	return n.txMgr().PendingTxState()
}

func addPendingTx(n *node, tx *types.Transaction) {
	n.txMgr().AddPendingTx(tx)
}

func getNameCoinState(n *node) *transactions.NameCoinState {
	return n.txMgr().NameCoinState()
}

func applyBlockToNameCoinState(n *node, blockHeight uint64, acceptedTxs []*types.Transaction) {
	n.txMgr().ApplyBlockToState(blockHeight, acceptedTxs)
}

func encodeNamecoinTxToBlockTx(tx *types.Transaction) *blockchain.Transaction {
	return transactions.EncodeNamecoinTxToBlockTx(tx)
}
