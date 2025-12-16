package blockchain

import (
	"bytes"
	"time"
)

// NewGenesisBlock creates and mines the genesis block for the blockchain.
func NewGenesisBlock() *Block {
	tx := NewTransaction([]byte("genesis"))

	block := &Block{
		Index:        0,
		Timestamp:    time.Now().Unix(),
		PrevHash:     nil,
		Transactions: []*Transaction{tx},
	}

	block.Mine()

	return block
}

// NewBlockchain initializes a blockchain with a mined genesis block.
func NewBlockchain() *Blockchain {
	genesis := NewGenesisBlock()

	return &Blockchain{Blocks: []*Block{genesis}}
}

// LastBlock returns the most recent block or nil if the chain is empty.
func (bc *Blockchain) LastBlock() *Block {
	if len(bc.Blocks) == 0 {
		return nil
	}

	return bc.Blocks[len(bc.Blocks)-1]
}

// AddBlock mines and appends a new block containing the provided transactions.
func (bc *Blockchain) AddBlock(txs []*Transaction) *Block {
	last := bc.LastBlock()

	block := &Block{
		Index:        last.Index + 1,
		Timestamp:    time.Now().Unix(),
		PrevHash:     last.Hash,
		Transactions: txs,
	}

	block.Mine()
	bc.Blocks = append(bc.Blocks, block)

	return block
}

// AddBlockWithMiner mines and appends a new block with a specified miner address.
func (bc *Blockchain) AddBlockWithMiner(txs []*Transaction, miner string) *Block {
	last := bc.LastBlock()

	block := &Block{
		Index:        last.Index + 1,
		Timestamp:    time.Now().Unix(),
		PrevHash:     last.Hash,
		Miner:        miner,
		Transactions: txs,
	}

	block.Mine()
	bc.Blocks = append(bc.Blocks, block)

	return block
}

// Length returns the number of blocks in the chain (including genesis).
func (bc *Blockchain) Length() int {
	return len(bc.Blocks)
}

// GetChainFromGenesis returns a copy of all blocks from genesis to tip.
func (bc *Blockchain) GetChainFromGenesis() []*Block {
	chain := make([]*Block, len(bc.Blocks))
	for i, b := range bc.Blocks {
		chain[i] = b
	}
	return chain
}

// FindCommonAncestor finds the common ancestor block between this chain and another chain.
// Returns the index in this chain where the common ancestor is, or -1 if not found.
func (bc *Blockchain) FindCommonAncestor(other []*Block) int {
	if len(other) == 0 {
		return -1
	}

	// Build a map of block hashes from the other chain for quick lookup
	otherHashes := make(map[string]int)
	for i, b := range other {
		if b != nil && len(b.Hash) > 0 {
			hashStr := string(b.Hash)
			otherHashes[hashStr] = i
		}
	}

	// Find the highest common block by traversing backwards
	for i := len(bc.Blocks) - 1; i >= 0; i-- {
		if bc.Blocks[i] != nil && len(bc.Blocks[i].Hash) > 0 {
			hashStr := string(bc.Blocks[i].Hash)
			if _, exists := otherHashes[hashStr]; exists {
				return i
			}
		}
	}

	return -1
}

// ValidateChain validates a chain of blocks (can be a subset or different chain).
func ValidateChain(blocks []*Block) bool {
	if len(blocks) == 0 {
		return false
	}

	// Check genesis block
	if blocks[0].Index != 0 || blocks[0].PrevHash != nil {
		return false
	}

	// Validate each block links correctly
	for i := 1; i < len(blocks); i++ {
		prev := blocks[i-1]
		curr := blocks[i]

		if curr.Index != prev.Index+1 {
			return false
		}

		if !bytes.Equal(curr.PrevHash, prev.Hash) {
			return false
		}

		// Verify hash and PoW
		computed := curr.ComputeHash()
		if !bytes.Equal(computed, curr.Hash) {
			return false
		}

		if !isValidHash(curr.Hash) {
			return false
		}
	}

	return true
}

