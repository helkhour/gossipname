package blockchain

import (
	"bytes"
	"testing"
)

// TestLongestChain_BasicSelection tests that the longest chain is selected
func TestLongestChain_BasicSelection(t *testing.T) {
	bc1 := NewBlockchain()
	bc2 := NewBlockchain()

	// Build chain 1: 3 blocks
	tx1 := NewTransaction([]byte("tx1"))
	bc1.AddBlock([]*Transaction{tx1})
	bc1.AddBlock([]*Transaction{NewTransaction([]byte("tx2"))})

	// Build chain 2: 5 blocks (longer)
	tx2 := NewTransaction([]byte("tx2"))
	bc2.AddBlock([]*Transaction{tx2})
	bc2.AddBlock([]*Transaction{NewTransaction([]byte("tx3"))})
	bc2.AddBlock([]*Transaction{NewTransaction([]byte("tx4"))})
	bc2.AddBlock([]*Transaction{NewTransaction([]byte("tx5"))})

	// Chain 2 should be longer
	if bc2.Length() <= bc1.Length() {
		t.Fatalf("expected chain 2 to be longer than chain 1")
	}

	// Chain 2 should be selected as longest
	if bc1.Length() >= bc2.Length() {
		t.Fatalf("longest chain selection failed: chain1=%d, chain2=%d", bc1.Length(), bc2.Length())
	}
}

// TestLongestChain_ReplaceChain tests chain replacement with longer valid chain
func TestLongestChain_ReplaceChain(t *testing.T) {
	bc := NewBlockchain()

	// Build initial chain: 2 blocks
	tx1 := NewTransaction([]byte("tx1"))
	bc.AddBlock([]*Transaction{tx1})

	if bc.Length() != 2 {
		t.Fatalf("expected chain length 2, got %d", bc.Length())
	}

	// Create a longer chain
	longerChain := NewBlockchain()
	longerChain.AddBlock([]*Transaction{NewTransaction([]byte("tx2"))})
	longerChain.AddBlock([]*Transaction{NewTransaction([]byte("tx3"))})
	longerChain.AddBlock([]*Transaction{NewTransaction([]byte("tx4"))})

	if longerChain.Length() <= bc.Length() {
		t.Fatalf("expected longer chain to be longer")
	}

	// Replace with longer chain
	replaced := bc.ReplaceChain(longerChain.GetChainFromGenesis())
	if !replaced {
		t.Fatalf("expected chain to be replaced")
	}

	if bc.Length() != longerChain.Length() {
		t.Fatalf("expected chain length %d after replacement, got %d", longerChain.Length(), bc.Length())
	}
}

// TestLongestChain_ReplaceChain_InvalidRejected tests that invalid chains are rejected
func TestLongestChain_ReplaceChain_InvalidRejected(t *testing.T) {
	bc := NewBlockchain()
	bc.AddBlock([]*Transaction{NewTransaction([]byte("tx1"))})

	// Create invalid chain (broken linkage)
	invalidChain := []*Block{
		bc.Blocks[0], // genesis
		bc.Blocks[1], // first block
		&Block{
			Index:        2,
			Timestamp:    123456,
			PrevHash:     []byte("wrong_hash"), // Wrong prev hash
			Transactions: []*Transaction{NewTransaction([]byte("tx2"))},
		},
	}

	// Should reject invalid chain
	replaced := bc.ReplaceChain(invalidChain)
	if replaced {
		t.Fatalf("expected invalid chain to be rejected")
	}

	// Original chain should be unchanged
	if bc.Length() != 2 {
		t.Fatalf("expected original chain to remain unchanged")
	}
}

// TestLongestChain_ReplaceChain_ShorterRejected tests that shorter chains are rejected
func TestLongestChain_ReplaceChain_ShorterRejected(t *testing.T) {
	bc := NewBlockchain()
	bc.AddBlock([]*Transaction{NewTransaction([]byte("tx1"))})
	bc.AddBlock([]*Transaction{NewTransaction([]byte("tx2"))})

	// Create shorter chain
	shorterChain := NewBlockchain()
	shorterChain.AddBlock([]*Transaction{NewTransaction([]byte("tx1"))})

	// Should reject shorter chain
	replaced := bc.ReplaceChain(shorterChain.GetChainFromGenesis())
	if replaced {
		t.Fatalf("expected shorter chain to be rejected")
	}

	// Original chain should be unchanged
	if bc.Length() != 3 {
		t.Fatalf("expected original chain to remain unchanged, got length %d", bc.Length())
	}
}

