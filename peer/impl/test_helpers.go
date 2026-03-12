package impl

import (
	"go.dedis.ch/cs438/peer/impl/dns"
	"go.dedis.ch/cs438/peer/impl/transactions"
	"go.dedis.ch/cs438/types"
)

// Node is an exported alias for the internal node type, available in tests.
type Node = node

// GetPendingTxState exposes the pending transaction state for tests.
func GetPendingTxState(n *Node) *transactions.PendingTxState {
	return getPendingTxState(n)
}

// AddPendingTx appends a transaction to the pending queue for tests.
func AddPendingTx(n *Node, tx *types.Transaction) {
	addPendingTx(n, tx)
}

// GetNameCoinState exposes the NameCoin state for tests.
func GetNameCoinState(n *Node) *transactions.NameCoinState {
	return getNameCoinState(n)
}

// GetTokenState exposes the token state for tests.
func GetTokenState(n *Node) *TokenState {
	return getTokenState(n)
}

// SetTokenBalance updates the balance for the given address (testing only).
func SetTokenBalance(n *Node, addr string, balance uint64) {
	ts := getTokenState(n)
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.balances[addr] = balance
}

// GetDNSState exposes the DNS state for tests.
func GetDNSState(n *Node) *dns.DNSState {
	return n.getDNSState()
}
