package impl

import "go.dedis.ch/cs438/peer"

// node implements peer.Peer
type node struct {
	peer.Peer
	conf peer.Configuration
}

// NewPeer creates a new peer (signature/location must stay).
func NewPeer(conf peer.Configuration) peer.Peer {
	return &node{conf: conf}
}