// ReplaceChain replaces the current chain with a new one if it's longer and valid.
// Returns true if the chain was replaced, false otherwise.
func (bc *Blockchain) ReplaceChain(newChain []*Block) bool {
	if len(newChain) == 0 {
		return false
	}

	// Validate the new chain
	if !ValidateChain(newChain) {
		return false
	}

	// Check if new chain is longer
	if len(newChain) <= len(bc.Blocks) {
		return false
	}

	// Replace the chain
	bc.Blocks = make([]*Block, len(newChain))
	for i, b := range newChain {
		bc.Blocks[i] = b
	}

	return true
}

// ReorganizeChain handles chain reorganization when a longer valid chain is found.
// It finds the common ancestor, validates the new chain segment, and replaces if valid.
// Returns true if reorganization occurred, false otherwise.
func (bc *Blockchain) ReorganizeChain(newChain []*Block) bool {
	if len(newChain) == 0 {
		return false
	}

	// Validate the entire new chain
	if !ValidateChain(newChain) {
		return false
	}

	// Check if new chain is longer
	if len(newChain) <= len(bc.Blocks) {
		return false
	}

	// Find common ancestor
	commonIdx := bc.FindCommonAncestor(newChain)
	if commonIdx == -1 {
		// No common ancestor - can't reorganize (shouldn't happen with same genesis)
		return false
	}

	// Verify the new chain segment from common ancestor is valid
	// The new chain should have the same blocks up to common ancestor
	for i := 0; i <= commonIdx && i < len(bc.Blocks) && i < len(newChain); i++ {
		if !bytes.Equal(bc.Blocks[i].Hash, newChain[i].Hash) {
			// Chains diverge before claimed common ancestor
			return false
		}
	}

	// Replace the chain (new chain is longer and valid)
	bc.Blocks = make([]*Block, len(newChain))
	for i, b := range newChain {
		bc.Blocks[i] = b
	}

	return true
}

// BlockToBlockData converts a blockchain.Block to types.BlockData for sharing.
func BlockToBlockData(b *Block) interface{} {
	if b == nil {
		return nil
	}

	// Import types here to avoid circular dependency
	type BlockTransaction struct {
		ID   []byte
		Data []byte
	}

	type BlockData struct {
		Index        int
		Timestamp    int64
		PrevHash     []byte
		Hash         []byte
		Nonce        uint64
		Transactions []BlockTransaction
	}

	txs := make([]BlockTransaction, len(b.Transactions))
	for i, tx := range b.Transactions {
		if tx != nil {
			txs[i] = BlockTransaction{
				ID:   tx.ID,
				Data: tx.Data,
			}
		}
	}

	return BlockData{
		Index:        b.Index,
		Timestamp:    b.Timestamp,
		PrevHash:     b.PrevHash,
		Hash:         b.Hash,
		Nonce:        b.Nonce,
		Transactions: txs,
	}
}

// BlockDataToBlock converts types.BlockData to blockchain.Block.
func BlockDataToBlock(bd interface{}) *Block {
	// Use type assertion - the caller should ensure correct type
	type BlockTransaction struct {
		ID   []byte
		Data []byte
	}

	type BlockData struct {
		Index        int
		Timestamp    int64
		PrevHash     []byte
		Hash         []byte
		Nonce        uint64
		Miner        string
		Transactions []BlockTransaction
	}

	bdTyped, ok := bd.(BlockData)
	if !ok {
		// Try with pointer
		if bdPtr, ok := bd.(*BlockData); ok {
			bdTyped = *bdPtr
		} else {
			return nil
		}
	}

	txs := make([]*Transaction, len(bdTyped.Transactions))
	for i, tx := range bdTyped.Transactions {
		txs[i] = &Transaction{
			ID:   tx.ID,
			Data: tx.Data,
		}
	}

	return &Block{
		Index:        bdTyped.Index,
		Timestamp:    bdTyped.Timestamp,
		PrevHash:     bdTyped.PrevHash,
		Hash:         bdTyped.Hash,
		Nonce:        bdTyped.Nonce,
		Miner:        bdTyped.Miner,
		Transactions: txs,
	}
}
