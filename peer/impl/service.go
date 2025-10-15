package impl

import (
	"errors"
	"golang.org/x/xerrors"
	"go.dedis.ch/cs438/transport"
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
