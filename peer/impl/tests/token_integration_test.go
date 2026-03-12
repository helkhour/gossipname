package impl_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/peer/impl"
	"go.dedis.ch/cs438/transport/channel"
)

// TestTokenEconomy_InitialBalance verifies that peers start with 5 tokens
func TestTokenEconomy_InitialBalance(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, impl.NewPeer, transp, "127.0.0.1:0")
	defer node1.Stop()

	// Get token state - TestNode embeds peer.Peer, so we can cast directly
	n, ok := node1.Peer.(*impl.Node)
	require.True(t, ok, "peer should be of type *impl.Node")
	tokenState := impl.GetTokenState(n)
	require.NotNil(t, tokenState)

	// Check initial balance
	addr := node1.GetAddr()
	balance := tokenState.GetBalance(addr)
	require.Equal(t, uint64(5), balance, "peer should start with 5 tokens")
}

// TestTokenEconomy_MinerReward verifies that miners receive rewards
func TestTokenEconomy_MinerReward(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, impl.NewPeer, transp, "127.0.0.1:0")
	defer node1.Stop()

	n, ok := node1.Peer.(*impl.Node)
	require.True(t, ok, "peer should be of type *impl.Node")
	tokenState := impl.GetTokenState(n)
	addr := node1.GetAddr()

	// Initial balance
	initialBalance := tokenState.GetBalance(addr)
	require.Equal(t, uint64(5), initialBalance)

	// Manually create and add name_new transaction (avoiding RegisterDomain which blocks on waitBlocks)
	nameHash := []byte("testhash")
	txNameNew := impl.NewNameNewTx(addr, nameHash, 2, n.Sign(addr))

	ps := impl.GetPendingTxState(n)
	ps.Add(txNameNew)

	// Wait for transaction to be added to pending
	time.Sleep(50 * time.Millisecond)

	// Mine a block
	blk := n.MinePendingBlock()
	require.NotNil(t, blk, "block should be mined")

	// Check balance: initial(5) - fee(2) + reward(20) = 23
	newBalance := tokenState.GetBalance(addr)
	expectedBalance := initialBalance - 2 + tokenState.RewardPerBlock
	require.Equal(t, expectedBalance, newBalance, "miner should receive reward minus fee")
}

// TestTokenEconomy_FeeEnforcement verifies that transactions without sufficient tokens are rejected
func TestTokenEconomy_FeeEnforcement(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, impl.NewPeer, transp, "127.0.0.1:0")
	defer node1.Stop()

	n, ok := node1.Peer.(*impl.Node)
	require.True(t, ok, "peer should be of type *impl.Node")
	tokenState := impl.GetTokenState(n)
	addr := node1.GetAddr()

	// Drain all tokens
	impl.SetTokenBalance(n, addr, 0)

	// Manually create and add transaction
	nameHash := []byte("testhash")
	txNameNew := impl.NewNameNewTx(addr, nameHash, 2, n.Sign(addr))

	ps := impl.GetPendingTxState(n)
	ps.Add(txNameNew)

	// Wait for transaction to be added
	time.Sleep(50 * time.Millisecond)

	// Try to mine - should fail due to insufficient tokens
	blk := n.MinePendingBlock()
	require.Nil(t, blk, "block should not be mined when insufficient tokens for fees")

	// Blockchain should still only have genesis (no blocks mined due to insufficient tokens)
	bc := n.GetBlockchain()
	require.Equal(t, 1, bc.Length(), "no blocks should be mined without tokens for fees")

	// Balance should remain 0
	require.Equal(t, uint64(0), tokenState.GetBalance(addr))
}

