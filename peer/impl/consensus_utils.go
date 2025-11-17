// consensus_utils.go
//
// Utilities for Paxos/TLC/Blockchain adapted to HW3 tests.

package impl

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"

	"go.dedis.ch/cs438/storage"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"
)

// ------------------------------
// Quorum & step helpers
// ------------------------------

func computeQuorum(n *node) int {
	N := n.conf.TotalPeers
	if N == 0 {
		N = 1
	}
	if n.conf.PaxosThreshold != nil {
		return n.conf.PaxosThreshold(N)
	}
	return int(N/2) + 1
}

func getCurrentStep(n *node) uint {
	cs := getConsensusState(n)
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return uint(cs.currStep)
}

func resetForNextInstance(n *node, newStep uint64) {
        cs := getConsensusState(n)
        cs.mu.Lock()
        cs.currStep = newStep
        cs.maxID = 0
        cs.acceptedID = 0
        cs.acceptedVal = nil
        cs.promise = make(map[uint64]*promiseState)
        cs.mu.Unlock()
}

// ------------------------------
// Acceptor rules
// ------------------------------

// recordPrepare: only on strictly greater IDs; reject id==0
func recordPrepare(n *node, step, id uint) (bool, uint, *types.PaxosValue) {
    if id == 0 {
        return false, 0, nil
    }
    cs := getConsensusState(n)
    cs.mu.Lock()
    defer cs.mu.Unlock()
    if uint64(id) <= cs.maxID {
        return false, 0, nil
    }
    cs.maxID = uint64(id)
    return true, uint(cs.acceptedID), cs.acceptedVal
}

// recordPropose: accept only if proposed id matches maxID
func recordPropose(n *node, step, id uint, v types.PaxosValue) bool {
	cs := getConsensusState(n)
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if uint64(id) != cs.maxID {
		return false
	}
	if cs.acceptedVal != nil && cs.acceptedID == uint64(id) {
		return false
	}
	cs.acceptedID = uint64(id)
	valCopy := v
	cs.acceptedVal = &valCopy
	return true
}

func startPromiseRound(n *node, step, id uint, v types.PaxosValue) {
        cs := getConsensusState(n)
        cs.mu.Lock()
        defer cs.mu.Unlock()
        if cs.promise == nil {
                cs.promise = make(map[uint64]*promiseState)
        }
        valCopy := v
        cs.promise[uint64(step)] = &promiseState{
                id:        id,
                value:     valCopy,
                responders: make(map[string]struct{}),
        }
}

func recordPromiseAndCheck(n *node, step, id uint, from string, acceptedID uint, acceptedVal *types.PaxosValue) (bool, types.PaxosValue) {
        cs := getConsensusState(n)
        cs.mu.Lock()
        defer cs.mu.Unlock()

        ps := cs.promise[uint64(step)]
        if ps == nil || ps.id != id || ps.proposed {
                return false, types.PaxosValue{}
        }

        if ps.responders == nil {
                ps.responders = make(map[string]struct{})
        }
        if _, seen := ps.responders[from]; !seen {
                ps.responders[from] = struct{}{}
        }

        if acceptedVal != nil && acceptedID > ps.highestID {
                ps.highestID = acceptedID
                valCopy := *acceptedVal
                ps.highestVal = &valCopy
        }

        if len(ps.responders) >= computeQuorum(n) {
                ps.proposed = true
                chosen := ps.value
                if ps.highestVal != nil {
                        chosen = *ps.highestVal
                }
                return true, chosen
        }

        return false, types.PaxosValue{}
}


// ------------------------------
// Rumor / direct send helpers
// ------------------------------

func broadcastRumor(n *node, inner types.Message) error {
        if n == nil || n.conf.MessageRegistry == nil {
                return nil
        }
        innerMsg, err := n.conf.MessageRegistry.MarshalMessage(inner)
        if err != nil {
                return err
        }
        return n.Broadcast(innerMsg)
}

// broadcastDirect sends a transport-level packet for `inner` to all neighbors
// (outer message = inner's Name(), e.g., paxosaccept).
func broadcastDirect(n *node, inner types.Message) error {
	if n == nil || n.conf.MessageRegistry == nil || n.conf.Socket == nil {
		return nil
	}
	my := n.conf.Socket.GetAddress()
	if my == "" {
		return nil
	}
	tmsg, err := n.conf.MessageRegistry.MarshalMessage(inner)
	if err != nil {
		return err
	}

	// neighbor list from routing table (origin==relay and not me)
	rs := getRouteState(n)
	rs.mu.RLock()
	var neighbors []string
	for origin, relay := range rs.rt {
		if origin == relay && origin != my {
			neighbors = append(neighbors, origin)
		}
	}
	rs.mu.RUnlock()

	for _, dst := range neighbors {
		h := transport.NewHeader(my, my, dst)
		pkt := transport.Packet{Header: &h, Msg: &tmsg}
		_ = n.conf.Socket.Send(dst, pkt, sendTimeout)
	}
	// process locally too
	h := transport.NewHeader(my, my, my)
	_ = n.conf.MessageRegistry.ProcessPacket(transport.Packet{Header: &h, Msg: &tmsg})
	return nil
}

