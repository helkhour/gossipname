package impl

import (
	"math/rand"
	"regexp"
	"strings"
	"time"

	"github.com/rs/xid"
	"golang.org/x/xerrors"
	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"

	"sort"
)

// --------------------------- Public APIs ---------------------------

// SearchAll returns all matching filenames (local + remote replies).
// It uses a single RequestID, splits 'budget' evenly among neighbors, waits 'timeout', merges results.
func (n *node) SearchAll(pattern regexp.Regexp, budget uint, timeout time.Duration) ([]string, error) {
	if n == nil || n.conf.Socket == nil || n.conf.MessageRegistry == nil || n.conf.Storage == nil {
		return nil, xerrors.Errorf("searchAll: invalid configuration")
	}
	// 0) Prepare waiter (single RequestID for this search)
	reqID := xid.New().String()
	w := registerSearchWait(n, reqID)
	defer stopSearchWait(n, reqID)

	// 1) Send SearchRequest to neighbors according to budget split
	n.sendInitialSearch(pattern.String(), budget, reqID)

	// 2) Collect replies for full timeout
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()

	found := make(map[string]struct{}) // unique names from replies
loop:
	for {
		select {
		case rep := <-w.ch:
			for _, fi := range rep.Responses {
				if fi.Name != "" {
					found[fi.Name] = struct{}{}
				}
			}
		case <-deadline.C:
			break loop
		}
	}

	// 3) Merge with local matches (only names whose metafile exists locally)
	for _, name := range n.localMatchingNamesWithMetafile(&pattern) {
		found[name] = struct{}{}
	}

	// 4) Return unique names
	out := make([]string, 0, len(found))
	for name := range found {
		out = append(out, name)
	}
	sort.Strings(out) // Sort to match potential test expectations
	return out, nil
}

// SearchFirst returns the first filename for which some peer fully knows the file.
// First check locally; else perform expanding-ring {B,F,R,T}.
func (n *node) SearchFirst(pattern regexp.Regexp, conf peer.ExpandingRing) (string, error) {
	if n == nil || n.conf.Socket == nil || n.conf.MessageRegistry == nil || n.conf.Storage == nil {
		return "", xerrors.Errorf("searchFirst: invalid configuration")
	}

	// 0) Local full-match check
	if name, ok := n.localFullMatch(&pattern); ok {
		return name, nil
	}

	// 1) Expanding-ring: try R times, budgets B, B*F, ...
	budget := conf.Initial
	for try := 0; try < int(conf.Retry); try++ {
		reqID := xid.New().String()
		w := registerSearchWait(n, reqID)

		// send one wave at current budget
		n.sendInitialSearch(pattern.String(), budget, reqID)

		// wait up to T for a full match in any reply
		fullTimer := time.NewTimer(conf.Timeout)
		found := ""
	WAIT:
		for {
			select {
			case rep := <-w.ch:
				name := firstFullMatchFromReply(rep)
				if name != "" {
					found = name
					break WAIT
				}
			case <-fullTimer.C:
				break WAIT
			}
		}
		fullTimer.Stop()
		stopSearchWait(n, reqID)

		if found != "" {
			return found, nil
		}
		// else: expand the ring
		if conf.Factor < 1 {
			conf.Factor = 1
		}
		budget = uint(float64(budget) * float64(conf.Factor))
		if budget == 0 {
			budget = 1
		}
	}
	return "", nil // ✅ no error if no full match found
}

// --------------------------- Helpers used by both ---------------------------

