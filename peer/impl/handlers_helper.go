// handlers_helper.go
//
// This file implements the gossip protocol mechanics used by the handlers:
// - Processing rumors and updating local state
// - Sending acknowledgements
// - Forwarding rumors to random neighbors
// - Reconciling status views (anti-entropy, missing rumors, continue-mongering)
// - Random neighbor selection
//
// These functions are the "protocol engine" behind the lightweight handlers.

// AI-assited for HW3 debugging and commenting

package impl

import (
	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"
	"golang.org/x/xerrors"
		
	"math/rand"
	"regexp"
	"strings"
	"time"

	"github.com/rs/xid"
)

func (n *node) processRumors(rumorsMsg *types.RumorsMessage, pkt transport.Packet) bool {
	anyExpected := false

	for _, rumor := range rumorsMsg.Rumors {
		if !isExpectedRumor(n, rumor.Origin, rumor.Sequence) {
			continue
		}
		anyExpected = true

		// Routing update for NEW rumor only.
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
			var innerHeader *transport.Header
			if pkt.Header != nil {
				h := *pkt.Header
				if rumor.Origin != "" {
					h.Source = rumor.Origin
				}
				innerHeader = &h
			}
			newPkt := transport.Packet{Header: innerHeader, Msg: rumor.Msg}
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
		return xerrors.Errorf("rumors callback: failed to marshal ack")
	}

	h := transport.Header{
		PacketID:    xid.New().String(),
		Timestamp:   time.Now().UnixNano(),
		Source:      my,
		RelayedBy:   my,
		Destination: pkt.Header.Source,
	}
	ackPkt := transport.Packet{Header: &h, Msg: &transpMsg}

        go func(dst string, pkt transport.Packet) {
                if err := n.conf.Socket.Send(dst, pkt, sendTimeout); err != nil {
                        plog.Warn().Msgf("rumors callback: failed to send ack: %v", err)
                }
        }(pkt.Header.Source, ackPkt)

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
	plog.Info().Msgf("%s: sending rumor to %s", n.conf.Socket.GetAddress(), dst)
	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&rumors)
	if err != nil {
		plog.Warn().Msgf("forward: marshal rumors failed")
		return
	}

	h := transport.NewHeader(my, my, dst)
	pkt := transport.Packet{Header: &h, Msg: &tmsg}
	if err := n.conf.Socket.Send(dst, pkt, sendTimeout); err != nil {
		plog.Warn().Msgf("forward: send to %s failed: %v", dst, err)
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
		n.sendStatusBack(sender)                     // tell them what we have
		n.sendMissingRumorsTo(sender, local, remote) // push what they miss
	case weAhead && !theyAhead:
		// Case 2: we have rumors they don't
		n.sendMissingRumorsTo(sender, local, remote)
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
		start, ok := n.nextMissingSeq(dest, origin, remote[origin], myLast)
		if !ok {
			continue
		}
		rumors := n.buildRumorBatch(origin, start, myLast)
		if len(rumors) == 0 {
			continue
		}
		if n.sendRumorBatch(my, dest, rumors) == nil {
			markMissingSent(n, dest, origin, myLast)
		}
	}
}

func (n *node) nextMissingSeq(dest, origin string, theirLast, myLast uint) (uint, bool) {
	if myLast <= theirLast {
		return 0, false
	}
	start := theirLast + 1
	if prev, ok := lastMissingSent(n, dest, origin); ok {
		grace := n.conf.AckTimeout
		if grace <= 0 {
			grace = time.Second
		}
		if prev.seq >= start && time.Since(prev.ts) < grace {
			start = prev.seq + 1
		}
	}
	if start > myLast {
		return 0, false
	}
	return start, true
}

func (n *node) buildRumorBatch(origin string, start, end uint) []types.Rumor {
	var out []types.Rumor
	for seq := start; seq <= end; seq++ {
		inner, ok := getRumor(n, origin, seq)
		if !ok || inner == nil {
			continue
		}
		out = append(out, types.Rumor{
					Origin:   origin,
			Sequence: seq,
					Msg:      inner,
				})
			}
	return out
		}

func (n *node) sendRumorBatch(my, dest string, rumors []types.Rumor) error {
	rm := types.RumorsMessage{Rumors: rumors}
		tmsg, err := n.conf.MessageRegistry.MarshalMessage(&rm)
		if err != nil {
			plog.Warn().Msgf("sendMissingRumorsTo: marshal failed: %v", err)
		return err
		}
		hdr := transport.NewHeader(my, my, dest)
		pkt := transport.Packet{Header: &hdr, Msg: &tmsg}
	return n.conf.Socket.Send(dest, pkt, sendTimeout)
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

	count := 0
	var pick string
	for origin, relay := range rs.rt {
		if origin != relay || origin == my || origin == exclude {
			continue
		}
		count++
		if rand.Intn(count) == 0 {
			pick = origin
		}
	}
	return pick
}

// --- Search helpers ---

// searchLocalMatches returns FileInfo for names matching re AND whose metafile exists locally.
// For each file, Chunks marks which chunks are present locally (non-nil) vs missing (nil).
func (n *node) searchLocalMatches(re *regexp.Regexp) []types.FileInfo {
    if n.conf.Storage == nil {
        return nil
    }
    ns := n.conf.Storage.GetNamingStore()
    blob := n.conf.Storage.GetDataBlobStore()
    if ns == nil || blob == nil {
        return nil
    }

    var out []types.FileInfo
    ns.ForEach(func(name string, v []byte) bool {
        if !re.MatchString(name) || len(v) == 0 {
            return true
        }
        metahash := string(v)
        meta := blob.Get(metahash)
        if meta == nil {
            return true // only include if metafile is local
        }

        // Build chunk presence vector
        var chunks [][]byte
        parts := strings.Split(string(meta), peer.MetafileSep)
        for _, ck := range parts {
			if ck == "" {
				continue
			}
            if blob.Get(ck) != nil {
                chunks = append(chunks, []byte(ck)) // present
            } else {
				chunks = append(chunks, nil) // missing
            }
        }

        out = append(out, types.FileInfo{
            Name:     name,
            Metahash: metahash,
            Chunks:   chunks,
        })
        return true
    })
    return out
}

// forwardSearchRequest splits 'budget' across neighbors except 'sender' and forwards the request.
func (n *node) forwardSearchRequest(srq types.SearchRequestMessage, sender string, budget int) {
	if budget <= 0 {
		return
	}

    nbrs := n.neighborsExcept(sender) // MUST be direct neighbors only (not learned routes)
	if len(nbrs) == 0 {
		return
	}

    // Shuffle for random split order
    rand.Shuffle(len(nbrs), func(i, j int) { nbrs[i], nbrs[j] = nbrs[j], nbrs[i] })

    if budget < len(nbrs) {
        // send to a random subset of size 'budget', each with budget=1
        nbrs = nbrs[:budget]
        for _, nb := range nbrs {
            srq2 := srq
            srq2.Budget = 1
			n.sendSearchReqTo(nb, srq2) // no extra decrement here
        }
        return
    }

    // Even split with ±1 on the first 'r' neighbors
    q := budget / len(nbrs)
    r := budget % len(nbrs)
    for i, nb := range nbrs {
        b := q
		if i < r {
			b++
		}
		if b <= 0 {
			continue
		}
        srq2 := srq
		srq2.Budget = uint(b) // DO NOT decrement here; the RECEIVER will consume 1
        n.sendSearchReqTo(nb, srq2)
    }
}
