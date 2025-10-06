package impl

import (
	"golang.org/x/xerrors"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"
	"time"
)

func (n *node) Unicast(dest string, msg transport.Message) error {
        if dest == "" {
                return xerrors.Errorf("unicast: empty destination")
        }
        if n.conf.Socket == nil {
                return xerrors.Errorf("unicast: nil socket")
        }

        // Always using the currently bound address
        my := n.conf.Socket.GetAddress()
        if my == "" {
                return xerrors.Errorf("unicast: empty local address")
        }

        next := nextHopFor(n, dest)
        if next == "" {
                return xerrors.Errorf("unicast: no route to destination %q", dest)
        }

        hdr := transport.NewHeader(
                my,   // Source (bound listener address)
                my,   // RelayedBy (first hop: sender is me)
                dest, // Destination
        )
        pkt := transport.Packet{
                Header: &hdr,
                Msg:    &msg,
        }

        if err := n.conf.Socket.Send(next, pkt, sendTimeout); err != nil {
                return xerrors.Errorf("unicast: send via %q failed: %v", next, err)
        }
        return nil
}

func (n *node) Broadcast(msg transport.Message) error {
	if n.conf.Socket == nil {
		return xerrors.Errorf("broadcast: nil socket")
	}
	if n.conf.MessageRegistry == nil {
		return xerrors.Errorf("broadcast: nil message registry")
	}

	my := n.conf.Socket.GetAddress()
	if my == "" {
		return xerrors.Errorf("broadcast: empty local address")
	}

	// neighbors = routing entries where origin == relay and not self
	rs := getRouteState(n)
	rs.mu.RLock()
	var neighbors []string
	for origin, relay := range rs.rt {
		if origin == relay && origin != my {
			neighbors = append(neighbors, origin)
		}
	}
	rs.mu.RUnlock()

	// Create rumor with next sequence number and record "sent" in status
	seq := nextSequence(n)
	updateStatus(n, my, seq)
	
	putRumor(n, my, seq, &msg)
	rumor := types.Rumor{
		Origin:   my,
		Sequence: seq,
		Msg:      &msg,
	}
	rumorsMsg := types.RumorsMessage{Rumors: []types.Rumor{rumor}}

	// Start ack/retry manager; it will perform the FIRST send itself.
	if len(neighbors) > 0 {
		go n.manageRumorAckAndRetries(rumorsMsg, "") // "" means: pick any neighbor as first
	}

	// Process embedded message locally
	header := transport.NewHeader(my, my, my)
	localPkt := transport.Packet{Header: &header, Msg: &msg}
	if err := n.conf.MessageRegistry.ProcessPacket(localPkt); err != nil {
		return xerrors.Errorf("broadcast: local processing failed: %v", err)
	}

	return nil
}



func (n *node) manageRumorAckAndRetries(rm types.RumorsMessage, firstDest string) {
	my := n.conf.Socket.GetAddress()
	if my == "" {
		return
	}

	timeout := n.conf.AckTimeout
	if timeout < 0 {
		timeout = 0
	}

	prev := firstDest
	for {
		// choose destination for this attempt
		if prev == "" {
			prev = n.randomNeighborExcept("")
			if prev == "" {
				return
			}
		}

		acked := n.sendRumorAndWaitAckOnce(my, rm, prev, timeout)
		if acked {
			return
		}
		// timed out: pick a different neighbor and retry
		prev = n.randomNeighborExcept(prev)
		if prev == "" {
			return
		}
	}
}

func (n *node) sendRumorAndWaitAckOnce(
    my string, rm types.RumorsMessage, dst string, timeout time.Duration,
) bool {

	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&rm)
	if err != nil {
		plog.Warn().Msgf("ackmgr: marshal rumor failed: %v", err)
		return false
	}
	hdr := transport.NewHeader(my, my, dst)
	pkt := transport.Packet{Header: &hdr, Msg: &tmsg}

	aw := registerAckWait(n, pkt.Header.PacketID)
	_ = n.conf.Socket.Send(dst, pkt, sendTimeout)

	if timeout == 0 {
		// gosimple: use direct receive, no single-case select
		<-aw.stop
		return true
	}

	select {
	case <-aw.stop:
		return true
	case <-time.After(timeout):
		stopAckWait(n, pkt.Header.PacketID)
		return false
	}
}
