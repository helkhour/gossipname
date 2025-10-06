package impl

import (
        "errors"
        "io"
        "math/rand"
        "os"
        "sync"
        "time"

        "github.com/rs/xid"
        "github.com/rs/zerolog"
        "go.dedis.ch/cs438/peer"
        "go.dedis.ch/cs438/transport"
        "go.dedis.ch/cs438/types"
        "golang.org/x/xerrors"
)

// ---------- per-peer process state (without modifying node) ----------

// stop & done channels keyed by peer pointer
var peerStops sync.Map // map[*node]chan struct{}
var peerDones sync.Map // map[*node]chan struct{}

// running state keyed by peer pointer
type runState struct {
        mu      sync.Mutex
        running bool
}
var peerRun sync.Map // map[*node]*runState

// once-per-peer registration
var peerOnce sync.Map // map[*node]*sync.Once

// per-peer routing state (thread-safe)
type routeState struct {
        mu sync.RWMutex
        rt peer.RoutingTable // map[string]string
}
var peerRoutes sync.Map // map[*node]*routeState


type storeState struct {
	mu    sync.Mutex
	store map[string]map[uint]*transport.Message
}
var peerStore sync.Map // map[*node]*storeState

// per-peer sequence tracking for rumors
type seqState struct {
        mu  sync.Mutex
        seq uint
}

var peerSeqs sync.Map // map[*node]*seqState

// per-peer rumor status tracking (sequence numbers received from each origin)
type statusState struct {
        mu     sync.Mutex
        status types.StatusMessage // map[string]uint
}

type ackWait struct {
	stop chan struct{}
}

type ackState struct {
	mu    sync.Mutex
	waits map[string]*ackWait // PacketID -> waiter
}

var peerAcks sync.Map // map[*node]*ackState

var peerStatus sync.Map // map[*node]*statusState

var plog zerolog.Logger

func init() {
        if os.Getenv("GLOG") == "no" {
                plog = zerolog.New(io.Discard)
                return
        }
        plog = zerolog.New(os.Stdout).With().Timestamp().Str("role", "peer").Logger()
}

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

