package unit

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/types"
)

// TestLongestChain_BlockMessageType tests BlockMsg message type
func TestLongestChain_BlockMessageType(t *testing.T) {
	// Test that BlockMsg implements Message interface correctly
	msg := &types.BlockMsg{}
	require.NotNil(t, msg)

	// Test NewEmpty
	empty := msg.NewEmpty()
	require.NotNil(t, empty)
	_, ok := empty.(*types.BlockMsg)
	require.True(t, ok, "NewEmpty should return *BlockMsg")

	// Test Name
	require.Equal(t, "blockmsg", msg.Name())

	// Test String
	str := msg.String()
	require.Contains(t, str, "blockmsg")
}

// TestLongestChain_BlockDataConversion tests conversion between Block and BlockData
func TestLongestChain_BlockDataConversion(t *testing.T) {
	bc := blockchain.NewBlockchain()
	tx := blockchain.NewTransaction([]byte("test_tx"))
	block := bc.AddBlock([]*blockchain.Transaction{tx})

	require.NotNil(t, block)

	// Convert to BlockData
	bd := convertBlockToBlockData(block)
	require.NotNil(t, bd)
	require.Equal(t, block.Index, bd.Index)
	require.Equal(t, block.Timestamp, bd.Timestamp)
	require.Equal(t, block.Hash, bd.Hash)
	require.Equal(t, len(block.Transactions), len(bd.Transactions))
}

// Helper function to convert block to BlockData
func convertBlockToBlockData(b *blockchain.Block) *types.BlockData {
	if b == nil {
		return nil
	}

	txs := make([]types.BlockTransaction, len(b.Transactions))
	for i, tx := range b.Transactions {
		if tx != nil {
			txs[i] = types.BlockTransaction{
				ID:   tx.ID,
				Data: tx.Data,
			}
		}
	}

	return &types.BlockData{
		Index:        b.Index,
		Timestamp:    b.Timestamp,
		PrevHash:     b.PrevHash,
		Hash:         b.Hash,
		Nonce:        b.Nonce,
		Transactions: txs,
	}
}

// TestLongestChain_StateRebuildAfterReorg tests that state is rebuilt after reorganization
func TestLongestChain_StateRebuildAfterReorg(t *testing.T) {
	// This test verifies that when a chain is reorganized, the state (DNS, NameCoin)
	// should be rebuilt from the new chain
	// Since we can't directly access node internals, we test the blockchain methods

	bc1 := blockchain.NewBlockchain()
	bc2 := blockchain.NewBlockchain()

	// Build chain 1 with transactions
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))})

	// Build chain 2 (shorter)
	bc2.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})

	// Reorganize chain 2 to chain 1
	reorganized := bc2.ReorganizeChain(bc1.GetChainFromGenesis())
	require.True(t, reorganized, "chain should be reorganized")

	// Verify chains match
	require.Equal(t, bc1.Length(), bc2.Length())
	for i := 0; i < bc1.Length(); i++ {
		require.Equal(t, bc1.Blocks[i].Index, bc2.Blocks[i].Index)
	}
}
