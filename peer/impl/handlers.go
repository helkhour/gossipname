// handlers.go
//
// This file defines the entry points for handling incoming messages of each type
// (Chat, Rumors, Status, Ack, Empty, Private).
// Each handler performs minimal validation and delegates the core protocol logic
// to helper functions in handlers_helper.go or state.go.


package impl

import (
	"time"

	"github.com/rs/xid"
	"golang.org/x/xerrors"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"

	"regexp"
)

func (n *node) execRumorsMessage(m types.Message, pkt transport.Packet) error {
	rumorsMsg, ok := m.(*types.RumorsMessage)
	if !ok { return xerrors.Errorf("not a rumors message: ") }

	my := n.conf.Socket.GetAddress()
	if my == "" { return xerrors.Errorf("empty local address in rumors message") }

	anyExpected := n.processRumors(rumorsMsg, pkt)

	// we always ACK the rumors packet we just processed.
	if err := n.sendAckToSource(pkt); err != nil { return err }
	if !anyExpected { return nil }

	n.forwardRumorsToRandomNeighbor(*rumorsMsg, pkt.Header.Source)
	return nil
}

func (n *node) execStatusMessage(m types.Message, pkt transport.Packet) error {
	// Handle both pointer and value cases defensively
	var sm types.StatusMessage
	
	switch v := m.(type) {
	case *types.StatusMessage:
		if v == nil { return xerrors.Errorf("status message: nil status") }
		sm = *v
	case types.StatusMessage:
		sm = v
	default:
		return xerrors.Errorf("status message: wrong type")
	}

	if pkt.Header != nil {
		relay := pkt.Header.RelayedBy
		if relay == "" { relay = pkt.Header.Source }
		if pkt.Header.Source != "" && relay != "" { n.SetRoutingEntry(pkt.Header.Source, relay) }
	}

	// Compare views (ours vs remote) and act per spec
	n.processStatusFrom(pkt.Header.Source, sm)
	return nil
}

func (n *node) execAckMessage(m types.Message, pkt transport.Packet) error {
    am, ok := m.(*types.AckMessage)
    if !ok { return xerrors.Errorf("ack message: wrong type") }

    if pkt.Header != nil {
        relay := pkt.Header.RelayedBy
        if relay == "" { relay = pkt.Header.Source }
        if pkt.Header.Source != "" && relay != "" { n.SetRoutingEntry(pkt.Header.Source, relay) }
    }

    if am.AckedPacketID != "" { stopAckWait(n, am.AckedPacketID)}

    if pkt.Header != nil {
        my := n.conf.Socket.GetAddress()
        statusCopy := am.Status
        if tmsg, err := n.conf.MessageRegistry.MarshalMessage(&statusCopy); err == nil {
            h := transport.Header{
                PacketID:    xid.New().String(),
                Timestamp:   time.Now().UnixNano(),
                Source:      pkt.Header.Source,     
                RelayedBy:   pkt.Header.RelayedBy,  
                Destination: my,
            }
            pp := transport.Packet{Header: &h, Msg: &tmsg}
            _ = n.conf.MessageRegistry.ProcessPacket(pp)
        }
    }

    return nil
}


func (n *node) execEmptyMessage(m types.Message, pkt transport.Packet) error {
	if pkt.Header != nil {
		relay := pkt.Header.RelayedBy
		if relay == "" { relay = pkt.Header.Source }
		if pkt.Header.Source != "" && relay != "" { n.SetRoutingEntry(pkt.Header.Source, relay) }
	}
	return nil
}

func (n *node) execPrivateMessage(m types.Message, pkt transport.Packet) error {
	pm, ok := m.(*types.PrivateMessage)
	if !ok {return xerrors.Errorf("private message: wrong type")}

	my := n.conf.Socket.GetAddress()
	if my == "" { return xerrors.Errorf("private message: empty local address") }

	// If I'm a recipient, process the embedded message via the registry
	if pm.Recipients != nil {
		if _, ok := pm.Recipients[my]; ok && pm.Msg != nil {
			newPkt := transport.Packet{Header: pkt.Header, Msg: pm.Msg}
			_ = n.conf.MessageRegistry.ProcessPacket(newPkt)
		}
	}
	return nil
}

func (n *node) execChatMessage(m types.Message, pkt transport.Packet) error {
	chat, ok := m.(*types.ChatMessage)
	if !ok {return xerrors.Errorf("chat message: wrong type")}
	plog.Info().
		Str("from", pkt.Header.Source).
		Str("to", pkt.Header.Destination).
		Str("via", pkt.Header.RelayedBy).
		Msg(chat.Message)
	return nil
}


// ---------------------  Data Reply Message ----------------------- //

