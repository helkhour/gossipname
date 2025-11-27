package blockchain

import (
	"bytes"
	"testing"
)

func TestComputeHashDeterministic(t *testing.T) {
	// ComputeHash should be deterministic for identical block data.
	tx1 := NewTransaction([]byte("alpha"))
	tx2 := NewTransaction([]byte("beta"))

	block := &Block{
		Index:        1,
		Timestamp:    1234567890,
		PrevHash:     []byte("previous"),
		Nonce:        42,
		Transactions: []*Transaction{tx1, tx2},
	}

	hash1 := block.ComputeHash()
	hash2 := block.ComputeHash()

	if !bytes.Equal(hash1, hash2) {
		t.Fatalf("expected hashes to be equal, got %x and %x", hash1, hash2)
	}
}
