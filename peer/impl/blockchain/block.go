package blockchain
package blockchain

import "time"

// Transaction represents a simple transaction in the blockchain.
type Transaction struct {
	ID   []byte // hash of the transaction contents
	Data []byte // payload data (will be specialized later)
}

// Block represents a block in the blockchain.
type Block struct {
	Index        int            // height in the chain (0 for genesis)
	Timestamp    int64          // Unix timestamp when the block was created
	PrevHash     []byte         // hash of the previous block
	Hash         []byte         // hash of this block (header)
	Nonce        uint64         // proof-of-work nonce
	Transactions []*Transaction // transactions included in the block
}

// Blockchain holds a simple in-memory chain of blocks.
type Blockchain struct {
	Blocks []*Block // ordered list of blocks
}

// NewTransaction creates a new Transaction with the given data.
func NewTransaction(data []byte) *Transaction {
	return &Transaction{Data: data}
}

// NewBlock creates a new Block with provided index, previous hash, and transactions.
// Proof-of-work and hashing will be implemented later.
func NewBlock(index int, prevHash []byte, txs []*Transaction) *Block {
	return &Block{
		Index:        index,
		Timestamp:    time.Now().Unix(),
		PrevHash:     prevHash,
		Transactions: txs,
	}
}

// NewBlockchain creates an empty blockchain without a genesis block.
func NewBlockchain() *Blockchain {
	return &Blockchain{}
}