func updateStatus(n *node, origin string, seq uint) {
        st := getStatusState(n)
        st.mu.Lock()
        defer st.mu.Unlock()
        st.status[origin] = seq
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

func getLastSequence(n *node, origin string) uint {
        st := getStatusState(n)
        st.mu.Lock()
        defer st.mu.Unlock()
        return st.status[origin]
}

func isExpectedRumor(n *node, origin string, seq uint) bool {
        lastSeq := getLastSequence(n, origin)
        return seq == lastSeq+1
}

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

// NewPeer creates a new peer. You can change the content and location of this
// function but you MUST NOT change its signature and package location.
func NewPeer(conf peer.Configuration) peer.Peer {
        // here you must return a struct that implements the peer.Peer functions.
        // Therefore, you are free to rename and change it as you want.
        return &node{conf: conf}
}

// node implements a peer to build a Peerster system
//
// - implements peer.Peer
type node struct {
        peer.Peer
        // You probably want to keep the peer.Configuration on this struct:
        conf peer.Configuration
}


const (
        recvTimeout = time.Second
        sendTimeout = time.Second
)
// Start implements peer.Service
func (n *node) Start() error {
        if err := n.validateConfig(); err != nil {
                return err
        }
        rs := getRunState(n)
        rs.mu.Lock()
        if rs.running {
                rs.mu.Unlock()
                return nil 
        }

        stop := make(chan struct{})
        done := make(chan struct{})
        peerStops.Store(n, stop)
        peerDones.Store(n, done)
        rs.running = true
        rs.mu.Unlock()

        n.ensureSelfRoute()

        getOnce(n).Do(func() {
                n.conf.MessageRegistry.RegisterMessageCallback(types.ChatMessage{}, n.execChatMessage)
                n.conf.MessageRegistry.RegisterMessageCallback(types.RumorsMessage{}, n.execRumorsMessage)
				n.conf.MessageRegistry.RegisterMessageCallback(types.StatusMessage{}, n.execStatusMessage)
				n.conf.MessageRegistry.RegisterMessageCallback(types.AckMessage{}, n.execAckMessage)
				n.conf.MessageRegistry.RegisterMessageCallback(types.EmptyMessage{}, n.execEmptyMessage)
				n.conf.MessageRegistry.RegisterMessageCallback(types.PrivateMessage{}, n.execPrivateMessage)
			})

        go n.recvLoop(stop, done)

		if n.conf.AntiEntropyInterval > 0 {
			go n.antiEntropyLoop(stop, n.conf.AntiEntropyInterval)
		}

		if n.conf.HeartbeatInterval > 0 {

			go n.sendHeartbeatOnce()
		go n.heartbeatLoop(stop, n.conf.HeartbeatInterval)
}
        return nil
}

func (n *node) validateConfig() error {
        if n.conf.Socket == nil {
                return xerrors.Errorf("start: nil socket in configuration")
        }
        if n.conf.MessageRegistry == nil {
                return xerrors.Errorf("start: nil message registry in configuration")
        }
        return nil
}

func (n *node) ensureSelfRoute() {
        if my := n.conf.Socket.GetAddress(); my != "" {
                rs := getRouteState(n)
                rs.mu.Lock()
                rs.rt[my] = my
                rs.mu.Unlock()
        }
}

func (n *node) recvLoop(stop, done chan struct{}) {
        defer close(done)

        for {
                select {
                case <-stop:
                        return
                default:
                }

                pkt, err := n.conf.Socket.Recv(recvTimeout)
                if errors.Is(err, transport.TimeoutError(0)) {
                        continue
                }

                select {
                case <-stop:
                        return
                default:
                }

                if err != nil || pkt.Header == nil || pkt.Msg == nil {
                        continue // invalid packet; keep running -> defensive programming
                }

                myAddr := n.conf.Socket.GetAddress()
                if myAddr == "" {
                        continue
                }
                dest := pkt.Header.Destination
                if dest == "" {
                        continue
                }

                if dest == myAddr {
                        _ = n.conf.MessageRegistry.ProcessPacket(pkt) 
						// in this HW0, I ignore handler error (need to look at it later !)
                        continue
                }

                pkt.Header.RelayedBy = myAddr
                if next := nextHopFor(n, dest); next != "" {
                        _ = n.conf.Socket.Send(next, pkt, sendTimeout) 
                }
        }
}

func (n *node) Stop() error {
        vStop, ok := peerStops.Load(n)
        if !ok {
                return nil
        }
        stop, ok := vStop.(chan struct{})
        if !ok {
                return xerrors.Errorf("Stop: peerStops type assertion failed")
        }

        rs := getRunState(n)
        rs.mu.Lock()
        if !rs.running {
                rs.mu.Unlock()
                return nil
        }
        rs.running = false
        rs.mu.Unlock()

        // i need to signal goroutine to exit
        close(stop)
        peerStops.Delete(n)

        if vDone, ok := peerDones.Load(n); ok {
                done, ok := vDone.(chan struct{})
                if ok {
                        <-done
                        peerDones.Delete(n)
                } else {
                        return xerrors.Errorf("Stop: peerDones type assertion failed")
                }
        }


        return nil
}

// ---------- ChatMessage callback ----------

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

// ---------- RumorsMessage callback ----------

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

// --- helpers to keep execRumorsMessage small ---

// processRumors handles each rumor (expected check, status/route update, local processing/store).
// It returns true if at least one rumor was expected and processed.
func (n *node) processRumors(rumorsMsg *types.RumorsMessage, pkt transport.Packet) bool {
	anyExpected := false

	for _, rumor := range rumorsMsg.Rumors {
		if !isExpectedRumor(n, rumor.Origin, rumor.Sequence) {
			continue
		}
		anyExpected = true

		// Routing update (Task 6) for NEW rumor only.
		relay := pkt.Header.RelayedBy
		if relay == "" {
			relay = pkt.Header.Source
		}
		if rumor.Origin != "" && relay != "" {
			n.SetRoutingEntry(rumor.Origin, relay)
		}

		// Update local status & process embedded message.
		updateStatus(n, rumor.Origin, rumor.Sequence)

		if rumor.Msg != nil {
			newPkt := transport.Packet{
				Header: pkt.Header,
				Msg:    rumor.Msg,
			}
			_ = n.conf.MessageRegistry.ProcessPacket(newPkt)

			// Store for anti-entropy catch-up.
			putRumor(n, rumor.Origin, rumor.Sequence, rumor.Msg)
		}
	}

	return anyExpected
}

func (n *node) sendAckToSource(pkt transport.Packet) error {
	my := n.conf.Socket.GetAddress()
	if my == "" || pkt.Header == nil || pkt.Header.Source == "" {
		return nil
	}

	ackMsg := types.AckMessage{
		AckedPacketID: pkt.Header.PacketID,
		Status:        getStatus(n),
	}
	transpMsg, err := n.conf.MessageRegistry.MarshalMessage(&ackMsg)
	if err != nil {
		return xerrors.Errorf("rumors callback: failed to marshal ack: %v", err)
	}

	h := transport.Header{
		PacketID:    xid.New().String(),
		Timestamp:   time.Now().UnixNano(),
		Source:      my,
		RelayedBy:   my,
		Destination: pkt.Header.Source,
	}
	ackPkt := transport.Packet{Header: &h, Msg: &transpMsg}

	if err := n.conf.Socket.Send(pkt.Header.Source, ackPkt, sendTimeout); err != nil {
		return xerrors.Errorf("rumors callback: failed to send ack: %v", err)
	}
	return nil
}

func (n *node) forwardRumorsToRandomNeighbor(rumors types.RumorsMessage, exclude string) {
	my := n.conf.Socket.GetAddress()
	if my == "" {
		return
	}

	dst := n.randomNeighborExcept(exclude)
	if dst == "" {
		return
	}

	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&rumors)
	if err != nil {
		plog.Warn().Msgf("forward: marshal rumors failed: %v", err)
		return
	}

	h := transport.NewHeader(my, my, dst)
	pkt := transport.Packet{Header: &h, Msg: &tmsg}
	if err := n.conf.Socket.Send(dst, pkt, sendTimeout); err != nil {
		plog.Warn().Msgf("forward: send to %s failed: %v", dst, err)
	}
}


