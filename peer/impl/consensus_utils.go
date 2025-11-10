// consensus_utils.go
//
// Helpers for HW3 Paxos/TLC/Blockchain adapted to your codebase:
// - Step/ID are uint
// - Quorum uses Configuration.PaxosThreshold if set, else majority (N/2 + 1)
// - BlockchainBlock: Index uint, Hash/PrevHash []byte
// - Replace lastBlockKey with your storage constant if you have one.

package impl

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"

	"go.dedis.ch/cs438/storage"
	"go.dedis.ch/cs438/types" // PaxosValue, TLCMessage, BlockchainBlock
)

// If you already have a canonical key (e.g., storage.LastBlockKey), replace this.
const lastBlockKey = storage.LastBlockKey

// ------------------------------
// Step & quorum helpers
// ------------------------------

// getCurrentStep reads the TLC/Paxos instance index from consensusState.
func getCurrentStep(n *node) uint {
	cs := getConsensusState(n)
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return uint(cs.currStep)
}

// setCurrentStep updates the TLC step in consensusState.
func setCurrentStep(n *node, newStep uint) {
	cs := getConsensusState(n)
	cs.mu.Lock()
	cs.currStep = uint64(newStep)
	cs.mu.Unlock()
}

// computeQuorum returns the threshold using Configuration.PaxosThreshold if set;
// otherwise majority (N/2 + 1).
func computeQuorum(n *node) int {
	if n == nil || n.conf.TotalPeers == 0 {
		return 1
	}
	if n.conf.PaxosThreshold != nil {
		return n.conf.PaxosThreshold(n.conf.TotalPeers)
	}
	return int(n.conf.TotalPeers/2) + 1
}

// ------------------------------
// Acceptor state helpers
// ------------------------------

// acceptorStepOK checks that an incoming message matches our current step.
func acceptorStepOK(n *node, step uint) bool { return step == getCurrentStep(n) }

// recordPrepare applies the Prepare(ID) rule: accept iff ID > MaxID.
// Returns (ok, prevAcceptedID, prevAcceptedVal).
func recordPrepare(n *node, step, id uint) (bool, uint, *types.PaxosValue) {
	cs := getConsensusState(n)
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if uint64(step) != cs.currStep {
		return false, 0, nil
	}
	if uint64(id) <= cs.maxID {
		return false, 0, nil
	}
	cs.maxID = uint64(id)
	return uint64(id) > 0, uint(cs.acceptedID), cs.acceptedVal
}

// recordPropose applies the Propose(ID, Value) rule: accept iff ID == MaxID.
func recordPropose(n *node, step, id uint, v types.PaxosValue) bool {
	cs := getConsensusState(n)
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if uint64(step) != cs.currStep {
		return false
	}
	if uint64(id) != cs.maxID {
		return false
	}
	cs.acceptedID = uint64(id)
	valCopy := v
	cs.acceptedVal = &valCopy
	return true
}

// resetAcceptor clears acceptor state and sets the new step.
func resetAcceptor(n *node, newStep uint) {
	cs := getConsensusState(n)
	cs.mu.Lock()
	cs.currStep = uint64(newStep)
	cs.maxID = 0
	cs.acceptedID = 0
	cs.acceptedVal = nil
	cs.mu.Unlock()
}

// ------------------------------
// TLC buffering & quorum helpers
// ------------------------------

// storeTLCMessage buffers a TLC message by (step, sender). Returns current count.
func storeTLCMessage(n *node, step uint, sender string, msg types.TLCMessage) int {
	ts := getTLCState(n)
	ts.mu.Lock()
	defer ts.mu.Unlock()

	m, ok := ts.received[uint64(step)]
	if !ok {
		m = make(map[string]types.TLCMessage)
		ts.received[uint64(step)] = m
	}
	m[sender] = msg
	return len(m)
}

// hasTLCThreshold reports whether we have >= quorum TLC messages for step.
func hasTLCThreshold(n *node, step uint) bool {
	ts := getTLCState(n)
	ts.mu.Lock()
	defer ts.mu.Unlock()
	m := ts.received[uint64(step)]
	return m != nil && len(m) >= computeQuorum(n)
}