// sendInitialSearch builds a SearchRequestMessage with the given RequestID and splits budget across neighbors.
func (n *node) sendInitialSearch(pattern string, budget uint, reqID string) {
	my := n.conf.Socket.GetAddress()
	if my == "" { return }

	nbrs := n.neighborsExcept("") // all neighbors
	if len(nbrs) == 0 || budget == 0 {
		return
	}

	// Shuffle neighbors for random allocation
	rand.Shuffle(len(nbrs), func(i, j int) { nbrs[i], nbrs[j] = nbrs[j], nbrs[i] })

	// Build the base request (RequestID shared across all sends)
	base := types.SearchRequestMessage{
		RequestID: reqID,
		Origin:    my,
		Pattern:   pattern,
		Budget:    0, // filled per-dest below
	}

	if budget < uint(len(nbrs)) {
		// send to random subset (size = budget), each with budget 1
		nbrs = nbrs[:budget]
		for _, nb := range nbrs {
			srq := base
			srq.Budget = 1
			n.sendSearchReqTo(nb, srq)
		}
		return
	}

	// Even split across all neighbors (±1 remainder)
	q := int(budget) / len(nbrs)
	r := int(budget) % len(nbrs)
	for i, nb := range nbrs {
		b := q
		if i < r {
			b++
		}
		if b <= 0 { continue }
		srq := base
		srq.Budget = uint(b)
		n.sendSearchReqTo(nb, srq)
	}
}

// neighborsExcept returns direct neighbors (origin==relay) excluding 'exclude' and ourselves.
func (n *node) neighborsExcept(exclude string) []string {
    my := ""
    if n.conf.Socket != nil { my = n.conf.Socket.GetAddress() }

    rs := getRouteState(n)
    rs.mu.RLock()
    defer rs.mu.RUnlock()

    // direct neighbor iff nextHop == neighbor address itself
    var out []string
    for origin, nextHop := range rs.rt {
        if origin == nextHop && origin != my && origin != exclude {
            out = append(out, origin)
        }
    }
    return out
}


// sendSearchReqTo marshals and sends a SearchRequest to a neighbor directly.
func (n *node) sendSearchReqTo(dst string, srq types.SearchRequestMessage) {
    my := n.conf.Socket.GetAddress()
    if my == "" || dst == "" { return }

    tmsg, err := n.conf.MessageRegistry.MarshalMessage(&srq)
    if err != nil { return }

    hdr := transport.NewHeader(my, my, dst) // Source=my, RelayedBy=my, Destination=dst
    pkt := transport.Packet{Header: &hdr, Msg: &tmsg}
    _ = n.conf.Socket.Send(dst, pkt, sendTimeout)
}


// localMatchingNamesWithMetafile lists local names that match and whose metafile exists locally.
func (n *node) localMatchingNamesWithMetafile(re *regexp.Regexp) []string {
	ns := n.conf.Storage.GetNamingStore()
	blob := n.conf.Storage.GetDataBlobStore()
	if ns == nil || blob == nil {
		return nil
	}

	var res []string
	ns.ForEach(func(name string, val []byte) bool {
		if !re.MatchString(name) {
			return true
		}
		if val == nil || len(val) == 0 {
			return true
		}
		if meta := blob.Get(string(val)); meta != nil {
			res = append(res, name)
		}
		return true
	})
	return res
}

// localFullMatch returns the first local filename that matches and has all chunks present.
func (n *node) localFullMatch(re *regexp.Regexp) (string, bool) {
	ns := n.conf.Storage.GetNamingStore()
	blob := n.conf.Storage.GetDataBlobStore()
	if ns == nil || blob == nil {
		return "", false
	}

	var found string
	ns.ForEach(func(name string, val []byte) bool {
		if found != "" { return false }
		if !re.MatchString(name) || len(val) == 0 { return true }
		
		meta := blob.Get(string(val))

		if meta == nil { return true }
		chunkKeys := strings.Split(string(meta), peer.MetafileSep)
		for _, ck := range chunkKeys {
			if ck == "" { continue }
			if blob.Get(ck) == nil {
				return true // missing chunk → not full locally
			}
		}
		found = name
		return false
	})
	return found, found != ""
}

// searchReply must match your waiter payload type.
// It should contain Responses []types.FileInfo
func firstFullMatchFromReply(rep searchReply) string {
    for _, fi := range rep.Responses {
        if fi.Name == "" || fi.Metahash == "" || len(fi.Chunks) == 0 { continue }
        full := true
        for _, c := range fi.Chunks {
            if len(c) == 0 { full = false; break } // nil/empty => missing
        }
        if full { return fi.Name }
    }
    return ""
}