// sendPrivate sends `inner` as a PrivateMessage to a specific destination.
func sendPrivate(n *node, to string, inner types.Message) error {
	if to == "" {
		return nil
	}
	innerMsg, err := n.conf.MessageRegistry.MarshalMessage(inner)
	if err != nil {
		return err
	}
	pm := types.PrivateMessage{
		Recipients: map[string]struct{}{to: {}},
		Msg:        &innerMsg,
	}
	outer, err := n.conf.MessageRegistry.MarshalMessage(&pm)
	if err != nil {
		return err
	}
	return n.Broadcast(outer)
}

// ------------------------------
// Blockchain & TLC helpers
// ------------------------------

func computeBlockHash(b *types.BlockchainBlock) []byte {
	h := sha256.New()
	h.Write([]byte(strconv.Itoa(int(b.Index))))
	h.Write([]byte(b.Value.Filename))
	h.Write([]byte(b.Value.Metahash))
	h.Write(b.PrevHash)
	return h.Sum(nil)
}

func buildBlock(n *node, step uint64, v types.PaxosValue) *types.BlockchainBlock {
	bs := n.conf.Storage.GetBlockchainStore()
	prev := bs.Get(storage.LastBlockKey)
	if len(prev) == 0 {
		prev = make([]byte, 32) // 32 zero bytes for genesis
	}
	blk := &types.BlockchainBlock{
		Index:    uint(step),
		Value:    v,
		PrevHash: append([]byte(nil), prev...),
	}
	blk.Hash = computeBlockHash(blk)
	return blk
}

func storeBlock(n *node, b *types.BlockchainBlock) {
	bs := n.conf.Storage.GetBlockchainStore()
	if bs == nil || b == nil {
		return
	}
	buf, err := b.Marshal()
	if err != nil {
		return
	}
	key := hex.EncodeToString(b.Hash)
	bs.Set(key, buf)
	bs.Set(storage.LastBlockKey, b.Hash)
}

// called when we locally observe quorum of ACCEPTs for (step,id)
func onConsensusForStep(n *node, step uint64, v types.PaxosValue) {
	cs := getConsensusState(n)
	ts := getTLCState(n)

	// 1) Build block for this step (persisted when TLC quorum finalizes)
	blk := buildBlock(n, step, v)

	// 2) Ensure we broadcast TLC once for this step
	cs.mu.Lock()
	already := cs.tlcBroadcast[step]
	if !already {
		cs.tlcBroadcast[step] = true
	}
	cs.mu.Unlock()
	if !already {
		_ = broadcastRumor(n, &types.TLCMessage{Step: uint(step), Block: *blk})
	}

	// 3) Count our own TLC towards the step and try to advance
	ts.mu.Lock()
	if ts.seen[step] == nil {
		ts.seen[step] = make(map[string]struct{})
	}
	if my := n.conf.Socket.GetAddress(); my != "" {
		if _, seen := ts.seen[step][my]; !seen {
			ts.seen[step][my] = struct{}{}
			ts.count[step]++
		}
	}
	ts.last[step] = types.TLCMessage{Step: uint(step), Block: *blk}
	ts.mu.Unlock()

	tryAdvanceClock(n)
}

// catch-up loop: while we already have quorum TLCs for current step, finalize and advance
func tryAdvanceClock(n *node) {
	cs := getConsensusState(n)
	ts := getTLCState(n)

	threshold := computeQuorum(n)
	for {
		ts.mu.Lock()
		step := ts.step
		cnt := ts.count[step]
		ready := cnt >= threshold
		msg := ts.last[step]
		ts.mu.Unlock()

		if !ready {
			return
		}

		// Persist block (idempotent) and update name store
		storeBlock(n, &msg.Block)
		if ns := n.conf.Storage.GetNamingStore(); ns != nil && msg.Block.Value.Filename != "" {
			ns.Set(msg.Block.Value.Filename, []byte(msg.Block.Value.Metahash))
		}

		// If we haven't broadcast a TLC for this step, do it now (catch-up)
		cs.mu.Lock()
		sent := cs.tlcBroadcast[step]
		if !sent {
			cs.tlcBroadcast[step] = true
		}
		cs.mu.Unlock()
		if !sent {
			_ = broadcastRumor(n, &types.TLCMessage{Step: uint(step), Block: msg.Block})
		}

		// advance instance and reset acceptor
		ts.mu.Lock()
		delete(ts.count, step)
		delete(ts.last, step)
		delete(ts.seen, step)
		ts.step++
		ts.mu.Unlock()

		resetForNextInstance(n, step+1)
	}
}

// proposer retry ticker
func paxosRetryTicker(d time.Duration) <-chan time.Time {
	if d <= 0 {
		d = 2 * time.Second
	}
	return time.NewTimer(d).C
}