// ---------- StatusMessage callback (Task 4) ----------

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

// ---------- AckMessage callback (Task 4) ----------
//
// We use the embedded StatusMessage to drive sync as well.
func (n *node) execAckMessage(m types.Message, pkt transport.Packet) error {
	am, ok := m.(*types.AckMessage)
	if !ok {
		return xerrors.Errorf("ack callback: wrong type: %T", m)
	}

	// DSDV route refresh
	if pkt.Header != nil {
		relay := pkt.Header.RelayedBy
		if relay == "" {
			relay = pkt.Header.Source
		}
		if pkt.Header.Source != "" && relay != "" {
			n.SetRoutingEntry(pkt.Header.Source, relay)
		}
	}

	// 1) Stop waiting for this ack (Task 5)
	if am.AckedPacketID != "" {
		stopAckWait(n, am.AckedPacketID)
	}

	// 2) Process the embedded Status via registry.ProcessPacket (Task 5)
	my := n.conf.Socket.GetAddress()
	if my == "" {
    	statusCopy := am.Status
    	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&statusCopy)
    	if err == nil {
    	    // reflect the *remote* as the sender of this status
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
	// Marshal the status as a message and run through the registry
	statusCopy := am.Status
	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&statusCopy)
	if err == nil {
		h := transport.NewHeader(my, my, my)
		pp := transport.Packet{Header: &h, Msg: &tmsg}
		_ = n.conf.MessageRegistry.ProcessPacket(pp)
	}

	return nil
}


// ---------- EmptyMessage callback (Task 3 helper) ----------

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

// ---------- PrivateMessage callback (Task 8) ----------

