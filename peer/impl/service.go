package impl

import (
	"errors"
	"fmt"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"
	"golang.org/x/xerrors"
	"time"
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
		n.registerCallbacks()
	})

	go n.recvLoop(stop, done)

	if n.conf.AntiEntropyInterval > 0 {
		go n.antiEntropyLoop(stop, n.conf.AntiEntropyInterval)
	}

	if n.conf.HeartbeatInterval > 0 {

		go n.sendHeartbeatOnce()
		go n.heartbeatLoop(stop, n.conf.HeartbeatInterval)
	}
	n.StartDNS(":5353")

	go n.miningLoop(stop, 5*time.Second)

	// Request blockchain from neighbors if we only have genesis block
	go n.syncBlockchainOnStart(stop)

	return nil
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

// syncBlockchainOnStart requests the blockchain from neighbors if we only have genesis
func (n *node) syncBlockchainOnStart(stop <-chan struct{}) {
	// Wait a bit for routing to stabilize and for all nodes to register their callbacks
	// This prevents "message not registered" errors when messages arrive before callbacks are set up
	select {
	case <-time.After(2 * time.Second):
		// Continue after delay
	case <-stop:
		return // Exit early if node is stopping
	}

	bc := n.GetBlockchain()
	if bc == nil {
		return
	}

	// Only sync if we only have genesis block
	if bc.Length() > 1 {
		return // Already have blocks beyond genesis
	}

	// Get neighbors
	neighbors := n.getNeighbors()
	if len(neighbors) == 0 {
		plog.Debug().Msg("no neighbors to sync blockchain from")
		return
	}

	// Request chain from a random neighbor
	reqID := fmt.Sprintf("chain-req-%d", time.Now().UnixNano())
	request := &types.ChainRequestMsg{RequestID: reqID}

	msg, err := n.conf.MessageRegistry.MarshalMessage(request)
	if err != nil {
		plog.Warn().Err(err).Msg("failed to marshal chain request")
		return
	}

	// Register that we're waiting for this response
	cs := getChainSyncState(n)
	cs.mu.Lock()
	doneCh := make(chan struct{})
	cs.pendingRequests[reqID] = &chainSyncRequest{
		originalLength: bc.Length(),
		done:           doneCh,
	}
	cs.mu.Unlock()

	// Send request to first neighbor
	err = n.Unicast(neighbors[0], msg)
	if err != nil {
		plog.Warn().Err(err).Msg("failed to send chain request")
		cs.mu.Lock()
		delete(cs.pendingRequests, reqID)
		cs.mu.Unlock()
		return
	}

	// Wait for response with timeout
	// Use the local doneCh variable to avoid data race when accessing the map
	select {
	case <-doneCh:
		plog.Info().Msg("blockchain synchronized successfully")
	case <-time.After(5 * time.Second):
		plog.Warn().Msg("timeout waiting for chain response")
		cs.mu.Lock()
		delete(cs.pendingRequests, reqID)
		cs.mu.Unlock()
	case <-stop:
		return
	}
}

// getNeighbors returns a list of neighbor addresses
func (n *node) getNeighbors() []string {
	rs := getRouteState(n)
	rs.mu.RLock()
	defer rs.mu.RUnlock()

	my := ""
	if n.conf.Socket != nil {
		my = n.conf.Socket.GetAddress()
	}

	var neighbors []string
	for origin, nextHop := range rs.rt {
		// Direct neighbor if nextHop == origin and it's not ourselves
		if origin == nextHop && origin != my && origin != "" {
			neighbors = append(neighbors, origin)
		}
	}

	return neighbors
}
