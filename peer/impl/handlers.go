package impl

import (
	"time"

	"github.com/rs/xid"
	"golang.org/x/xerrors"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"
)

func (n *node) execRumorsMessage(m types.Message, pkt transport.Packet) error {
	rumorsMsg, ok := m.(*types.RumorsMessage)
	if !ok {
		return xerrors.Errorf("rumors callback: wrong type: %T", m)
	}

	my := n.conf.Socket.GetAddress()
	if my == "" {
		return xerrors.Errorf("rumors callback: empty local address")
	}

	anyExpected := n.processRumors(rumorsMsg, pkt)

	// Always ACK the rumors packet we just processed.
	if err := n.sendAckToSource(pkt); err != nil {
		return err
	}

	// Forward only if we processed at least one expected rumor.
	if !anyExpected {
		return nil
	}
	
	n.forwardRumorsToRandomNeighbor(*rumorsMsg, pkt.Header.Source)
	return nil
}

func (n *node) execStatusMessage(m types.Message, pkt transport.Packet) error {
	// Handle both pointer and value cases defensively
	var sm types.StatusMessage
	switch v := m.(type) {
	case *types.StatusMessage:
		if v == nil {
			return xerrors.Errorf("status callback: nil status")
		}
		sm = *v
	case types.StatusMessage:
		sm = v
	default:
		return xerrors.Errorf("status callback: wrong type: %T", m)
	}

	// DSDV-ish route refresh toward the packet source via the previous hop
	if pkt.Header != nil {
		relay := pkt.Header.RelayedBy
		if relay == "" {
			relay = pkt.Header.Source
		}
		if pkt.Header.Source != "" && relay != "" {
			n.SetRoutingEntry(pkt.Header.Source, relay)
		}
	}

	// Compare views (ours vs remote) and act per spec
	n.processStatusFrom(pkt.Header.Source, sm)
	return nil
}

func (n *node) execAckMessage(m types.Message, pkt transport.Packet) error {
    am, ok := m.(*types.AckMessage)
    if !ok {
        return xerrors.Errorf("ack callback: wrong type: %T", m)
    }

    // DSDV keep-alive
    if pkt.Header != nil {
        relay := pkt.Header.RelayedBy
        if relay == "" {
            relay = pkt.Header.Source
        }
        if pkt.Header.Source != "" && relay != "" {
            n.SetRoutingEntry(pkt.Header.Source, relay)
        }
    }

    // Stop waiter for this PacketID
    if am.AckedPacketID != "" {
        stopAckWait(n, am.AckedPacketID)
    }

    // Re-inject the embedded Status with the REMOTE as Source
    if pkt.Header != nil {
        my := n.conf.Socket.GetAddress()
        statusCopy := am.Status
        if tmsg, err := n.conf.MessageRegistry.MarshalMessage(&statusCopy); err == nil {
            h := transport.Header{
                PacketID:    xid.New().String(),
                Timestamp:   time.Now().UnixNano(),
                Source:      pkt.Header.Source,     // <- remote
                RelayedBy:   pkt.Header.RelayedBy,  // keep it
                Destination: my,
            }
            pp := transport.Packet{Header: &h, Msg: &tmsg}
            _ = n.conf.MessageRegistry.ProcessPacket(pp)
        }
    }

    return nil
}


func (n *node) execEmptyMessage(m types.Message, pkt transport.Packet) error {
	// Nothing special to do beyond keeping routes fresh
	if pkt.Header != nil {
		relay := pkt.Header.RelayedBy
		if relay == "" {
			relay = pkt.Header.Source
		}
		if pkt.Header.Source != "" && relay != "" {
			n.SetRoutingEntry(pkt.Header.Source, relay)
		}
	}
	return nil
}

func (n *node) execPrivateMessage(m types.Message, pkt transport.Packet) error {
	pm, ok := m.(*types.PrivateMessage)
	if !ok {
		return xerrors.Errorf("private callback: wrong type: %T", m)
	}

	my := n.conf.Socket.GetAddress()
	if my == "" {
		return xerrors.Errorf("private callback: empty local address")
	}

	// If I'm a recipient, process the embedded message via the registry
	if pm.Recipients != nil {
		if _, ok := pm.Recipients[my]; ok && pm.Msg != nil {
			newPkt := transport.Packet{
				Header: pkt.Header, // reuse header context
				Msg:    pm.Msg,
			}
			_ = n.conf.MessageRegistry.ProcessPacket(newPkt)
		}
	}
	return nil
}

func (n *node) execChatMessage(m types.Message, pkt transport.Packet) error {
	chat, ok := m.(*types.ChatMessage)
	if !ok {
		return xerrors.Errorf("chat callback: wrong type: %T", m)
	}
	plog.Info().
		Str("from", pkt.Header.Source).
		Str("to", pkt.Header.Destination).
		Str("via", pkt.Header.RelayedBy).
		Msg(chat.Message)
	return nil
}
