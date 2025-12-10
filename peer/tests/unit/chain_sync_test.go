package unit

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/types"
)

// TestChainSync_MessageTypes tests ChainRequestMsg and ChainResponseMsg
func TestChainSync_MessageTypes(t *testing.T) {
	// Test ChainRequestMsg
	reqMsg := &types.ChainRequestMsg{RequestID: "test-123"}
	require.NotNil(t, reqMsg)

	empty := reqMsg.NewEmpty()
	require.NotNil(t, empty)
	_, ok := empty.(*types.ChainRequestMsg)
	require.True(t, ok, "NewEmpty should return *ChainRequestMsg")

	require.Equal(t, "chainrequestmsg", reqMsg.Name())
	str := reqMsg.String()
	require.Contains(t, str, "chainrequestmsg")
	require.Contains(t, str, "test-123")

	// Test ChainResponseMsg
	respMsg := &types.ChainResponseMsg{
		RequestID: "test-123",
		Blocks:    []types.BlockData{},
	}
	require.NotNil(t, respMsg)

	empty = respMsg.NewEmpty()
	require.NotNil(t, empty)
	_, ok = empty.(*types.ChainResponseMsg)
	require.True(t, ok, "NewEmpty should return *ChainResponseMsg")

	require.Equal(t, "chainresponsemsg", respMsg.Name())
	str = respMsg.String()
	require.Contains(t, str, "chainresponsemsg")
	require.Contains(t, str, "test-123")
}

// TestChainSync_BlockDataConversion tests converting blockchain to BlockData array
func TestChainSync_BlockDataConversion(t *testing.T) {
	bc := blockchain.NewBlockchain()
	
	// Add some blocks
	bc.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})
	bc.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))})
	bc.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx3"))})

	require.Equal(t, 4, bc.Length()) // genesis + 3 blocks

	// Convert chain to BlockData array
	blocks := bc.GetChainFromGenesis()
	require.Equal(t, 4, len(blocks))

	// Convert each block to BlockData
	blockDataArray := make([]types.BlockData, len(blocks))
	for i, b := range blocks {
		bd := convertBlockToBlockData(b)
		require.NotNil(t, bd)
		blockDataArray[i] = *bd
	}

	// Verify conversion
	require.Equal(t, len(blocks), len(blockDataArray))
	for i, bd := range blockDataArray {
		require.Equal(t, blocks[i].Index, bd.Index)
		require.Equal(t, blocks[i].Hash, bd.Hash)
		require.Equal(t, len(blocks[i].Transactions), len(bd.Transactions))
	}
}

// TestChainSync_ChainResponseValidation tests that invalid chains are rejected
func TestChainSync_ChainResponseValidation(t *testing.T) {
	bc1 := blockchain.NewBlockchain()
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})

	// Create invalid chain (broken linkage)
	invalidChain := []*blockchain.Block{
		bc1.Blocks[0], // genesis
		bc1.Blocks[1], // first block
		&blockchain.Block{
			Index:        2,
			Timestamp:    123456,
			PrevHash:     []byte("wrong_hash"), // Wrong prev hash
			Hash:         []byte{0, 0, 1, 2, 3},
			Nonce:        0,
			Transactions: []*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))},
		},
	}

	// Should fail validation
	valid := blockchain.ValidateChain(invalidChain)
	require.False(t, valid, "invalid chain should be rejected")
}

// TestChainSync_LongestChainSelection tests selecting longest chain from multiple responses
func TestChainSync_LongestChainSelection(t *testing.T) {
	// Create two chains of different lengths
	bc1 := blockchain.NewBlockchain()
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))})

	bc2 := blockchain.NewBlockchain()
	bc2.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})
	bc2.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))})
	bc2.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx3"))})
	bc2.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx4"))})

	// bc2 is longer
	require.True(t, bc2.Length() > bc1.Length())

	// Simulate receiving both chains - should select longer one
	// Note: ReorganizeChain requires common ancestor, but each NewBlockchain() creates
	// a different genesis (different timestamp). So we use ReplaceChain which doesn't
	// require common ancestor for initial sync.
	bc := blockchain.NewBlockchain()
	
	// First receive shorter chain (bc1 has 3 blocks: genesis + 2)
	replaced := bc.ReplaceChain(bc1.GetChainFromGenesis())
	require.True(t, replaced, "should replace with bc1")
	require.Equal(t, bc1.Length(), bc.Length(), "chain length should match bc1")

	// Then receive longer chain (bc2 has 5 blocks: genesis + 4) - should replace
	replaced = bc.ReplaceChain(bc2.GetChainFromGenesis())
	require.True(t, replaced, "should replace with longer bc2")
	require.Equal(t, bc2.Length(), bc.Length(), "chain length should match bc2")
}

