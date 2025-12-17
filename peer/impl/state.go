// state.go
//
// This file manages peer state and provides concurrency-safe getters, setters and protocol helpers.
//

// AI-assited for HW3 debugging and commenting
package impl

import (
	"encoding/hex"
	"sync"
	"time"

	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"
	"golang.org/x/xerrors"
)

// ============================================================================
// Global sync.Map-backed registries
// ============================================================================
var (
	peerStops     sync.Map // map[*node]chan struct{}
	peerDones     sync.Map // map[*node]chan struct{}
	peerRun       sync.Map // map[*node]*runState
	peerOnce      sync.Map // map[*node]*sync.Once
	peerRoutes    sync.Map // map[*node]*routeState
	peerSeqs      sync.Map // map[*node]*seqState
	peerStatus    sync.Map // map[*node]*statusState
	peerStore     sync.Map // map[*node]*storeState
	peerAcks      sync.Map // map[*node]*ackState
	peerData      sync.Map // map[*node]*dataState
	peerSearch    sync.Map // map[*node]*searchState
	peerCatalog   sync.Map // map[*node]*catalogState
	peerSeenDRQ   sync.Map // map[*node]*seenSet for DataRequest dedup
	peerSeenSRQ   sync.Map // map[*node]*seenSet for SearchRequest dedup
	peerConsensus sync.Map // map[*node]*consensusState
	peerTLC       sync.Map // map[*node]*tlcState
	peerMissing   sync.Map // map[*node]*missingState
	peerNameCoin  sync.Map // map[*node]*NameCoinState
	peerPendingTx sync.Map // map[*node]*pendingTxState
	peerChainSync sync.Map // map[*node]*chainSyncState
	peerTokens    sync.Map // map[*node]*TokenState
)

// ============================================================================
// Internal state structures
// ============================================================================
type runState struct {
	mu      sync.Mutex
	running bool
}
type routeState struct {
	mu sync.RWMutex
	rt peer.RoutingTable
}
type seqState struct {
	mu  sync.Mutex
	seq uint
}
type statusState struct {
	mu     sync.Mutex
	status types.StatusMessage
}
type storeState struct {
	mu    sync.Mutex
	store map[string]map[uint]*transport.Message
}

type ackWait struct{ stop chan struct{} }
type ackState struct {
	mu    sync.Mutex
	waits map[string]*ackWait
}

type dataState struct {
	mu    sync.Mutex
	waits map[string]*dataWait
}
type dataReply struct {
	Key   string
	Value []byte
}
type dataWait struct{ ch chan dataReply }

type searchReply struct{ Responses []types.FileInfo }
type searchWait struct{ ch chan searchReply }
type searchState struct {
	mu    sync.Mutex
	waits map[string]*searchWait
}

type catalogState struct {
	mu  sync.RWMutex
	cat peer.Catalog
}

type drqSeen struct {
	mu   sync.Mutex
	seen map[string]struct{}
}
type srqSeen struct {
	mu   sync.Mutex
	seen map[string]struct{}
}

type consensusState struct {
	mu          sync.Mutex
	currStep    uint64
	maxID       uint64
	acceptedID  uint64
	acceptedVal *types.PaxosValue

	// quorum detection for Accepts: step -> id -> count/value
	acceptCnt map[uint64]map[uint64]int
	acceptVal map[uint64]map[uint64]types.PaxosValue

	// whether we already broadcast TLC for step
	tlcBroadcast map[uint64]bool

	promise map[uint64]*promiseState
}

type promiseState struct {
	id         uint
	value      types.PaxosValue
	responders map[string]struct{}
	highestID  uint
	highestVal *types.PaxosValue
	proposed   bool
}

type tlcState struct {
	mu          sync.Mutex
	step        uint64
	count       map[uint64]int              // step -> number of TLC messages seen
	last        map[uint64]types.TLCMessage // step -> representative TLC
	broadcasted map[uint64]bool
	seen        map[uint64]map[string]struct{}
}

type missingState struct {
	mu   sync.RWMutex
	sent map[string]map[string]missingEntry
}

type missingEntry struct {
	seq uint
	ts  time.Time
}

