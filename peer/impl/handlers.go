// handlers.go
//
// This file defines the entry points for handling incoming messages of each type
// (Chat, Rumors, Status, Ack, Empty, Private).
// Each handler performs minimal validation and delegates the core protocol logic
// to helper functions in handlers_helper.go or state.go.

// AI-assited for HW3 debugging and commenting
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

	// will delete for HW3, re-run tests.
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

	// Only process    current step -> check if current step field matches logical clock
	if uint64(pm.Step) != uint64(getCurrentStep(n)) {
		return nil
	}

	// Phase 1 rule: ignore if not message id >= maxID (re-promise on ==), raise ceiling only on >
	okID, prevID, prevVal := recordPrepare(n, pm.ID)
	if !okID {
		return nil
	}

	// Reply PROMISE back to the proposer
	dst := pm.Source
	if dst == "" && pkt.Header != nil {
		dst = pkt.Header.Source
	}

	prom := types.PaxosPromiseMessage{
		Step:          pm.Step,
		ID:            pm.ID,
		AcceptedID:    prevID,
		AcceptedValue: prevVal,
	}
	return sendPrivate(n, dst, &prom)
}

// --------------------- Paxos PROPOSE (acceptor, Phase 2) -----------------------

func (n *node) execPaxosProposeMessage(m types.Message, _ transport.Packet) error {
	pp, ok := m.(*types.PaxosProposeMessage)
	if !ok {
		return xerrors.Errorf("paxos-propose: wrong type")
	}

	// Accept iff id == maxID for the current step
	if !recordPropose(n, pp.ID, pp.Value) {
		return nil
	}

	// Broadcast ACCEPT **directly** (outer message name = "paxosaccept")
	acc := types.PaxosAcceptMessage{Step: pp.Step, ID: pp.ID, Value: pp.Value}
	if err := broadcastRumor(n, &acc); err != nil {
		return err
	}
	return nil
}

// --------------------- Paxos PROMISE (proposer-side; optional) ------------------

func (n *node) execPaxosPromiseMessage(m types.Message, pkt transport.Packet) error {
	pm, ok := m.(*types.PaxosPromiseMessage)
	if !ok {
		return xerrors.Errorf("paxos-promise: wrong type")
	}

	from := ""
	if pkt.Header != nil {
		from = pkt.Header.Source
		if from == "" {
			from = pkt.Header.RelayedBy
		}
	}

	shouldProp, val := recordPromiseAndCheck(n, pm.Step, pm.ID, from, pm.AcceptedID, pm.AcceptedValue)
	if !shouldProp {
		return nil
	}

	prop := types.PaxosProposeMessage{Step: pm.Step, ID: pm.ID, Value: val}
	return broadcastRumor(n, &prop)
}

// --------------------- Paxos ACCEPT (proposer quorum detect) --------------------

func (n *node) execPaxosAcceptMessage(m types.Message, _ transport.Packet) error {
	am, ok := m.(*types.PaxosAcceptMessage)
	if !ok {
		return xerrors.Errorf("paxos-accept: wrong type")
	}

	cs := getConsensusState(n)
	cs.mu.Lock()
	// Ignore past/future instances
	if uint64(am.Step) != cs.currStep {
		cs.mu.Unlock()
		return nil
	}
	// Count accepts for (step,id)
	if _, ok := cs.acceptCnt[cs.currStep]; !ok {
		cs.acceptCnt[cs.currStep] = make(map[uint64]int)
	}
	if _, ok := cs.acceptVal[cs.currStep]; !ok {
		cs.acceptVal[cs.currStep] = make(map[uint64]types.PaxosValue)
	}
	idu := uint64(am.ID)
	cs.acceptCnt[cs.currStep][idu]++
	cs.acceptVal[cs.currStep][idu] = am.Value
	cnt := cs.acceptCnt[cs.currStep][idu]
	cs.mu.Unlock()

	if cnt >= computeQuorum(n) {
		onConsensusForStep(n, uint64(am.Step), am.Value)
	}
	return nil
}

// --------------------- TLC (finalize & catch-up) --------------------------------

func (n *node) execTLCMessage(m types.Message, pkt transport.Packet) error {
	tm, ok := m.(*types.TLCMessage)
	if !ok {
		return xerrors.Errorf("tlc: wrong type")
	}

	threshold := computeQuorum(n)
	// Count TLC messages for this step
	ts := getTLCState(n)
	from := ""
	if pkt.Header != nil {
		from = pkt.Header.Source
		if from == "" {
			from = pkt.Header.RelayedBy
		}
	}
	step := uint64(tm.Step)
	ts.mu.Lock()
	if step < ts.step {
		ts.mu.Unlock()
		return nil
	}
	if ts.seen[step] == nil {
		ts.seen[step] = make(map[string]struct{})
	}
	prevCnt := ts.count[step]
	if _, seen := ts.seen[step][from]; !seen {
		ts.seen[step][from] = struct{}{}
		ts.count[step]++
	}
	ts.last[step] = *tm // keep a representative TLC to extract the block
	ready := step == ts.step && prevCnt < threshold && ts.count[step] >= threshold
	ts.mu.Unlock()

	if ready {
		// we try to finalize the step (persist block, update naming store, (re)broadcast TLC if needed, advance)
		tryAdvanceClock(n)
	}
	return nil
}

// --------------------- Tx msg --------------------------------

func (n *node) execTxMsg(m types.Message, pkt transport.Packet) error {
	txMsg, ok := m.(*types.TxMsg)
	if !ok {
		return xerrors.Errorf("txmsg: wrong type")
	}

	// Basic format check; if invalid, just drop it.
	if err := txMsg.Tx.ValidateFormatTx(); err != nil {
		plog.Warn().Err(err).Msg("dropping malformed tx")
		return nil
	}

	// Enqueue for mining into a future block.
	addPendingTx(n, &txMsg.Tx)
	return nil
}
