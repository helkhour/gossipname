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
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"
	"golang.org/x/xerrors"

	"regexp"
)

func (n *node) execRumorsMessage(m types.Message, pkt transport.Packet) error {
	rumorsMsg, ok := m.(*types.RumorsMessage)
	if !ok {
		return xerrors.Errorf("not a rumors message: ")
	}

	my := n.conf.Socket.GetAddress()
	if my == "" {
		return xerrors.Errorf("empty local address in rumors message")
	}

	anyExpected := n.processRumors(rumorsMsg, pkt)

	// we always ACK the rumors packet we just processed.
	if err := n.sendAckToSource(pkt); err != nil {
		return err
	}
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
			return xerrors.Errorf("status message: nil status")
		}
		sm = *v
	case types.StatusMessage:
		sm = v
	default:
		return xerrors.Errorf("status message: wrong type")
	}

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
		return xerrors.Errorf("ack message: wrong type")
	}

	if pkt.Header != nil {
		relay := pkt.Header.RelayedBy
		if relay == "" {
			relay = pkt.Header.Source
		}
		if pkt.Header.Source != "" && relay != "" {
			n.SetRoutingEntry(pkt.Header.Source, relay)
		}
	}

	if am.AckedPacketID != "" {
		stopAckWait(n, am.AckedPacketID)
	}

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
		return xerrors.Errorf("private message: wrong type")
	}

	my := n.conf.Socket.GetAddress()
	if my == "" {
		return xerrors.Errorf("private message: empty local address")
	}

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
	if !ok {
		return xerrors.Errorf("chat message: wrong type")
	}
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
	if !ok {
		return xerrors.Errorf("data-reply: wrong type")
	}

	notifyDataWait(n, drm.RequestID, dataReply{Key: drm.Key, Value: drm.Value})
	return nil
}

// --------------------- Data Request Message ----------------------- //

func (n *node) execDataRequestMessage(m types.Message, pkt transport.Packet) error {
	drq, ok := m.(*types.DataRequestMessage)
	if !ok {
		return xerrors.Errorf("data-req: wrong type")
	}
	if !markDRQIfNew(n, drq.RequestID, drq.Key) {
		return nil
	}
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
	if h == nil {
		return
	}
	relay := h.RelayedBy
	if relay == "" {
		relay = h.Source
	}
	if h.Source != "" && relay != "" {
		n.SetRoutingEntry(h.Source, relay)
	}
}

func sourceFromHeader(h *transport.Header) string {
	if h == nil {
		return ""
	}
	return h.Source
}

func (n *node) persistSearchResults(responses []types.FileInfo, src string) {
	if n.conf.Storage == nil {
		return
	}
	ns := n.conf.Storage.GetNamingStore()

	for _, fi := range responses {
		if ns != nil && fi.Name != "" && fi.Metahash != "" {
			ns.Set(fi.Name, []byte(fi.Metahash))
		}

		if fi.Metahash != "" {
			n.UpdateCatalog(fi.Metahash, src)
		}
		for _, ck := range fi.Chunks {
			if len(ck) > 0 {
				n.UpdateCatalog(string(ck), src)
			}
		}
	}
}

// --------------------- Search Request Message ----------------------- //

func (n *node) execSearchRequestMessage(m types.Message, pkt transport.Packet) error {
	srq, ok := m.(*types.SearchRequestMessage)
	if !ok {
		return xerrors.Errorf("search-req: wrong type")
	}

	if !markSRQIfNew(n, srq.RequestID) {
		return nil
	}

	upstream := ""
	if pkt.Header != nil {
		upstream = pkt.Header.RelayedBy
		if upstream == "" {
			upstream = pkt.Header.Source
		}
		if srq.Origin != "" && upstream != "" {
			n.SetRoutingEntry(srq.Origin, upstream)
		}
	}

	// 1) Local matches (is metafile present locally ? )
	localFiles := n.searchLocalMatches(regexp.MustCompile(srq.Pattern))

	// 2) Reply to srq.Origin
	rep := types.SearchReplyMessage{RequestID: srq.RequestID, Responses: localFiles}
	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&rep)
	if err == nil {
		_ = n.Unicast(srq.Origin, tmsg)
	}

	// 3) Forward with budget-1
	b := int(srq.Budget) - 1
	if b <= 0 {
		return nil
	}
	if b > 0 {
		upstream := ""
		if pkt.Header != nil {
			upstream = pkt.Header.RelayedBy
			if upstream == "" {
				upstream = pkt.Header.Source
			}
		}
		n.forwardSearchRequest(*srq, upstream, b)
	}
	return nil
}

// --------------------- Paxos PREPARE (acceptor, Phase 1) -----------------------