// ============================================================================
// Namecoin domain registration state
// ============================================================================

type nameCommitEntry struct {
	FromOwner    string // who broadcast name_new
	NameHash     []byte // Hash(salt || domain)
	Fee          uint64 // fee paid at commit time
	CommitHeight uint64 // block / step height when name_new was applied
	Signature    []byte // signature of the sender/owner
}

type domainEntry struct {
	Domain           string // "example.bit"
	Owner            string // Namecoin address / owner ID
	Value            string // arbitrary data (IP, JSON, etc.)
	NameHash         []byte // original commitment hash (for reference)
	RegisteredHeight uint64 // when firstupdate was confirmed
	ExpireHeight     uint64 // block height when domain expires
}
type NameCoinState struct {
	mu sync.RWMutex
	// Pending commitments from name_new: hex(NameHash) -> commit
	commitments map[string]*nameCommitEntry

	// Registered domains: domain name -> record
	domains         map[string]*domainEntry
	nameNewNotifier map[string]chan *types.Transaction
	fUpdateNotifier map[string]chan *types.Transaction
}

type pendingTxState struct {
	mu  sync.Mutex
	txs []*types.Transaction
}

func setNameNewNotifier(n *node, hash string, nameNewNot chan *types.Transaction) {
	ns := getNameCoinState(n)
	ns.mu.Lock()
	defer ns.mu.Unlock()

	ns.nameNewNotifier[hash] = nameNewNot

}
func getNameNewNotifier(n *node, hash string) chan *types.Transaction {
	ns := getNameCoinState(n)
	ns.mu.Lock()
	defer ns.mu.Unlock()

	return ns.nameNewNotifier[hash]
}
func deleteNameNewNotifier(n *node, hash string) {
	ns := getNameCoinState(n)
	ns.mu.Lock()
	defer ns.mu.Unlock()

	delete(ns.nameNewNotifier, hash)

}

func setfUpdateNotifier(n *node, hash string, fUpdateNot chan *types.Transaction) {
	ns := getNameCoinState(n)
	ns.mu.Lock()
	defer ns.mu.Unlock()

	ns.fUpdateNotifier[hash] = fUpdateNot

}
func getfUpdateNotifier(n *node, hash string) chan *types.Transaction {
	ns := getNameCoinState(n)
	ns.mu.Lock()
	defer ns.mu.Unlock()

	return ns.fUpdateNotifier[hash]
}
func deletefUpdateNotifier(n *node, hash string) {
	ns := getNameCoinState(n)
	ns.mu.Lock()
	defer ns.mu.Unlock()

	delete(ns.fUpdateNotifier, hash)

}
func getPendingTxState(n *node) *pendingTxState {
	if v, ok := peerPendingTx.Load(n); ok {
		return v.(*pendingTxState)
	}
	ps := &pendingTxState{}
	if v, loaded := peerPendingTx.LoadOrStore(n, ps); loaded {
		return v.(*pendingTxState)
	}
	return ps
}

func addPendingTx(n *node, tx *types.Transaction) {
	if tx == nil {
		return
	}
	ps := getPendingTxState(n)
	ps.mu.Lock()
	defer ps.mu.Unlock()

	// copy to avoid aliasing caller’s struct
	copyTx := *tx
	ps.txs = append(ps.txs, &copyTx)
}

func getNameCoinState(n *node) *NameCoinState {
	if v, ok := peerNameCoin.Load(n); ok {
		return v.(*NameCoinState)
	}

	ns := &NameCoinState{
		commitments:     make(map[string]*nameCommitEntry),
		domains:         make(map[string]*domainEntry),
		fUpdateNotifier: make(map[string]chan *types.Transaction),
		nameNewNotifier: make(map[string]chan *types.Transaction),
	}

	if v, loaded := peerNameCoin.LoadOrStore(n, ns); loaded {
		return v.(*NameCoinState)
	}
	return ns
}
func setNameNewEntry(n *node, tx *types.Transaction, commitHeight uint64) error {
	if tx.Type != types.TxNameNew {
		return xerrors.Errorf("not a name_new transaction")
	}

	ns := getNameCoinState(n)
	ns.mu.Lock()
	defer ns.mu.Unlock()
	nameHashHex := hex.EncodeToString(tx.NameHash)
	ns.commitments[nameHashHex] = &nameCommitEntry{FromOwner: tx.FromOwner,
		NameHash:     tx.NameHash,
		Fee:          tx.Fee,
		CommitHeight: commitHeight,
		Signature:    tx.Signature}

	return nil
}

