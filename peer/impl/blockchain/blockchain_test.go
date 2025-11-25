package blockchain

import (
	"bytes"
	"testing"
	"time"
)

// NewGenesisBlock creates and mines the genesis block for the blockchain.
func TestNewBlockchainHasGenesis(t *testing.T) {
	bc := NewBlockchain()

	if bc == nil {
		t.Fatalf("expected blockchain to be initialized")
		return
	}

	if len(bc.Blocks) != 1 {
		t.Fatalf("expected blockchain to have genesis block, got %d blocks", len(bc.Blocks))
	}

	genesis := bc.Blocks[0]

	if genesis.Index != 0 {
		t.Fatalf("expected genesis index 0, got %d", genesis.Index)
	}

	if len(genesis.Hash) == 0 {
		t.Fatalf("expected genesis block to have a hash")
	}

	if genesis.Timestamp > time.Now().Unix() {
		t.Fatalf("expected genesis timestamp to be set to current time or earlier")
	}
}

func TestAddBlockIncrementsIndexAndLinksPrevHash(t *testing.T) {
	// Adding a block should link to the previous hash and bump the index.
	bc := NewBlockchain()

	tx := NewTransaction([]byte("test"))
	start := time.Now().Unix()

	b := bc.AddBlock([]*Transaction{tx})

	if len(bc.Blocks) != 2 {
		t.Fatalf("expected blockchain length 2, got %d", len(bc.Blocks))
	}

	if b.Index != 1 {
		t.Fatalf("expected new block index 1, got %d", b.Index)
	}

	if !bytes.Equal(b.PrevHash, bc.Blocks[0].Hash) {
		t.Fatalf("expected new block PrevHash to link to genesis hash")
	}

	if len(b.Hash) == 0 {
		t.Fatalf("expected new block to have a hash")
	}

	if b.Timestamp < start {
		t.Fatalf("expected new block timestamp to be at or after start time")
	}
}

func TestLastBlock(t *testing.T) {
	// LastBlock should return the most recently appended block.
	bc := NewBlockchain()

	genesis := bc.LastBlock()
	if genesis != bc.Blocks[0] {
		t.Fatalf("expected LastBlock to return genesis block")
	}

	tx := NewTransaction([]byte("next"))
	last := bc.AddBlock([]*Transaction{tx})

	if bc.LastBlock() != last {
		t.Fatalf("expected LastBlock to return most recent block")
	}
}
