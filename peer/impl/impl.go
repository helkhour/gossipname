package impl

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"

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
	})

	go n.recvLoop(stop, done)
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
			_ = n.conf.MessageRegistry.ProcessPacket(pkt) // in this HW0, I ignore handler error (need to look at it later !)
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

