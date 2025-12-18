package blockchain

import "testing"

func TestMineSetsValidHash(t *testing.T) {
	// Mining should produce a hash that meets the leading-zero difficulty target.
	tx := NewTransaction([]byte("tx-data"))

	block := &Block{
		Index:        1,
		Timestamp:    1700000000,
		PrevHash:     []byte("prev"),
		Difficulty:   2, // Set difficulty
		Transactions: []*Transaction{tx},
	}

	block.Mine()

	if len(block.Hash) == 0 {
		t.Fatalf("expected mined block to have a hash")
	}

	if !isValidHash(block.Hash, block.Difficulty) {
		t.Fatalf("expected mined hash to satisfy difficulty %d, got %x", block.Difficulty, block.Hash)
	}
}

func TestMineChangesNonce(t *testing.T) {
	// Mining should advance the nonce from its initial value.
	tx := NewTransaction([]byte("another"))

	block := &Block{
		Index:        2,
		Timestamp:    1700001234,
		PrevHash:     []byte("prev-hash"),
		Nonce:        0,
		Difficulty:   2, // Set difficulty
		Transactions: []*Transaction{tx},
	}

	block.Mine()

	if block.Nonce == 0 {
		t.Fatalf("expected nonce to change after mining")
	}
}
