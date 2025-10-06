package impl

import (
	"time"
	"go.dedis.ch/cs438/types"
	"go.dedis.ch/cs438/transport"
)

// Periodically send a StatusMessage to a random neighbor
func (n *node) antiEntropyLoop(stop <-chan struct{}, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()

	for {
		select {
		case <-stop:
			return
		case <-t.C:
			dst := n.randomNeighborExcept("") // any neighbor
			if dst == "" {
				continue
			}
			n.sendStatusTo(dst, n.buildStatusSnapshot())
		}
	}
}

// Send a single heartbeat rumor immediately (EmptyMessage)
func (n *node) sendHeartbeatOnce() {
	my := n.conf.Socket.GetAddress()
	if my == "" {
		return
	}
	// build EmptyMessage -> transport.Message
	empty := types.EmptyMessage{}
	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&empty)
	if err != nil {
		plog.Warn().Msgf("heartbeat marshal failed: %v", err)
		return
	}
	// Reuse Broadcast to send as rumor and process locally
	_ = n.Broadcast(tmsg)
}

// Periodically send heartbeat rumors
func (n *node) heartbeatLoop(stop <-chan struct{}, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()

	for {
		select {
		case <-stop:
			return
		case <-t.C:
			my := n.conf.Socket.GetAddress()
			if my == "" {
				continue
			}
			empty := types.EmptyMessage{}
			tmsg, err := n.conf.MessageRegistry.MarshalMessage(&empty)
			if err != nil {
				plog.Warn().Msgf("heartbeat marshal failed: %v", err)
				continue
			}
			_ = n.Broadcast(tmsg)
		}
	}
}


func (n *node) buildStatusSnapshot() types.StatusMessage {
	// getStatus already returns a copy; it includes our own sent count
	return getStatus(n)
}

func (n *node) sendStatusTo(dest string, status types.StatusMessage) {
	if dest == "" {
		return
	}
	my := n.conf.Socket.GetAddress()
	if my == "" {
		return
	}

	// Marshal and send directly (no routing per spec)
	msg, err := n.conf.MessageRegistry.MarshalMessage(&status)
	if err != nil {
		plog.Warn().Msgf("sendStatusTo: marshal failed: %v", err)
		return
	}
	hdr := transport.NewHeader(my, my, dest)
	pkt := transport.Packet{Header: &hdr, Msg: &msg}
	_ = n.conf.Socket.Send(dest, pkt, sendTimeout)
}