// TestTokenEconomy_MultipleTransactions verifies token economy with multiple transactions
func TestTokenEconomy_MultipleTransactions(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, impl.NewPeer, transp, "127.0.0.1:0")
	defer node1.Stop()

	n, ok := node1.Peer.(*impl.Node)
	require.True(t, ok, "peer should be of type *impl.Node")
	tokenState := impl.GetTokenState(n)
	addr := node1.GetAddr()

	// Initial: 5 tokens
	require.Equal(t, uint64(5), tokenState.GetBalance(addr))

	// Add first transaction (name_new costs 2)
	tx1 := impl.NewNameNewTx(addr, []byte("hash1"), 2, n.Sign(addr))
	ps := impl.GetPendingTxState(n)
	ps.Add(tx1)
	time.Sleep(50 * time.Millisecond)

	// Mine block 1
	blk1 := n.MinePendingBlock()
	require.NotNil(t, blk1)
	// Balance: 5 - 2 + 20 = 23

	// Add second transaction (another name_new costs 2)
	tx2 := impl.NewNameNewTx(addr, []byte("hash2"), 2, n.Sign(addr))
	ps.Add(tx2)
	time.Sleep(50 * time.Millisecond)

	// Mine block 2
	blk2 := n.MinePendingBlock()
	require.NotNil(t, blk2)
	// Balance: 23 - 2 + 20 = 41

	finalBalance := tokenState.GetBalance(addr)
	require.Equal(t, uint64(41), finalBalance, "balance should reflect fees and rewards")

	// Verify blockchain has 3 blocks (genesis + 2 mined)
	bc := n.GetBlockchain()
	require.Equal(t, 3, bc.Length())
}

// TestTokenEconomy_MinerFieldSet verifies that miner field is set correctly
func TestTokenEconomy_MinerFieldSet(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, impl.NewPeer, transp, "127.0.0.1:0")
	defer node1.Stop()

	n, ok := node1.Peer.(*impl.Node)
	require.True(t, ok, "peer should be of type *impl.Node")
	addr := node1.GetAddr()

	// Manually add transaction
	nameHash := []byte("testhash")
	txNameNew := impl.NewNameNewTx(addr, nameHash, 2, n.Sign(addr))

	ps := impl.GetPendingTxState(n)
	ps.Add(txNameNew)
	time.Sleep(50 * time.Millisecond)

	// Mine a block
	blk := n.MinePendingBlock()
	require.NotNil(t, blk)

	// Check miner field
	require.Equal(t, addr, blk.Miner, "miner field should be set to node address")

	// Verify block is in blockchain
	bc := n.GetBlockchain()
	lastBlock := bc.LastBlock()
	require.Equal(t, addr, lastBlock.Miner, "miner field should persist in blockchain")
}

// TestTokenEconomy_InsufficientTokensForFee verifies that transactions are dropped when insufficient tokens
func TestTokenEconomy_InsufficientTokensForFee(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, impl.NewPeer, transp, "127.0.0.1:0")
	defer node1.Stop()

	n, ok := node1.Peer.(*impl.Node)
	require.True(t, ok, "peer should be of type *impl.Node")
	tokenState := impl.GetTokenState(n)
	addr := node1.GetAddr()

	// Set balance to 1 token (insufficient for name_new which costs 2)
	impl.SetTokenBalance(n, addr, 1)

	// Manually create and add transaction
	nameHash := []byte("testhash")
	txNameNew := impl.NewNameNewTx(addr, nameHash, 2, n.Sign(addr))

	ps := impl.GetPendingTxState(n)
	ps.Add(txNameNew)
	time.Sleep(50 * time.Millisecond)

	// Try to mine - should fail due to insufficient tokens
	blk := n.MinePendingBlock()
	require.Nil(t, blk, "block should not be mined when insufficient tokens for fees")

	// Balance should remain 1 (no fee charged, no reward)
	require.Equal(t, uint64(1), tokenState.GetBalance(addr))

	// Blockchain should only have genesis
	bc := n.GetBlockchain()
	require.Equal(t, 1, bc.Length())
}

// TestTokenEconomy_FeesVaryByTransactionType verifies different transaction types have different fees
func TestTokenEconomy_FeesVaryByTransactionType(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, impl.NewPeer, transp, "127.0.0.1:0")
	defer node1.Stop()

	n, ok := node1.Peer.(*impl.Node)
	require.True(t, ok, "peer should be of type *impl.Node")
	tokenState := impl.GetTokenState(n)

	// Check fee structure
	require.Equal(t, uint64(2), tokenState.FeeNameNew, "name_new fee should be 2")
	require.Equal(t, uint64(2), tokenState.FeeFirstUpdate, "name_firstupdate fee should be 2")
	require.Equal(t, uint64(1), tokenState.FeeUpdate, "name_update fee should be 1")
	require.Equal(t, uint64(20), tokenState.RewardPerBlock, "block reward should be 20")
}
