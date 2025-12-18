// handlers.go
//
// This file defines the entry points for handling incoming messages of each type
// (Chat, Rumors, Status, Ack, Empty, Private).
// Each handler performs minimal validation and delegates the core protocol logic
// to helper functions in handlers_helper.go or state.go.

// AI-assited for HW3 debugging and commenting
package impl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rs/xid"
	"go.dedis.ch/cs438/peer/impl/blockchain"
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
	plog.Info().Msgf("%s: forwarding msg", n.conf.Socket.GetAddress())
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
	err := n.ApplyTx(&txMsg.Tx)

	if err != nil {
		plog.Err(err)
		return xerrors.Errorf("Error processing tx: %w", err)
	}

	return nil
}

// --------------------- Block msg --------------------------------

func (n *node) execBlockMsg(m types.Message, pkt transport.Packet) error {
	blockMsg, ok := m.(*types.BlockMsg)
	if !ok {
		return xerrors.Errorf("blockmsg: wrong type")
	}

	// Convert BlockData to blockchain.Block
	newBlock := convertBlockDataToBlock(blockMsg.Block)
	if newBlock == nil {
		plog.Warn().Msg("dropping invalid block: conversion failed")
		return nil
	}

	// Log block reception
	myAddr := ""
	if n.conf.Socket != nil {
		myAddr = n.conf.Socket.GetAddress()
	}
	myHeight := n.GetBlockchain().Length() - 1
	plog.Debug().
		Str("from", pkt.Header.Source).
		Str("to", myAddr).
		Int("received_height", newBlock.Index).
		Str("miner", newBlock.Miner).
		Str("hash", fmt.Sprintf("%x", newBlock.Hash[:8])).
		Int("my_height", myHeight).
		Msg("📨 received block message")

	// Validate the block
	if !validateBlock(newBlock) {
		plog.Warn().
			Int("height", newBlock.Index).
			Msg("dropping invalid block: validation failed")
		return nil
	}

	// Try to add the block to our chain or reorganize if needed
	reorganized, action := n.handleIncomingBlock(newBlock)
	if reorganized {
		plog.Info().
			Int("height", newBlock.Index).
			Msg("chain reorganized to longer chain")
	}

	// If we need to request the chain, do it now
	if action == "request_chain" {
		// Request chain from the peer who sent this block
		n.requestChainFromPeer(pkt.Header.Source)
	}

	return nil
}

// convertBlockDataToBlock converts types.BlockData to blockchain.Block
func convertBlockDataToBlock(bd types.BlockData) *blockchain.Block {
	txs := make([]*blockchain.Transaction, len(bd.Transactions))
	for i, tx := range bd.Transactions {
		txs[i] = &blockchain.Transaction{
			ID:   tx.ID,
			Data: tx.Data,
		}
	}

	return &blockchain.Block{
		Index:        bd.Index,
		Timestamp:    bd.Timestamp,
		PrevHash:     bd.PrevHash,
		Hash:         bd.Hash,
		Nonce:        bd.Nonce,
		Miner:        bd.Miner,
		Transactions: txs,
	}
}

// validateBlock validates a single block (hash, PoW, structure)
func validateBlock(b *blockchain.Block) bool {
	if b == nil {
		return false
	}

	// Verify hash matches computed hash
	computed := b.ComputeHash()
	if !bytes.Equal(computed, b.Hash) {
		return false
	}

	// Verify proof-of-work (imported from blockchain package)
	// We need to check if hash has required leading zeros
	if len(b.Hash) < 2 {
		return false
	}
	for i := 0; i < 2; i++ {
		if b.Hash[i] != 0 {
			return false
		}
	}

	return true
}