// markedTLCBroadcast reports whether we already broadcast our TLC for step.
func markedTLCBroadcast(n *node, step uint) bool {
	ts := getTLCState(n)
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.broadcasted[uint64(step)]
}

// markTLCBroadcast marks that we broadcast our TLC for step.
func markTLCBroadcast(n *node, step uint) {
	ts := getTLCState(n)
	ts.mu.Lock()
	ts.broadcasted[uint64(step)] = true
	ts.mu.Unlock()
}

// ------------------------------
// Blockchain helpers
// ------------------------------

// loadLastHash returns the 32-byte last hash or zeros if none.
func loadLastHash(n *node) (out [32]byte) {
	if n == nil || n.conf.Storage == nil {
		return out
	}
	bs := n.conf.Storage.GetBlockchainStore()
	if bs == nil {
		return out
	}
	raw := bs.Get(lastBlockKey) // replace with storage.LastBlockKey if you have it
	if len(raw) == 32 {
		copy(out[:], raw)
	}
	return out
}

// persistBlock stores the block by hex(Hash) and updates the last-block pointer.
func persistBlock(n *node, blk types.BlockchainBlock, hash [32]byte) error {
	if n == nil || n.conf.Storage == nil {
		return nil
	}
	bs := n.conf.Storage.GetBlockchainStore()
	if bs == nil {
		return nil
	}

	buf, err := blk.Marshal()
	if err != nil {
		return err
	}
	key := hex.EncodeToString(hash[:])
	bs.Set(key, buf)
	bs.Set(lastBlockKey, hash[:]) // replace with storage.LastBlockKey if available
	return nil
}

// bytesTo32 copies a slice into a [32]byte (truncating/padding as needed).
func bytesTo32(b []byte) (out [32]byte) {
	if len(b) >= 32 {
		copy(out[:], b[:32])
	} else {
		copy(out[:], b)
	}
	return out
}

// quorum = conf.PaxosThreshold(TotalPeers) if set, else N/2+1
func paxosThreshold(n *node) int {
	N := n.conf.TotalPeers
	if N == 0 {
		N = 1
	}
	if n.conf.PaxosThreshold != nil {
		return n.conf.PaxosThreshold(N)
	}
	return int(N/2) + 1
}

func broadcastRumor(n *node, inner types.Message) error {
	if n == nil || n.conf.Socket == nil {
		return nil
	}
	my := n.conf.Socket.GetAddress()
	if my == "" {
		return nil
	}

	// Marshal the inner message
	innerMsg, err := n.conf.MessageRegistry.MarshalMessage(inner)
	if err != nil {
		return err
	}

	// Wrap in a single rumor with a fresh sequence
	rm := types.RumorsMessage{
		Rumors: []types.Rumor{{
			Origin:   my,
			Sequence: nextSequence(n),
			Msg:      &innerMsg,
		}},
	}

	// Marshal the rumors to a transport.Message, then broadcast it
	outerMsg, err := n.conf.MessageRegistry.MarshalMessage(&rm)
	if err != nil {
		return err
	}
	return n.Broadcast(outerMsg)
}

// ---------- Blockchain helpers ----------

func computeBlockHash(b *types.BlockchainBlock) []byte {
	// H = sha256(Index || v.Filename || v.Metahash || Prevhash)
	h := sha256.New()
	h.Write([]byte(strconv.Itoa(int(b.Index))))
	h.Write([]byte(b.Value.Filename))
	h.Write([]byte(b.Value.Metahash))
	h.Write(b.PrevHash)
	sum := h.Sum(nil)
	return sum
}

func loadLastBlockHash(n *node) []byte {
	bs := n.conf.Storage.GetBlockchainStore()
	if bs == nil {
		return nil
	}
	// The handout suggests keeping a "LastBlockKey" (see tests); use that key.
	const lastKey = "LastBlockKey"
	return bs.Get(lastKey)
}