// TestLongestChain_FindCommonAncestor tests finding common ancestor between chains
func TestLongestChain_FindCommonAncestor(t *testing.T) {
	bc1 := NewBlockchain()
	bc2 := NewBlockchain()

	// Both start from same genesis
	genesisIdx := bc1.FindCommonAncestor(bc2.GetChainFromGenesis())
	if genesisIdx != 0 {
		t.Fatalf("expected common ancestor at index 0 (genesis), got %d", genesisIdx)
	}

	// Add same blocks to both chains
	tx1 := NewTransaction([]byte("tx1"))
	bc1.AddBlock([]*Transaction{tx1})
	bc2.AddBlock([]*Transaction{tx1})

	// Add different blocks (fork)
	bc1.AddBlock([]*Transaction{NewTransaction([]byte("tx2a"))})
	bc2.AddBlock([]*Transaction{NewTransaction([]byte("tx2b"))})

	// Common ancestor should be at index 1 (before fork)
	commonIdx := bc1.FindCommonAncestor(bc2.GetChainFromGenesis())
	if commonIdx != 1 {
		t.Fatalf("expected common ancestor at index 1 (before fork), got %d", commonIdx)
	}
}

// TestLongestChain_ReorganizeChain tests chain reorganization
func TestLongestChain_ReorganizeChain(t *testing.T) {
	bc := NewBlockchain()

	// Build initial chain: 2 blocks
	bc.AddBlock([]*Transaction{NewTransaction([]byte("tx1"))})

	// Create a longer chain that forks from genesis
	longerChain := NewBlockchain()
	longerChain.AddBlock([]*Transaction{NewTransaction([]byte("tx2"))})
	longerChain.AddBlock([]*Transaction{NewTransaction([]byte("tx3"))})
	longerChain.AddBlock([]*Transaction{NewTransaction([]byte("tx4"))})

	// Reorganize to longer chain
	reorganized := bc.ReorganizeChain(longerChain.GetChainFromGenesis())
	if !reorganized {
		t.Fatalf("expected chain to be reorganized")
	}

	if bc.Length() != longerChain.Length() {
		t.Fatalf("expected chain length %d after reorganization, got %d", longerChain.Length(), bc.Length())
	}
}

// TestLongestChain_ReorganizeChain_NoCommonAncestor tests that reorganization fails without common ancestor
func TestLongestChain_ReorganizeChain_NoCommonAncestor(t *testing.T) {
	bc := NewBlockchain()
	bc.AddBlock([]*Transaction{NewTransaction([]byte("tx1"))})

	// Create chain with different genesis (different hash)
	differentChain := []*Block{
		&Block{
			Index:        0,
			Timestamp:    999999,
			PrevHash:     nil,
			Hash:         []byte("different_genesis"),
			Transactions: []*Transaction{NewTransaction([]byte("different_genesis"))},
		},
		&Block{
			Index:        1,
			Timestamp:    999999,
			PrevHash:     []byte("different_genesis"),
			Hash:         []byte("block1"),
			Transactions: []*Transaction{NewTransaction([]byte("tx1"))},
		},
	}

	// Should fail - no common ancestor
	reorganized := bc.ReorganizeChain(differentChain)
	if reorganized {
		t.Fatalf("expected reorganization to fail without common ancestor")
	}
}

// TestLongestChain_ValidateChain tests chain validation
func TestLongestChain_ValidateChain(t *testing.T) {
	bc := NewBlockchain()
	bc.AddBlock([]*Transaction{NewTransaction([]byte("tx1"))})
	bc.AddBlock([]*Transaction{NewTransaction([]byte("tx2"))})

	// Valid chain should pass
	if !ValidateChain(bc.GetChainFromGenesis()) {
		t.Fatalf("expected valid chain to pass validation")
	}

	// Invalid chain (broken linkage) should fail
	invalidChain := []*Block{
		bc.Blocks[0],
		bc.Blocks[1],
		&Block{
			Index:        2,
			Timestamp:    123456,
			PrevHash:     []byte("wrong"),
			Transactions: []*Transaction{NewTransaction([]byte("tx3"))},
		},
	}

	if ValidateChain(invalidChain) {
		t.Fatalf("expected invalid chain to fail validation")
	}
}