func setNameFirstUpdateEntry(n *node, tx *types.Transaction, registeredHeight uint64) error {
	if tx.Type != types.TxNameFirstUpdate {
		return xerrors.Errorf("not a name_firsupdate transaction")
	}
	ns := getNameCoinState(n)
	ns.mu.Lock()
	defer ns.mu.Unlock()

	ns.domains[tx.DomainName] = &domainEntry{Domain: tx.DomainName,
		Owner:            tx.FromOwner,
		Value:            tx.Value,
		NameHash:         tx.NameHash,
		RegisteredHeight: registeredHeight,
		ExpireHeight:     registeredHeight + types.ExpirationDelay}

	return nil
}

func deleteCommitEntry(n *node, nameHash []byte) {
	ns := getNameCoinState(n)

	ns.mu.Lock()
	defer ns.mu.Unlock()
	nameHashHex := hex.EncodeToString(nameHash)
	delete(ns.commitments, nameHashHex)

}

func updateDomain(n *node, name string, value string, currHeight uint64) {
	ns := getNameCoinState(n)

	ns.mu.Lock()
	defer ns.mu.Unlock()

	domainEntry := ns.domains[name]
	if domainEntry == nil {
		return
	}

	domainEntry.Value = value
	domainEntry.ExpireHeight = currHeight + types.ExpirationDelay
}

// ============================================================================
// Chain synchronization state
// ============================================================================

type chainSyncRequest struct {
	originalLength int
	done           chan struct{}
}

type chainSyncState struct {
	mu              sync.Mutex
	pendingRequests map[string]*chainSyncRequest
}

func getChainSyncState(n *node) *chainSyncState {
	if v, ok := peerChainSync.Load(n); ok {
		return v.(*chainSyncState)
	}

	cs := &chainSyncState{
		pendingRequests: make(map[string]*chainSyncRequest),
	}

	if v, loaded := peerChainSync.LoadOrStore(n, cs); loaded {
		return v.(*chainSyncState)
	}
	return cs
}

func getTokenState(n *node) *TokenState {
	if v, ok := peerTokens.Load(n); ok {
		return v.(*TokenState)
	}

	ts := NewTokenState()

	// Bootstrap: give the peer initial tokens (5 tokens)
	if n.conf.Socket != nil {
		addr := n.conf.Socket.GetAddress()
		if addr != "" {
			ts.mu.Lock()
			ts.balances[addr] = 5
			ts.mu.Unlock()
		}
	}

	if v, loaded := peerTokens.LoadOrStore(n, ts); loaded {
		return v.(*TokenState)
	}
	return ts
}

// applyBlockToNameCoinState applies the transactions from a successfully mined block
// to the NameCoinState. This is called AFTER the block is added to the blockchain
// to ensure state consistency.
func applyBlockToNameCoinState(n *node, blockHeight uint64, acceptedTxs []*types.Transaction) {
	if len(acceptedTxs) == 0 {
		return
	}

	// Apply each transaction to NameCoinState in the same order they were validated
	for _, tx := range acceptedTxs {
		if tx == nil {
			continue
		}

		switch tx.Type {
		case types.TxNameNew:
			if err := setNameNewEntry(n, tx, blockHeight); err != nil {
				plog.Warn().Err(err).Msg("failed to apply name_new to state after mining")
			}

			// Notify waiter that the commit has been approved (best-effort)
			if commitChan := getNameNewNotifier(n, hex.EncodeToString(tx.NameHash)); commitChan != nil {
				select {
				case commitChan <- tx:
				default:
					// no listener / buffer full: ignore
				}
			}

		case types.TxNameFirstUpdate:
			if err := setNameFirstUpdateEntry(n, tx, blockHeight); err != nil {
				plog.Warn().Err(err).Msg("failed to apply name_firstupdate to state after mining")
			} else {
				// remove commitment; reveal done
				deleteCommitEntry(n, tx.NameHash)
			}

		case types.TxNameUpdate:
			updateDomain(n, tx.DomainName, tx.Value, blockHeight)

		default:
			// Unknown transaction type, skip
		}
	}
}

