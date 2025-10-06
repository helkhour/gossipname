package impl

import (
	"sync"
	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"
)

// sync.Map-backed registries
var (
	peerStops  sync.Map // map[*node]chan struct{}
	peerDones  sync.Map // map[*node]chan struct{}
	peerRun    sync.Map // map[*node]*runState
	peerOnce   sync.Map // map[*node]*sync.Once
	peerRoutes sync.Map // map[*node]*routeState
	peerSeqs   sync.Map // map[*node]*seqState
	peerStatus sync.Map // map[*node]*statusState
	peerStore  sync.Map // map[*node]*storeState
	peerAcks   sync.Map // map[*node]*ackState
)

type runState struct{ mu sync.Mutex; running bool }
type routeState struct{ mu sync.RWMutex; rt peer.RoutingTable }
type seqState struct{ mu sync.Mutex; seq uint }
type statusState struct{ mu sync.Mutex; status types.StatusMessage }
type storeState struct{ mu sync.Mutex; store map[string]map[uint]*transport.Message }
type ackWait struct{ stop chan struct{} }
type ackState struct{ mu sync.Mutex; waits map[string]*ackWait }

// getters & small helpersnextHopFor,
// getSeqState/nextSequence, getStatusState/updateStatus/getStatus/getLastSequence,
// isExpectedRumor, getStore/putRumor/getRumor, getAckState/registerAckWait/stopAckWait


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

func getLastSequence(n *node, origin string) uint {
        st := getStatusState(n)
        st.mu.Lock()
        defer st.mu.Unlock()
        return st.status[origin]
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

func nextHopFor(n *node, dest string) string {
        rs := getRouteState(n)
        rs.mu.RLock()
        defer rs.mu.RUnlock()
        return rs.rt[dest]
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