// handleIncomingBlock processes an incoming block and handles chain reorganization if needed.
// Returns true if chain was reorganized, false otherwise.
func (n *node) handleIncomingBlock(newBlock *blockchain.Block) (bool, string) {
	bc := n.GetBlockchain()
	lastBlock := bc.LastBlock()

	myAddr := ""
	if n.conf.Socket != nil {
		myAddr = n.conf.Socket.GetAddress()
	}

	// Case 1: Block extends our current chain
	if lastBlock != nil && bytes.Equal(newBlock.PrevHash, lastBlock.Hash) {
		if newBlock.Index == lastBlock.Index+1 {
			// Valid next block - add it
			plog.Debug().
				Str("peer", myAddr).
				Int("new_height", newBlock.Index).
				Str("miner", newBlock.Miner).
				Msg("✅ accepted block - extends current chain")

			bc.Blocks = append(bc.Blocks, newBlock)
			// Update DNS state
			if n.dnsState != nil {
				n.dnsState.ApplyBlock(newBlock)
			}
			// Update NameCoin state
			txs := extractTransactionsFromBlock(newBlock)
			applyBlockToNameCoinState(n, uint64(newBlock.Index), txs)

			// Award miner reward and charge fees for incoming blocks
			tokenState := getTokenState(n)
			if tokenState != nil && newBlock.Miner != "" {
				tokenState.ApplyBlockReward(newBlock.Miner)
			}
			// Note: Fees were already charged by the miner who created the block
			// We don't re-charge them here

			return false, ""
		}
	}

	// Case 2: Block is from a different chain or orphaned
	// If the block's index is higher than ours, we received a block from a longer chain
	// Request the full chain from the sender

	// Check if this block can be added to any point in our chain
	if lastBlock != nil && newBlock.Index > lastBlock.Index {
		// Check if we can find the parent in our chain
		parentFound := false
		for i := len(bc.Blocks) - 1; i >= 0; i-- {
			if bytes.Equal(newBlock.PrevHash, bc.Blocks[i].Hash) {
				parentFound = true
				break
			}
		}

		if !parentFound {
			// We're missing intermediate blocks - request the full chain
			plog.Info().
				Str("peer", myAddr).
				Int("my_height", lastBlock.Index).
				Int("received_height", newBlock.Index).
				Str("miner", newBlock.Miner).
				Msg("⚠️ BLOCK GAP DETECTED - requesting full chain from sender")

			// Return sender address so we can request chain
			return false, "request_chain"
		}
	} else if lastBlock != nil && newBlock.Index <= lastBlock.Index {
		plog.Debug().
			Str("peer", myAddr).
			Int("my_height", lastBlock.Index).
			Int("received_height", newBlock.Index).
			Msg("❌ BLOCK REJECTED - old block (already have this height or newer)")
	} else {
		plog.Warn().
			Str("peer", myAddr).
			Int("received_height", newBlock.Index).
			Msg("❌ BLOCK REJECTED - unknown reason")
	}

	return false, ""
}

// extractTransactionsFromBlock extracts types.Transaction from a blockchain.Block
func extractTransactionsFromBlock(b *blockchain.Block) []*types.Transaction {
	if b == nil {
		return nil
	}

	var txs []*types.Transaction
	for _, btx := range b.Transactions {
		if btx == nil || len(btx.Data) == 0 {
			continue
		}

		var tx types.Transaction
		if err := json.Unmarshal(btx.Data, &tx); err == nil {
			txs = append(txs, &tx)
		}
	}

	return txs
}

// --------------------- Chain Request/Response msg --------------------------------

// requestChainFromPeer sends a chain request to a specific peer
func (n *node) requestChainFromPeer(peerAddr string) {
	if peerAddr == "" {
		return
	}

	// Get our current blockchain length
	bc := n.GetBlockchain()
	if bc == nil {
		return
	}

	// Create request
	reqID := fmt.Sprintf("chain-req-%d-%s", time.Now().UnixNano(), peerAddr)
	request := &types.ChainRequestMsg{RequestID: reqID}

	msg, err := n.conf.MessageRegistry.MarshalMessage(request)
	if err != nil {
		plog.Warn().Err(err).Msg("failed to marshal chain request")
		return
	}

	// Register the pending request
	cs := getChainSyncState(n)
	cs.mu.Lock()
	doneCh := make(chan struct{})
	cs.pendingRequests[reqID] = &chainSyncRequest{
		originalLength: bc.Length(),
		done:           doneCh,
	}
	cs.mu.Unlock()

	// Send request
	err = n.Unicast(peerAddr, msg)
	if err != nil {
		plog.Warn().Err(err).Str("peer", peerAddr).Msg("failed to send chain request")
		// Clean up pending request
		cs.mu.Lock()
		delete(cs.pendingRequests, reqID)
		cs.mu.Unlock()
		return
	}

	plog.Info().
		Str("peer", peerAddr).
		Str("reqID", reqID).
		Msg("📡 sent chain request to peer")

	// Wait for response in background (with timeout)
	go func() {
		select {
		case <-doneCh:
			plog.Debug().Str("peer", peerAddr).Msg("✅ chain sync completed")
		case <-time.After(30 * time.Second):
			plog.Warn().Str("peer", peerAddr).Msg("⏱️ chain request timeout")
			cs.mu.Lock()
			delete(cs.pendingRequests, reqID)
			cs.mu.Unlock()
		}
	}()
}

