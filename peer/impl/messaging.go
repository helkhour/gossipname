
// AI-assited for HW3 debugging and commenting

package impl

import (
        "math/rand"

        "golang.org/x/xerrors"
        "go.dedis.ch/cs438/transport"
        "go.dedis.ch/cs438/types"
)


func (n *node) Unicast(dest string, msg transport.Message) error {
        if dest == "" { return xerrors.Errorf("unicast: empty destination") }
        if n.conf.Socket == nil {  return xerrors.Errorf("unicast: nil socket")}

        my := n.conf.Socket.GetAddress()
        if my == "" { return xerrors.Errorf("unicast: empty local address")}

        next := nextHopFor(n, dest)
        if next == "" { return xerrors.Errorf("unicast: no route to destination ")}

        hdr := transport.NewHeader(my, my, dest)
        pkt := transport.Packet{Header: &hdr, Msg: &msg}

        if err := n.conf.Socket.Send(next, pkt, sendTimeout); err != nil {
                return xerrors.Errorf("unicast: send via  socket failed")
        }
        return nil
}

func (n *node) Broadcast(msg transport.Message) error {
	if n.conf.Socket == nil { return xerrors.Errorf("broadcast: nil socket") }
	if n.conf.MessageRegistry == nil { return xerrors.Errorf("broadcast: nil message registry") }

	my := n.conf.Socket.GetAddress()
	if my == "" { return xerrors.Errorf("broadcast: empty local address") }

	rs := getRouteState(n)
	rs.mu.RLock()
	var neighbors []string
	for origin, relay := range rs.rt {
		if origin == relay && origin != my {
			neighbors = append(neighbors, origin)
		}
	}
	rs.mu.RUnlock()

	seq := nextSequence(n)
	updateStatus(n, my, seq)

	rumor := types.Rumor{Origin: my, Sequence: seq, Msg: &msg}

	putRumor(n, my, seq, &msg)
	
	updateStatus(n, my, seq)
	
        rumorsMsg := types.RumorsMessage{Rumors: []types.Rumor{rumor}}

        if len(neighbors) > 0 {
                first := neighbors[rand.Intn(len(neighbors))]
                aw, pktID := sendRumorPacket(n, my, rumorsMsg, first)
                go n.manageRumorAckAndRetries(rumorsMsg, first, aw, pktID)
        }

	// Process embedded message locally
	header := transport.NewHeader(my, my, my)
	localPkt := transport.Packet{Header: &header, Msg: &msg}
	if err := n.conf.MessageRegistry.ProcessPacket(localPkt); err != nil {
		return xerrors.Errorf("broadcast: local processing failed: %v", err)
	}

	return nil
}
