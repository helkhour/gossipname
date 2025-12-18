package blockchain

import (
	"bytes"
	"crypto/sha256"
	"time"
)

// HardcodedGenesisBlock returns the same genesis block for all peers.
// This ensures all peers start with the same blockchain foundation.
// Timestamp: 1700000000 (Nov 14, 2023 - fixed date)
// This matches how Bitcoin/Ethereum use a hardcoded genesis block.
func HardcodedGenesisBlock() *Block {
	// Create the genesis transaction with fixed data
	genesisData := []byte("genesis")
	genesisHash := sha256.Sum256(genesisData)
	
	tx := &Transaction{
		ID:   genesisHash[:],
		Data: genesisData,
	}

	// Create the genesis block with fixed values
	block := &Block{
		Index:        0,
		Timestamp:    1700000000, // Fixed timestamp
		PrevHash:     nil,
		Difficulty:   defaultDifficulty,
		Transactions: []*Transaction{tx},
		Nonce:        0, // Will be set after mining
	}

	// Pre-mine the block once to get the correct nonce and hash
	// In production, this would be hardcoded, but for flexibility we mine it once
	block.Mine()

	return block
}

// NewGenesisBlock creates and returns the hardcoded genesis block.
// All peers will have the same genesis block with the same hash.
func NewGenesisBlock() *Block {
	return HardcodedGenesisBlock()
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
		Difficulty:   defaultDifficulty,
		Transactions: txs,
	}

	block.Mine()
	bc.Blocks = append(bc.Blocks, block)

	return block
}

// AddBlockWithMiner mines and appends a new block with a specified miner address.
// Uses default difficulty (2) unless the block has a custom difficulty set.
func (bc *Blockchain) AddBlockWithMiner(txs []*Transaction, miner string) *Block {
	last := bc.LastBlock()

	block := &Block{
		Index:        last.Index + 1,
		Timestamp:    time.Now().Unix(),
		PrevHash:     last.Hash,
		Miner:        miner,
		Difficulty:   defaultDifficulty, // Set default difficulty
		Transactions: txs,
	}

	block.Mine()
	bc.Blocks = append(bc.Blocks, block)

	return block
}

// AddBlockWithMinerAndDifficulty mines and appends a new block with specified miner and difficulty.
func (bc *Blockchain) AddBlockWithMinerAndDifficulty(txs []*Transaction, miner string, difficulty int) *Block {
	last := bc.LastBlock()

	block := &Block{
		Index:        last.Index + 1,
		Timestamp:    time.Now().Unix(),
		PrevHash:     last.Hash,
		Miner:        miner,
		Difficulty:   difficulty, // Use custom difficulty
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

		// Use the block's difficulty for validation
		difficulty := curr.Difficulty
		if difficulty <= 0 {
			difficulty = defaultDifficulty
		}
		if !isValidHash(curr.Hash, difficulty) {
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