func (n *node) execPaxosPrepareMessage(m types.Message, pkt transport.Packet) error {
	pm, ok := m.(*types.PaxosPrepareMessage)
	if !ok {
		return xerrors.Errorf("paxos-prepare: wrong type")
	}

	// Only process messages for our current TLC/Paxos step.
	if !acceptorStepOK(n, pm.Step) {
		return nil
	}

	// Phase 1 rule: accept only if ID > MaxID; reply PROMISE with any previously accepted value.
	okID, prevID, prevVal := recordPrepare(n, pm.Step, pm.ID)
	if !okID {
		return nil
	}

	// Build the PROMISE
	prom := types.PaxosPromiseMessage{
		Step:          pm.Step,
		ID:            pm.ID,
		AcceptedID:    prevID,
		AcceptedValue: prevVal,
	}

	// Send as a PrivateMessage back to the proposer (pm.Source or packet source)
	dst := pm.Source
	if dst == "" && pkt.Header != nil {
		dst = pkt.Header.Source
	}
	if dst == "" {
		return nil
	}

	inner, err := n.conf.MessageRegistry.MarshalMessage(&prom)
	if err != nil {
		return xerrors.Errorf("paxos-prepare: marshal promise failed: %v", err)
	}
	priv := types.PrivateMessage{
		Recipients: map[string]struct{}{dst: {}},
		Msg:        &inner,
	}
	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&priv)
	if err != nil {
		return xerrors.Errorf("paxos-prepare: marshal private failed: %v", err)
	}
	return n.Broadcast(tmsg)
}

// --------------------- Paxos PROPOSE (acceptor, Phase 2) -----------------------

func (n *node) execPaxosProposeMessage(m types.Message, pkt transport.Packet) error {
	pp, ok := m.(*types.PaxosProposeMessage)
	if !ok {
		return xerrors.Errorf("paxos-propose: wrong type")
	}

	// Only process current step.
	if !acceptorStepOK(n, pp.Step) {
		return nil
	}

	// Phase 2 rule: accept iff ID == MaxID (our acceptor's ceiling).
	if !recordPropose(n, pp.Step, pp.ID, pp.Value) {
		return nil
	}

	// On acceptance we broadcast an ACCEPT rumor.
	acc := types.PaxosAcceptMessage{
		Step:  pp.Step,
		ID:    pp.ID,
		Value: pp.Value,
	}
	return broadcastRumor(n, &acc)
}

// --------------------- Paxos PROMISE (proposer-side collection) ----------------
//
// NOTE: In this design, Tag() does not actively collect/promote with promises;
// we retry by timer. We still accept PROMISEs (private) and simply ignore them.
// If later you want to adopt the highest accepted value across promises, add
// fields to consensusState and record them here.
func (n *node) execPaxosPromiseMessage(m types.Message, pkt transport.Packet) error {
	_, ok := m.(*types.PaxosPromiseMessage)
	if !ok {
		return xerrors.Errorf("paxos-promise: wrong type")
	}
	// No-op for now (proposer retry logic happens in Tag()).
	return nil
}

// --------------------- Paxos ACCEPT (proposer-side quorum detect) --------------

func (n *node) execPaxosAcceptMessage(m types.Message, pkt transport.Packet) error {
	am, ok := m.(*types.PaxosAcceptMessage)
	if !ok {
		return xerrors.Errorf("paxos-accept: wrong type")
	}

	// Count ACCEPTs for (step, id) and trigger TLC once threshold is reached.
	cs := getConsensusState(n)

	cs.mu.Lock()
	step := uint64(am.Step)
	if step != cs.currStep {
		cs.mu.Unlock()
		return nil
	}
	if _, ok := cs.acceptCnt[step]; !ok {
		cs.acceptCnt[step] = make(map[uint64]int)
	}
	if _, ok := cs.acceptVal[step]; !ok {
		cs.acceptVal[step] = make(map[uint64]types.PaxosValue)
	}

	idu := uint64(am.ID)
	cs.acceptCnt[step][idu]++
	cs.acceptVal[step][idu] = am.Value
	cnt := cs.acceptCnt[step][idu]
	cs.mu.Unlock()

	if cnt >= computeQuorum(n) {
		// We observed consensus for this instance locally — build/persist block,
		// broadcast TLC (once), and try to advance the clock.
		onConsensusForStep(n, step, idu, am.Value)
	}
	return nil
}

// --------------------- TLC MESSAGE (advance clock + catch-up) ------------------

func (n *node) execTLCMessage(m types.Message, pkt transport.Packet) error {
	tm, ok := m.(*types.TLCMessage)
	if !ok {
		return xerrors.Errorf("tlc: wrong type")
	}

	// Record sender to deduplicate per step
	sender := ""
	if pkt.Header != nil {
		sender = pkt.Header.Source
		if sender == "" {
			sender = pkt.Header.RelayedBy
		}
	}
	if sender == "" {
		// Fallback synthetic key; not ideal, but ensures counting works.
		sender = "_unknown"
	}

	// Buffer TLC and attempt to advance (persist, write name, broadcast-if-needed, step++)
	storeTLCMessage(n, tm.Step, sender, *tm)
	tryAdvanceClock(n)
	return nil
}