// ============================================================================
// Routing Table State
// ============================================================================
func getRouteState(n *node) *routeState {
	if v, ok := peerRoutes.Load(n); ok {
		return v.(*routeState)
	}
	rs := &routeState{rt: make(peer.RoutingTable)}
	if n.conf.Socket != nil {
		if addr := n.conf.Socket.GetAddress(); addr != "" {
			rs.rt[addr] = addr
		}
	}
	if v, loaded := peerRoutes.LoadOrStore(n, rs); loaded {
		return v.(*routeState)
	}
	return rs
}

func nextHopFor(n *node, dest string) string {
	rs := getRouteState(n)
	rs.mu.RLock()
	defer rs.mu.RUnlock()
	return rs.rt[dest]
}

// ============================================================================
// Run State and Initialization
// ============================================================================
func getRunState(n *node) *runState {
	if v, ok := peerRun.Load(n); ok {
		return v.(*runState)
	}
	rs := &runState{}
	if v, loaded := peerRun.LoadOrStore(n, rs); loaded {
		return v.(*runState)
	}
	return rs
}

func getOnce(n *node) *sync.Once {
	if v, ok := peerOnce.Load(n); ok {
		return v.(*sync.Once)
	}
	o := &sync.Once{}
	if v, loaded := peerOnce.LoadOrStore(n, o); loaded {
		return v.(*sync.Once)
	}
	return o
}

// ============================================================================
// Sequence State
// ============================================================================
func getSeqState(n *node) *seqState {
	if v, ok := peerSeqs.Load(n); ok {
		return v.(*seqState)
	}
	ss := &seqState{seq: 0}
	if v, loaded := peerSeqs.LoadOrStore(n, ss); loaded {
		return v.(*seqState)
	}
	return ss
}

func nextSequence(n *node) uint {
	ss := getSeqState(n)
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.seq++
	return ss.seq
}

// ============================================================================
// Status State
// ============================================================================
func getStatusState(n *node) *statusState {
	if v, ok := peerStatus.Load(n); ok {
		return v.(*statusState)
	}
	st := &statusState{status: make(types.StatusMessage)}
	if v, loaded := peerStatus.LoadOrStore(n, st); loaded {
		return v.(*statusState)
	}
	return st
}

func getStatus(n *node) types.StatusMessage {
	st := getStatusState(n)
	st.mu.Lock()
	defer st.mu.Unlock()
	statusCopy := make(types.StatusMessage, len(st.status))
	for k, v := range st.status {
		statusCopy[k] = v
	}
	return statusCopy
}

func updateStatus(n *node, origin string, seq uint) {
	st := getStatusState(n)
	st.mu.Lock()
	defer st.mu.Unlock()
	st.status[origin] = seq
}

func getLastSequence(n *node, origin string) uint {
	st := getStatusState(n)
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.status[origin]
}

// ============================================================================
// Rumor Store State
// ============================================================================
func getStore(n *node) *storeState {
	if v, ok := peerStore.Load(n); ok {
		return v.(*storeState)
	}
	ss := &storeState{store: make(map[string]map[uint]*transport.Message)}
	if v, loaded := peerStore.LoadOrStore(n, ss); loaded {
		return v.(*storeState)
	}
	return ss
}

func isExpectedRumor(n *node, origin string, seq uint) bool {
	lastSeq := getLastSequence(n, origin)
	return seq == lastSeq+1
}

func putRumor(n *node, origin string, seq uint, inner *transport.Message) {
	st := getStore(n)
	st.mu.Lock()
	defer st.mu.Unlock()

	m, ok := st.store[origin]
	if !ok {
		m = make(map[uint]*transport.Message)
		st.store[origin] = m
	}
	m[seq] = inner
}