// TestChainSync_StateRebuildFromChain tests rebuilding state from a received chain
func TestChainSync_StateRebuildFromChain(t *testing.T) {
	bc1 := blockchain.NewBlockchain()
	bc2 := blockchain.NewBlockchain()

	// Build chain 1 with multiple blocks
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))})
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx3"))})

	// Chain 2 starts empty (only genesis)
	require.Equal(t, 1, bc2.Length())

	// Reorganize chain 2 to chain 1
	reorganized := bc2.ReorganizeChain(bc1.GetChainFromGenesis())
	require.True(t, reorganized, "chain should be reorganized")

	// Verify chains match
	require.Equal(t, bc1.Length(), bc2.Length())
	for i := 0; i < bc1.Length(); i++ {
		require.Equal(t, bc1.Blocks[i].Index, bc2.Blocks[i].Index)
		require.Equal(t, bc1.Blocks[i].Hash, bc2.Blocks[i].Hash)
	}
}

// TestChainSync_CommonAncestorFinding tests finding common ancestor between chains
func TestChainSync_CommonAncestorFinding(t *testing.T) {
	// Note: Each NewBlockchain() creates a genesis with different timestamp,
	// so they won't have matching hashes. We need to use the same blockchain
	// and create forks from it.
	bc1 := blockchain.NewBlockchain()
	
	// Add blocks to create a chain
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))})

	// Create a fork by copying the chain up to a point
	// Get chain up to block 1 (genesis + block 1)
	chainUpToBlock1 := bc1.GetChainFromGenesis()[:2] // genesis + block 1
	
	// Create bc2 starting from the same point
	bc2 := &blockchain.Blockchain{
		Blocks: make([]*blockchain.Block, len(chainUpToBlock1)),
	}
	for i, b := range chainUpToBlock1 {
		bc2.Blocks[i] = b
	}
	
	// Add different blocks to create fork
	bc2.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2b"))})
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2a"))})

	// Common ancestor should be at index 1 (before fork)
	commonIdx := bc1.FindCommonAncestor(bc2.GetChainFromGenesis())
	require.Equal(t, 1, commonIdx, "common ancestor should be at index 1 (before fork)")
}

// TestChainSync_EmptyChainResponse tests handling empty chain response
func TestChainSync_EmptyChainResponse(t *testing.T) {
	// Empty chain should be rejected
	valid := blockchain.ValidateChain([]*blockchain.Block{})
	require.False(t, valid, "empty chain should be invalid")
}

// TestChainSync_GenesisOnlyChain tests that genesis-only chain is valid
func TestChainSync_GenesisOnlyChain(t *testing.T) {
	bc := blockchain.NewBlockchain()
	// Only genesis block
	chain := bc.GetChainFromGenesis()
	
	valid := blockchain.ValidateChain(chain)
	require.True(t, valid, "genesis-only chain should be valid")
}

// TestChainSync_ChainReplacement tests replacing chain with longer valid chain
func TestChainSync_ChainReplacement(t *testing.T) {
	bc := blockchain.NewBlockchain()
	bc.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})

	// Create longer chain
	longerChain := blockchain.NewBlockchain()
	longerChain.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})
	longerChain.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))})
	longerChain.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx3"))})

	require.True(t, longerChain.Length() > bc.Length())

	// Replace with longer chain
	replaced := bc.ReplaceChain(longerChain.GetChainFromGenesis())
	require.True(t, replaced, "chain should be replaced")

	require.Equal(t, longerChain.Length(), bc.Length())
}