func storeLastBlockHash(n *node, hash []byte) {
	bs := n.conf.Storage.GetBlockchainStore()
	if bs == nil {
		return
	}
	const lastKey = "LastBlockKey"
	bs.Set(lastKey, hash)
}

func storeBlock(n *node, b *types.BlockchainBlock) error {
	bs := n.conf.Storage.GetBlockchainStore()
	if bs == nil {
		return nil
	}
	buf, err := b.Marshal()
	if err != nil {
		return err
	}
	key := hex.EncodeToString(b.Hash)
	bs.Set(key, buf)
	storeLastBlockHash(n, b.Hash)
	return nil
}

func buildBlock(n *node, step uint64, val types.PaxosValue) (*types.BlockchainBlock, error) {
	var prev32 [32]byte
	prevHash := loadLastBlockHash(n)
	if prevHash == nil || len(prevHash) == 0 {
		prevHash = prev32[:]
	}
	b := &types.BlockchainBlock{
		Index:    uint(step),
		Value:    val,
		PrevHash: prevHash,
	}
	b.Hash = computeBlockHash(b)
	return b, nil
}

// ---------- TLC helpers ----------

// Called when we know consensus (threshold of Accepts) for current step.
func onConsensusForStep(n *node, step uint64, id uint64, val types.PaxosValue) {
	cs := getConsensusState(n)
	ts := getTLCState(n)

	// 1) Build & store block BEFORE TLC broadcast (per handout)
	block, err := buildBlock(n, step, val)
	if err == nil {
		_ = storeBlock(n, block)
	}

	// 2) If not already broadcast its TLC for this step, do it once
	cs.mu.Lock()
	already := cs.tlcBroadcast[step]
	if !already {
		cs.tlcBroadcast[step] = true
	}
	cs.mu.Unlock()

	if !already {
		_ = broadcastRumor(n, &types.TLCMessage{
			Step:  uint(step),
			Block: *block,
		})
	}

	// 3) Count TLCs we have (including our own) and advance clock if threshold
	// We treat our own TLC as "received" too:
	my := n.conf.Socket.GetAddress()
	ts.mu.Lock()
	if _, ok := ts.received[step]; !ok {
		ts.received[step] = make(map[string]types.TLCMessage)
	}
	ts.received[step][my] = types.TLCMessage{Step: uint(step), Block: *block}
	ts.mu.Unlock()

	tryAdvanceClock(n)
}

// Try to move TLC forward while we already have quorums (catch-up loop).
func tryAdvanceClock(n *node) {
	cs := getConsensusState(n)
	ts := getTLCState(n)

	threshold := paxosThreshold(n)

	for {
		ts.mu.Lock()
		step := ts.step
		cnt := len(ts.received[step])
		// We also allow advancing if we already broadcasted TLC for this step and collected quorum
		ready := cnt >= threshold
		var block types.TLCMessage
		if ready {
			// pick any TLC for that step to extract block
			for _, m := range ts.received[step] {
				block = m
				break
			}
		}
		ts.mu.Unlock()

		if !ready {
			return
		}

		// 1) Add block to blockchain (already stored by sender; but replicate just in case)
		_ = storeBlock(n, &block.Block)

		// 2) Update name store with value from block
		n.conf.Storage.GetNamingStore().Set(block.Block.Value.Filename, []byte(block.Block.Value.Metahash))

		// 3) If we haven't broadcast TLC for this step yet (pure TLC quorum case), do it once
		cs.mu.Lock()
		sent := cs.tlcBroadcast[step]
		cs.mu.Unlock()
		if !sent {
			_ = broadcastRumor(n, &types.TLCMessage{
				Step:  uint(step),
				Block: block.Block,
			})
			cs.mu.Lock()
			cs.tlcBroadcast[step] = true
			cs.mu.Unlock()
		}

		// 4) Advance step
		ts.mu.Lock()
		ts.step++
		ts.mu.Unlock()

		// Loop to catch-up if we already have quorum for the new step
	}
}

// Sleep helper for Tag retry
func paxosRetryTicker(d time.Duration) <-chan time.Time {
	if d <= 0 {
		d = 2 * time.Second
	}
	return time.NewTimer(d).C
}
