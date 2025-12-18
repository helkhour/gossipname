package blockchain

import (
	"crypto/sha256"
	"encoding/binary"
	"time"
)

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
	Difficulty   int            // number of leading zero bytes required for PoW
	Miner        string         // address of the miner who created this block
	Transactions []*Transaction // transactions included in the block
}

// Blockchain holds a simple in-memory chain of blocks.
type Blockchain struct {
	Blocks []*Block // ordered list of blocks
}

// NewTransaction creates a new Transaction with the given data.
func NewTransaction(data []byte) *Transaction {
	hash := sha256.Sum256(data)

	return &Transaction{
		ID:   hash[:],
		Data: data,
	}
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

// ComputeHash calculates the SHA-256 hash of the block header and transaction IDs.
func (b *Block) ComputeHash() []byte {
	hasher := sha256.New()

	hasher.Write(intToBytes(int64(b.Index)))
	hasher.Write(intToBytes(b.Timestamp))
	hasher.Write(b.PrevHash)

	nonceBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(nonceBytes, b.Nonce)
	hasher.Write(nonceBytes)

	for _, tx := range b.Transactions {
		if tx != nil {
			hasher.Write(tx.ID)
		}
	}

	return hasher.Sum(nil)
}

// intToBytes converts an int64 to an 8-byte big-endian representation.
func intToBytes(n int64) []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, uint64(n))
	return buf
}
