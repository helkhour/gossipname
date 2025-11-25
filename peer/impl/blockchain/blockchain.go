package blockchain

import "time"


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

	return &Blockchain{
		Blocks: []*Block{genesis},
	}
}

// LastBlock returns the most recent block or nil if the chain is empty.
func (bc *Blockchain) LastBlock() *Block {
	if len(bc.Blocks) == 0 { return nil }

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