func (n *node) execChainRequestMsg(m types.Message, pkt transport.Packet) error {
	reqMsg, ok := m.(*types.ChainRequestMsg)
	if !ok {
		return xerrors.Errorf("chainrequestmsg: wrong type")
	}

	// Get our blockchain
	bc := n.GetBlockchain()
	if bc == nil {
		return xerrors.Errorf("blockchain is nil")
	}

	// Convert our blockchain to BlockData array
	blocks := make([]types.BlockData, len(bc.Blocks))
	for i, b := range bc.Blocks {
		bd := convertBlockToBlockData(b)
		if bd != nil {
			blocks[i] = *bd
		}
	}

	// Send response back to requester
	from := ""
	if pkt.Header != nil {
		from = pkt.Header.Source
		if from == "" {
			from = pkt.Header.RelayedBy
		}
	}

	if from == "" {
		return nil // Can't respond without source
	}

	response := &types.ChainResponseMsg{
		RequestID: reqMsg.RequestID,
		Blocks:    blocks,
	}

	msg, err := n.conf.MessageRegistry.MarshalMessage(response)
	if err != nil {
		plog.Warn().Err(err).Msg("failed to marshal chain response")
		return nil
	}

	err = n.Unicast(from, msg)
	if err != nil {
		plog.Warn().Err(err).Msg("failed to send chain response")
	}

	return nil
}

func (n *node) execChainResponseMsg(m types.Message, pkt transport.Packet) error {
	respMsg, ok := m.(*types.ChainResponseMsg)
	if !ok {
		return xerrors.Errorf("chainresponsemsg: wrong type")
	}

	myAddr := ""
	if n.conf.Socket != nil {
		myAddr = n.conf.Socket.GetAddress()
	}

	// Check if we're still waiting for this response
	cs := getChainSyncState(n)
	cs.mu.Lock()
	waiting, ok := cs.pendingRequests[respMsg.RequestID]
	if !ok {
		cs.mu.Unlock()
		plog.Debug().
			Str("peer", myAddr).
			Str("reqID", respMsg.RequestID).
			Msg("received chain response but not waiting for it")
		return nil // Not waiting for this response
	}
	delete(cs.pendingRequests, respMsg.RequestID)
	cs.mu.Unlock()

	plog.Info().
		Str("peer", myAddr).
		Int("chain_length", len(respMsg.Blocks)).
		Str("from", pkt.Header.Source).
		Msg("📨 received chain response")

	// Convert BlockData array to blockchain.Block array
	blocks := make([]*blockchain.Block, len(respMsg.Blocks))
	for i, bd := range respMsg.Blocks {
		blocks[i] = convertBlockDataToBlock(bd)
		if blocks[i] == nil {
			plog.Warn().
				Str("peer", myAddr).
				Msgf("failed to convert block %d in chain response", i)
			return nil
		}
	}

	// Validate the received chain
	if !blockchain.ValidateChain(blocks) {
		plog.Warn().
			Str("peer", myAddr).
			Msg("received invalid chain in chain response")
		return nil
	}

	// Check if this chain is longer than what we have
	bc := n.GetBlockchain()
	myLength := bc.Length()

	plog.Debug().
		Str("peer", myAddr).
		Int("my_length", myLength).
		Int("received_length", len(blocks)).
		Msg("comparing chain lengths")

	if len(blocks) > myLength {
		// Reorganize to the longer chain
		reorganized := bc.ReorganizeChain(blocks)
		if reorganized {
			plog.Info().
				Str("peer", myAddr).
				Int("old_length", waiting.originalLength).
				Int("new_length", len(blocks)).
				Msg("✅ chain synchronized: reorganized to longer chain")

			// Rebuild all state from the new chain
			n.rebuildStateFromBlockchain(bc)
		} else {
			plog.Warn().
				Str("peer", myAddr).
				Msg("⚠️ chain reorganization failed")
		}
	} else if len(blocks) == myLength {
		// Same length - verify it matches (could be different chain)
		plog.Debug().
			Str("peer", myAddr).
			Msg("received chain of same length - keeping current")
	} else {
		plog.Debug().
			Str("peer", myAddr).
			Msg("received shorter chain - ignoring")
	}

	// Notify waiting goroutine
	close(waiting.done)

	return nil
}