func getRumor(n *node, origin string, seq uint) (*transport.Message, bool) {
	st := getStore(n)
	st.mu.Lock()
	defer st.mu.Unlock()
	m, ok := st.store[origin]
	if !ok {
		return nil, false
	}
	msg, ok := m[seq]
	return msg, ok
}

// ============================================================================
// ACK State
// ============================================================================
func getAckState(n *node) *ackState {
	if v, ok := peerAcks.Load(n); ok {
		return v.(*ackState)
	}
	as := &ackState{waits: make(map[string]*ackWait)}
	if v, loaded := peerAcks.LoadOrStore(n, as); loaded {
		return v.(*ackState)
	}
	return as
}

func registerAckWait(n *node, pktID string) *ackWait {
	as := getAckState(n)
	as.mu.Lock()
	defer as.mu.Unlock()
	aw := &ackWait{stop: make(chan struct{})}
	as.waits[pktID] = aw
	return aw
}

func stopAckWait(n *node, pktID string) {
	as := getAckState(n)
	as.mu.Lock()
	defer as.mu.Unlock()
	if aw, ok := as.waits[pktID]; ok {
		close(aw.stop)
		delete(as.waits, pktID)
	}
}

// ============================================================================
// Rumor ACK and Retries
// ============================================================================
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
		plog.Warn().Msgf("ackmgr: marshal rumor failed")
		return false
	}
	hdr := transport.NewHeader(my, my, dst)
	pkt := transport.Packet{Header: &hdr, Msg: &tmsg}

	aw := registerAckWait(n, pkt.Header.PacketID)
	_ = n.conf.Socket.Send(dst, pkt, sendTimeout)

	if timeout == 0 {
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

// ============================================================================
// Data State
// ============================================================================
func getDataState(n *node) *dataState {
	if v, ok := peerData.Load(n); ok {
		return v.(*dataState)
	}
	ds := &dataState{waits: make(map[string]*dataWait)}
	if v, loaded := peerData.LoadOrStore(n, ds); loaded {
		return v.(*dataState)
	}
	return ds
}

func registerDataWait(n *node, reqID string) *dataWait {
	ds := getDataState(n)
	ds.mu.Lock()
	defer ds.mu.Unlock()
	w := &dataWait{ch: make(chan dataReply, 1)}
	ds.waits[reqID] = w
	return w
}

func notifyDataWait(n *node, reqID string, dr dataReply) bool {
	ds := getDataState(n)
	ds.mu.Lock()
	w, ok := ds.waits[reqID]
	if ok {
		delete(ds.waits, reqID)
	}
	ds.mu.Unlock()
	if !ok {
		return false
	}

	select {
	case w.ch <- dr:
	default:
	}
	close(w.ch)
	return true
}

func stopDataWait(n *node, reqID string) {
	ds := getDataState(n)
	ds.mu.Lock()
	w, ok := ds.waits[reqID]
	if ok {
		delete(ds.waits, reqID)
	}
	ds.mu.Unlock()
	if ok {
		close(w.ch)
	}
}

// ============================================================================
// Search State
// ============================================================================
func getSearchState(n *node) *searchState {
	if v, ok := peerSearch.Load(n); ok {
		return v.(*searchState)
	}
	ss := &searchState{waits: make(map[string]*searchWait)}
	if v, loaded := peerSearch.LoadOrStore(n, ss); loaded {
		return v.(*searchState)
	}
	return ss
}

func registerSearchWait(n *node, reqID string) *searchWait {
	ss := getSearchState(n)
	ss.mu.Lock()
	defer ss.mu.Unlock()
	w := &searchWait{ch: make(chan searchReply, 64)}
	ss.waits[reqID] = w
	return w
}

func notifySearchWait(n *node, reqID string, sr searchReply) {
	ss := getSearchState(n)
	ss.mu.Lock()
	w, ok := ss.waits[reqID]
	ss.mu.Unlock()
	if !ok {
		return
	}

	select {
	case w.ch <- sr:
	default:
	}
}

func stopSearchWait(n *node, reqID string) {
	ss := getSearchState(n)
	ss.mu.Lock()
	w, ok := ss.waits[reqID]
	if ok {
		delete(ss.waits, reqID)
	}
	ss.mu.Unlock()
	if ok {
		close(w.ch)
	}
}

// ============================================================================
// Catalog State
// ============================================================================
func getCatalogState(n *node) *catalogState {
	if v, ok := peerCatalog.Load(n); ok {
		return v.(*catalogState)
	}
	cs := &catalogState{cat: make(peer.Catalog)}
	if v, loaded := peerCatalog.LoadOrStore(n, cs); loaded {
		return v.(*catalogState)
	}
	return cs
}

func getDRQSeen(n *node) *drqSeen {
	if v, ok := peerSeenDRQ.Load(n); ok {
		return v.(*drqSeen)
	}
	s := &drqSeen{seen: make(map[string]struct{})}
	if v, loaded := peerSeenDRQ.LoadOrStore(n, s); loaded {
		return v.(*drqSeen)
	}
	return s
}

func markDRQIfNew(n *node, reqID, key string) bool {
	s := getDRQSeen(n)
	s.mu.Lock()
	defer s.mu.Unlock()
	k := reqID + "|" + key
	if _, ok := s.seen[k]; ok {
		return false
	}
	s.seen[k] = struct{}{}
	return true
}

func getSRQSeen(n *node) *srqSeen {
	if v, ok := peerSeenSRQ.Load(n); ok {
		return v.(*srqSeen)
	}
	s := &srqSeen{seen: make(map[string]struct{})}
	if v, loaded := peerSeenSRQ.LoadOrStore(n, s); loaded {
		return v.(*srqSeen)
	}
	return s
}

func markSRQIfNew(n *node, reqID string) bool {
	s := getSRQSeen(n)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.seen[reqID]; ok {
		return false
	}
	s.seen[reqID] = struct{}{}
	return true
}

// ----------------------------------------------------------------------------
// ConsensusState helpers
// ----------------------------------------------------------------------------

// getConsensusState returns the Paxos consensus state associated with the node.
// It initializes one if missing.
func getConsensusState(n *node) *consensusState {
	if v, ok := peerConsensus.Load(n); ok {
		return v.(*consensusState)
	}
	cs := &consensusState{
		acceptCnt:    make(map[uint64]map[uint64]int),
		acceptVal:    make(map[uint64]map[uint64]types.PaxosValue),
		tlcBroadcast: make(map[uint64]bool),
		promise:      make(map[uint64]*promiseState),
	}
	if v, loaded := peerConsensus.LoadOrStore(n, cs); loaded {
		return v.(*consensusState)
	}
	return cs
}

// getTLCState returns the TLC state associated with the node.
// It initializes one if missing.
func getTLCState(n *node) *tlcState {
	if v, ok := peerTLC.Load(n); ok {
		return v.(*tlcState)
	}
	ts := &tlcState{
		count:       make(map[uint64]int),
		last:        make(map[uint64]types.TLCMessage),
		broadcasted: make(map[uint64]bool),
		seen:        make(map[uint64]map[string]struct{}),
	}
	if v, loaded := peerTLC.LoadOrStore(n, ts); loaded {
		return v.(*tlcState)
	}
	return ts
}

func getMissingState(n *node) *missingState {
	if v, ok := peerMissing.Load(n); ok {
		return v.(*missingState)
	}
	ms := &missingState{
		sent: make(map[string]map[string]missingEntry),
	}
	if v, loaded := peerMissing.LoadOrStore(n, ms); loaded {
		return v.(*missingState)
	}
	return ms
}

func markMissingSent(n *node, dest, origin string, seq uint) {
	if dest == "" || origin == "" {
		return
	}
	ms := getMissingState(n)
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if ms.sent[dest] == nil {
		ms.sent[dest] = make(map[string]missingEntry)
	}
	ms.sent[dest][origin] = missingEntry{seq: seq, ts: time.Now()}
}

func lastMissingSent(n *node, dest, origin string) (missingEntry, bool) {
	if dest == "" || origin == "" {
		return missingEntry{}, false
	}
	ms := getMissingState(n)
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	if ms.sent[dest] == nil {
		return missingEntry{}, false
	}
	entry, ok := ms.sent[dest][origin]
	return entry, ok
}
