package impl

import (
	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/peer/impl/blockchain"
)

// node implements peer.Peer
type node struct {
	peer.Peer
	conf peer.Configuration
	bc   *blockchain.Blockchain
}

// NewPeer creates a new peer.
func NewPeer(conf peer.Configuration) peer.Peer {
	return &node{
		conf: conf,
	}
}

// GetBlockchain exposes the local blockchain instance.
func (n *node) GetBlockchain() *blockchain.Blockchain {
	if n.bc == nil {
		n.bc = blockchain.NewBlockchain()
	}

	return n.bc
}

// MineBlock appends a mined block with the provided transactions.
func (n *node) MineBlock(txs []*blockchain.Transaction) *blockchain.Block {
	return n.GetBlockchain().AddBlock(txs)
}