func (n *node) execDataReplyMessage(m types.Message, pkt transport.Packet) error {
	drm, ok := m.(*types.DataReplyMessage)
	if !ok { return xerrors.Errorf("data-reply: wrong type") }


	notifyDataWait(n, drm.RequestID, dataReply{Key: drm.Key, Value: drm.Value})
	return nil
}


// --------------------- Data Request Message ----------------------- //

func (n *node) execDataRequestMessage(m types.Message, pkt transport.Packet) error {
	drq, ok := m.(*types.DataRequestMessage)
	if !ok {
		return xerrors.Errorf("data-req: wrong type")
	}
   if !markDRQIfNew(n, drq.RequestID, drq.Key) { return nil }
	var val []byte
	if n.conf.Storage != nil {
		if blob := n.conf.Storage.GetDataBlobStore(); blob != nil {
			val = blob.Get(drq.Key) // nil if missing
		}
	}

	reply := types.DataReplyMessage{
		RequestID: drq.RequestID,
		Key:       drq.Key,
		Value:     val, 
	}
	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&reply)
	if err != nil {
		return xerrors.Errorf("data-req: marshal reply failed: %v", err)
	}

	dst := ""
	if pkt.Header != nil {
		dst = pkt.Header.Source
	}
	if dst == "" {
		return xerrors.Errorf("data-req: empty source")
	}
	if err := n.Unicast(dst, tmsg); err != nil {
		return xerrors.Errorf("data-req: send reply failed: %v", err)
	}
	return nil
}


// --------------------- Search Reply Message ----------------------- //

func (n *node) execSearchReplyMessage(m types.Message, pkt transport.Packet) error {
	sr, ok := m.(*types.SearchReplyMessage)
	if !ok {
		return xerrors.Errorf("search-reply: wrong type")
	}

	// 1) Update routing from header 
	n.updateRoutingFromHeader(pkt.Header)

	// 2) Determine source; if unknown, just notify waiter and return
	src := sourceFromHeader(pkt.Header)
	if src == "" {
		notifySearchWait(n, sr.RequestID, searchReply{Responses: sr.Responses})
		return nil
	}

	// 3) Persist naming + catalog info
	n.persistSearchResults(sr.Responses, src)

	// 4) Notify waiter with the responses
	notifySearchWait(n, sr.RequestID, searchReply{Responses: sr.Responses})
	return nil
}

// --- helpers ---

func (n *node) updateRoutingFromHeader(h *transport.Header) {
	if h == nil { return }
	relay := h.RelayedBy
	if relay == "" { relay = h.Source }
	if h.Source != "" && relay != "" {
		n.SetRoutingEntry(h.Source, relay)
	}
}

func sourceFromHeader(h *transport.Header) string {
	if h == nil { return "" }
	return h.Source
}

func (n *node) persistSearchResults(responses []types.FileInfo, src string) {
	if n.conf.Storage == nil { return }
	ns := n.conf.Storage.GetNamingStore()

	for _, fi := range responses {
		if ns != nil && fi.Name != "" && fi.Metahash != "" {
			ns.Set(fi.Name, []byte(fi.Metahash))
		}

		if fi.Metahash != "" { n.UpdateCatalog(fi.Metahash, src) }
		for _, ck := range fi.Chunks {
			if len(ck) > 0 { n.UpdateCatalog(string(ck), src) }
		}
	}
}

// --------------------- Search Request Message ----------------------- //

func (n *node) execSearchRequestMessage(m types.Message, pkt transport.Packet) error {
    srq, ok := m.(*types.SearchRequestMessage)
    if !ok { return xerrors.Errorf("search-req: wrong type") }

    if !markSRQIfNew(n, srq.RequestID) {return nil }

    upstream := ""
    if pkt.Header != nil {
        upstream = pkt.Header.RelayedBy
        if upstream == "" { upstream = pkt.Header.Source }
        if srq.Origin != "" && upstream != "" {
            n.SetRoutingEntry(srq.Origin, upstream)
        }
    }

    // 1) Local matches (is metafile present locally ? )
    localFiles := n.searchLocalMatches(regexp.MustCompile(srq.Pattern))
 
    // 2) Reply to srq.Origin 
    rep := types.SearchReplyMessage{RequestID: srq.RequestID, Responses: localFiles}
    tmsg, err := n.conf.MessageRegistry.MarshalMessage(&rep)
    if err == nil { _ = n.Unicast(srq.Origin, tmsg) }

    // 3) Forward with budget-1
    b := int(srq.Budget) - 1
    if b <= 0 { return nil }
    if b > 0 {
       upstream := ""
       if pkt.Header != nil {
           upstream = pkt.Header.RelayedBy
           if upstream == "" { upstream = pkt.Header.Source }
       }
       n.forwardSearchRequest(*srq, upstream, b)
    }
    return nil
}