// TestChainSync_ShorterChainRejected tests that shorter chains are rejected
func TestChainSync_ShorterChainRejected(t *testing.T) {
	bc := blockchain.NewBlockchain()
	bc.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})
	bc.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))})

	// Create shorter chain
	shorterChain := blockchain.NewBlockchain()
	shorterChain.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})

	require.True(t, shorterChain.Length() < bc.Length())

	// Should reject shorter chain
	replaced := bc.ReplaceChain(shorterChain.GetChainFromGenesis())
	require.False(t, replaced, "shorter chain should be rejected")

	// Original chain should be unchanged
	require.Equal(t, 3, bc.Length()) // genesis + 2 blocks
}

// TestChainSync_ConcurrentResponses tests handling multiple chain responses
func TestChainSync_ConcurrentResponses(t *testing.T) {
	// This test simulates receiving multiple chain responses
	// In practice, the handler would select the longest valid chain

	bc1 := blockchain.NewBlockchain()
	bc1.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})

	bc2 := blockchain.NewBlockchain()
	bc2.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})
	bc2.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))})

	bc3 := blockchain.NewBlockchain()
	bc3.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx1"))})
	bc3.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx2"))})
	bc3.AddBlock([]*blockchain.Transaction{blockchain.NewTransaction([]byte("tx3"))})

	// bc3 is longest
	require.True(t, bc3.Length() > bc2.Length())
	require.True(t, bc2.Length() > bc1.Length())

	// Simulate receiving chains in order - should keep longest
	// Use ReplaceChain since different genesis blocks mean no common ancestor
	bc := blockchain.NewBlockchain()
	
	// Receive bc1
	replaced := bc.ReplaceChain(bc1.GetChainFromGenesis())
	require.True(t, replaced)
	require.Equal(t, bc1.Length(), bc.Length())

	// Receive bc2 (longer) - should replace
	replaced = bc.ReplaceChain(bc2.GetChainFromGenesis())
	require.True(t, replaced)
	require.Equal(t, bc2.Length(), bc.Length())

	// Receive bc3 (longest) - should replace
	replaced = bc.ReplaceChain(bc3.GetChainFromGenesis())
	require.True(t, replaced)
	require.Equal(t, bc3.Length(), bc.Length())
}

// TestChainSync_BlockDataRoundTrip tests converting block to BlockData and back
func TestChainSync_BlockDataRoundTrip(t *testing.T) {
	bc := blockchain.NewBlockchain()
	tx := blockchain.NewTransaction([]byte("test_tx"))
	originalBlock := bc.AddBlock([]*blockchain.Transaction{tx})

	// Convert to BlockData
	bd := convertBlockToBlockData(originalBlock)
	require.NotNil(t, bd)

	// Convert back to Block (using helper function)
	convertedBlock := convertBlockDataToBlockHelper(*bd)
	require.NotNil(t, convertedBlock)

	// Verify round trip
	require.Equal(t, originalBlock.Index, convertedBlock.Index)
	require.Equal(t, originalBlock.Timestamp, convertedBlock.Timestamp)
	require.Equal(t, originalBlock.Hash, convertedBlock.Hash)
	require.Equal(t, originalBlock.PrevHash, convertedBlock.PrevHash)
	require.Equal(t, len(originalBlock.Transactions), len(convertedBlock.Transactions))
}

// Helper function to convert BlockData to Block (mirrors handlers.go logic)
func convertBlockDataToBlockHelper(bd types.BlockData) *blockchain.Block {
	txs := make([]*blockchain.Transaction, len(bd.Transactions))
	for i, tx := range bd.Transactions {
		txs[i] = &blockchain.Transaction{
			ID:   tx.ID,
			Data: tx.Data,
		}
	}

	return &blockchain.Block{
		Index:        bd.Index,
		Timestamp:    bd.Timestamp,
		PrevHash:     bd.PrevHash,
		Hash:         bd.Hash,
		Nonce:        bd.Nonce,
		Transactions: txs,
	}
}

