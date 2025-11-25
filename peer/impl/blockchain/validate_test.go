package blockchain

import "testing"

func TestIsValidOnFreshChain(t *testing.T) {
	// A freshly built chain should be valid when blocks are mined properly.
	bc := NewBlockchain()

	tx1 := NewTransaction([]byte("one"))
	tx2 := NewTransaction([]byte("two"))
	bc.AddBlock([]*Transaction{tx1})
	bc.AddBlock([]*Transaction{tx2})

	if !bc.IsValid() {
		t.Fatalf("expected blockchain to be valid")
	}
}

func TestIsValidDetectsTamperingData(t *testing.T) {
	// Mutating transaction data should invalidate the chain.
	bc := NewBlockchain()

	tx := NewTransaction([]byte("original"))
	bc.AddBlock([]*Transaction{tx})
	bc.AddBlock([]*Transaction{NewTransaction([]byte("next"))})

	bc.Blocks[1].Transactions[0].Data = []byte("evil")
	bc.Blocks[1].Transactions[0].ID = []byte("evil")

	if bc.IsValid() {
		t.Fatalf("expected blockchain to be invalid after tampering")
	}
}

func TestIsValidDetectsBrokenPrevHash(t *testing.T) {
	// Altering PrevHash linkage should fail validation.
	bc := NewBlockchain()

	bc.AddBlock([]*Transaction{NewTransaction([]byte("alpha"))})
	bc.AddBlock([]*Transaction{NewTransaction([]byte("beta"))})

	bc.Blocks[1].PrevHash = []byte("badhash")

	if bc.IsValid() {
		t.Fatalf("expected blockchain to be invalid due to broken prev hash")
	}
}