func (n *node) execPrivateMessage(m types.Message, pkt transport.Packet) error {
	pm, ok := m.(*types.PrivateMessage)
	if !ok {
		return xerrors.Errorf("private callback: wrong type: %T", m)
	}
	my := n.conf.Socket.GetAddress()
	if my == "" {
		return nil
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


// Unicast implements peer.Messaging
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

// Broadcast implements peer.Messaging  (Task 1 + Task 5)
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

// AddPeer implements peer.Messaging
func (n *node) AddPeer(addr ...string) {
        if len(addr) == 0 {
                return
        }
        rs := getRouteState(n)

        my := ""
        if n.conf.Socket != nil {
                my = n.conf.Socket.GetAddress()
        }

        rs.mu.Lock()
        defer rs.mu.Unlock()

        if my != "" {
                rs.rt[my] = my
        }
        for _, a := range addr {
                if a == "" || a == my {
                        continue
                }
                if current, exists := rs.rt[a]; !exists || current == "" {
                        rs.rt[a] = a
                }
        }
}

// GetRoutingTable implements peer.Messaging
func (n *node) GetRoutingTable() peer.RoutingTable {
        rs := getRouteState(n)
        rs.mu.RLock()
        defer rs.mu.RUnlock()

        out := make(peer.RoutingTable, len(rs.rt))
        for k, v := range rs.rt {
                out[k] = v
        }
        return out
}

// SetRoutingEntry implements peer.Messaging
func (n *node) SetRoutingEntry(origin, relayAddr string) {
        if origin == "" {
                return
        }
        rs := getRouteState(n)

        my := ""
        if n.conf.Socket != nil {
                my = n.conf.Socket.GetAddress()
        }

        rs.mu.Lock()
        defer rs.mu.Unlock()

        if relayAddr == "" {
                delete(rs.rt, origin)
        } else {
                rs.rt[origin] = relayAddr
        }
        if my != "" {
                rs.rt[my] = my
        }
}

// processStatusFrom compares the remote status with ours and performs:
// - Case 1: they are ahead somewhere -> send our status back (pull)
// - Case 2: we are ahead -> send them missing rumors (push, per origin, increasing seq)
// - Case 3: both directions -> do both
// - Case 4: equal -> ContinueMongering with probability p to a random neighbor != sender
func (n *node) processStatusFrom(sender string, remote types.StatusMessage) {
	my := n.conf.Socket.GetAddress()
	if my == "" {
		return
	}

	weAhead, theyAhead := n.compareViews(remote)
    local := getStatus(n)  
	switch {
	case weAhead && theyAhead:
		// Case 3: both have new messages
		n.sendStatusBack(sender)                 // tell them what we have
		n.sendMissingRumorsTo(sender, remote,local)   // push what they miss
	case weAhead && !theyAhead:
		// Case 2: we have rumors they don't
		n.sendMissingRumorsTo(sender, remote, local) 
	case !weAhead && theyAhead:
		// Case 1: they have rumors we don't
		n.sendStatusBack(sender)
	default:
		// Case 4: equal views -> maybe continue-monger
		n.maybeContinueMongering(sender)
	}
}

func (n *node) compareViews(remote types.StatusMessage) (weAhead, theyAhead bool) {
	local := getStatus(n)

	// check if we have higher seq for any origin (weAhead)
	for origin, lseq := range local {
		if rseq, ok := remote[origin]; !ok || lseq > rseq {
			weAhead = true
			break
		}
	}

	// check if they have higher seq for any origin (theyAhead)
	if !theyAhead {
		for origin, rseq := range remote {
			if lseq, ok := local[origin]; !ok || rseq > lseq {
				theyAhead = true
				break
			}
		}
	}

	return weAhead, theyAhead
}

func (n *node) sendStatusBack(dst string) {
	my := n.conf.Socket.GetAddress()
	if my == "" || dst == "" {
		return
	}
	status := getStatus(n)

	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&status)
	if err != nil {
		plog.Warn().Msgf("status-back: marshal failed: %v", err)
		return
	}

	h := transport.NewHeader(my, my, dst)
	p := transport.Packet{Header: &h, Msg: &tmsg}
	_ = n.conf.Socket.Send(dst, p, sendTimeout)
}

func (n *node) maybeContinueMongering(sender string) {
	if n.conf.ContinueMongering <= 0 {
		return
	}
	if rand.Float64() > n.conf.ContinueMongering {
		return
	}
	peer := n.randomNeighborExcept(sender)
	if peer == "" {
		return
	}
	n.sendStatusBack(peer)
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

func (n *node) sendMissingRumorsTo(dest string, local, remote types.StatusMessage) {
	if dest == "" {
		return
	}
	my := n.conf.Socket.GetAddress()
	if my == "" {
		return
	}

	// Push missing rumors per origin, in increasing sequence, each in a single RumorsMessage
	for origin, myLast := range local {
		theirLast := remote[origin]
		if myLast <= theirLast {
			continue
		}

		var toSend []types.Rumor
		for s := theirLast + 1; s <= myLast; s++ {
			if inner, ok := getRumor(n, origin, s); ok && inner != nil {
				toSend = append(toSend, types.Rumor{
					Origin:   origin,
					Sequence: s,
					Msg:      inner,
				})
			}
		}
		if len(toSend) == 0 {
			continue
		}

		rm := types.RumorsMessage{Rumors: toSend}
		tmsg, err := n.conf.MessageRegistry.MarshalMessage(&rm)
		if err != nil {
			plog.Warn().Msgf("sendMissingRumorsTo: marshal failed: %v", err)
			continue
		}

		hdr := transport.NewHeader(my, my, dest)
		pkt := transport.Packet{Header: &hdr, Msg: &tmsg}
		// direct send to dest (no routing per spec)
		_ = n.conf.Socket.Send(dest, pkt, sendTimeout)
	}
}

// pick a random neighbor (rt[addr]==addr) excluding 'exclude'
func (n *node) randomNeighborExcept(exclude string) string {
	my := ""
	if n.conf.Socket != nil {
		my = n.conf.Socket.GetAddress()
	}
	rs := getRouteState(n)
	rs.mu.RLock()
	defer rs.mu.RUnlock()

	var nbrs []string
	for origin, relay := range rs.rt {
		if origin == relay && origin != my && origin != exclude {
			nbrs = append(nbrs, origin)
		}
	}
	if len(nbrs) == 0 {
		return ""
	}
	return nbrs[rand.Intn(len(nbrs))]
}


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

// manageRumorAckAndRetries waits for an ACK and, on timeout, resends to a different neighbor.
// It performs the FIRST send as well (to avoid duplicate sends from Broadcast).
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