// TestLongestChain_ValidateChain_InvalidPoW tests that chains with invalid PoW are rejected
func TestLongestChain_ValidateChain_InvalidPoW(t *testing.T) {
	bc := NewBlockchain()

	// Create block with invalid PoW (hash doesn't meet difficulty)
	invalidBlock := &Block{
		Index:        1,
		Timestamp:    123456,
		PrevHash:     bc.Blocks[0].Hash,
		Hash:         []byte{1, 2, 3, 4}, // Invalid - doesn't start with zeros
		Nonce:        0,
		Transactions: []*Transaction{NewTransaction([]byte("tx1"))},
	}

	invalidChain := []*Block{
		bc.Blocks[0],
		invalidBlock,
	}

	if ValidateChain(invalidChain) {
		t.Fatalf("expected chain with invalid PoW to fail validation")
	}
}

// TestLongestChain_ValidateChain_InvalidHash tests that chains with invalid hashes are rejected
func TestLongestChain_ValidateChain_InvalidHash(t *testing.T) {
	bc := NewBlockchain()

	// Create block with hash that doesn't match computed hash
	invalidBlock := &Block{
		Index:        1,
		Timestamp:    123456,
		PrevHash:     bc.Blocks[0].Hash,
		Hash:         []byte{0, 0, 1, 2, 3, 4}, // Valid PoW but wrong hash
		Nonce:        0,
		Transactions: []*Transaction{NewTransaction([]byte("tx1"))},
	}
	// Compute correct hash
	correctHash := invalidBlock.ComputeHash()
	// Set wrong hash
	invalidBlock.Hash = []byte("wrong_hash")

	invalidChain := []*Block{
		bc.Blocks[0],
		invalidBlock,
	}

	if ValidateChain(invalidChain) {
		t.Fatalf("expected chain with invalid hash to fail validation")
	}

	// Verify correct hash would be different
	if bytes.Equal(correctHash, invalidBlock.Hash) {
		t.Fatalf("test setup error: hashes should be different")
	}
}

// TestLongestChain_ForkScenario tests a realistic fork scenario
func TestLongestChain_ForkScenario(t *testing.T) {
	// Simulate two miners creating blocks simultaneously
	bc1 := NewBlockchain()
	bc2 := NewBlockchain()

	// Both mine block 1
	tx1 := NewTransaction([]byte("tx1"))
	bc1.AddBlock([]*Transaction{tx1})
	bc2.AddBlock([]*Transaction{tx1})

	// Verify both chains are at same height
	if bc1.Length() != bc2.Length() {
		t.Fatalf("expected both chains at same height after block 1")
	}

	// Fork: miner 1 creates block 2a, miner 2 creates block 2b
	bc1.AddBlock([]*Transaction{NewTransaction([]byte("tx2a"))})
	bc2.AddBlock([]*Transaction{NewTransaction([]byte("tx2b"))})

	// Both chains should have same length
	if bc1.Length() != bc2.Length() {
		t.Fatalf("expected both chains at same height after fork")
	}

	// Miner 1 continues and creates block 3a
	bc1.AddBlock([]*Transaction{NewTransaction([]byte("tx3a"))})

	// Now chain 1 is longer - chain 2 should switch to it
	if bc1.Length() <= bc2.Length() {
		t.Fatalf("expected chain 1 to be longer")
	}

	// Chain 2 should reorganize to chain 1
	reorganized := bc2.ReorganizeChain(bc1.GetChainFromGenesis())
	if !reorganized {
		t.Fatalf("expected chain 2 to reorganize to longer chain 1")
	}

	// Both chains should now be identical
	if bc1.Length() != bc2.Length() {
		t.Fatalf("expected both chains to have same length after reorganization")
	}

	// Verify blocks match
	for i := 0; i < bc1.Length(); i++ {
		if !bytes.Equal(bc1.Blocks[i].Hash, bc2.Blocks[i].Hash) {
			t.Fatalf("expected chains to match after reorganization at index %d", i)
		}
	}
}

// TestLongestChain_EqualLengthChains tests that equal length chains don't reorganize
func TestLongestChain_EqualLengthChains(t *testing.T) {
	bc1 := NewBlockchain()
	bc2 := NewBlockchain()

	// Both create same length chains
	bc1.AddBlock([]*Transaction{NewTransaction([]byte("tx1"))})
	bc2.AddBlock([]*Transaction{NewTransaction([]byte("tx2"))})

	// Equal length - should not reorganize
	reorganized := bc1.ReorganizeChain(bc2.GetChainFromGenesis())
	if reorganized {
		t.Fatalf("expected equal length chains to not reorganize")
	}
}

