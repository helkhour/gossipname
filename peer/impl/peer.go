package impl

import (
	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/peer/impl/dns"
)

// node implements peer.Peer
type node struct {
	peer.Peer
	conf      peer.Configuration
	bc        *blockchain.Blockchain
	dnsState  *dns.DNSState
	dnsServer *dns.DNSServer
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


func (n *node) StartDNS(addr string) {
    // Build DNS state from the blockchain
    state := n.getDNSState()
    if n.dnsServer == nil {
        n.dnsServer = dns.NewDNSServer(state, addr)
    }

    go func() {
        if err := n.dnsServer.Start(); err != nil {
            plog.Warn().Msgf("DNS server error: %v", err)
        }
    }()
}


// Lazily build DNSState from the current chain.
func (n *node) getDNSState() *dns.DNSState {
	if n.dnsState == nil {
		n.dnsState = dns.NewDNSStateFromBlockchain(n.GetBlockchain())
	}
	return n.dnsState
}

// MineBlock appends a block *and* updates the DNS view.
func (n *node) MineBlock(txs []*blockchain.Transaction) *blockchain.Block {
	blk := n.GetBlockchain().AddBlock(txs)
	if n.dnsState != nil {
		n.dnsState.ApplyBlock(blk) // incremental update
	}
	return blk
}
