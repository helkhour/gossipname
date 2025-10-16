package impl

import (
	"math/rand"
	"regexp"
	"sort"
	"time"

	"github.com/rs/xid"
	"golang.org/x/xerrors"
	"go.dedis.ch/cs438/types"
)

// SearchAll returns all matching names locally plus any received via replies within timeout.
// It splits budget evenly across neighbors and waits asynchronously for replies.
func (n *node) SearchAll(reg regexp.Regexp, budget uint, timeout time.Duration) ([]string, error) {
	if n == nil || n.conf.Socket == nil || n.conf.MessageRegistry == nil {
		return nil, xerrors.Errorf("search-all: nil configuration")
	}

	my := n.conf.Socket.GetAddress()
	if my == "" {
		return nil, xerrors.Errorf("search-all: empty local address")
	}

	// Generate request ID and register waiter
	reqID := xid.New().String()
	w := registerSearchWait(n, reqID)
	defer stopSearchWait(n, reqID)

	// Compute neighbors
	rs := getRouteState(n)
	rs.mu.RLock()
	var nbrs []string
	for origin, relay := range rs.rt {
		if origin == relay && origin != my {
			nbrs = append(nbrs, origin)
		}
	}
	rs.mu.RUnlock()

	if len(nbrs) == 0 {
		return n.localNameMatches(reg), nil
	}

	// Budget split
	rand.Shuffle(len(nbrs), func(i, j int) { nbrs[i], nbrs[j] = nbrs[j], nbrs[i] })
	k := int(budget)
	if k > len(nbrs) {
		k = len(nbrs)
	}
	recips := nbrs[:k]

	base := int(budget) / k
	rem := int(budget) % k
	buds := make([]uint, k)
	for i := 0; i < k; i++ {
		buds[i] = uint(base)
	}
	perm := rand.Perm(k)
	for i := 0; i < rem; i++ {
		buds[perm[i]]++
	}

	// Send SearchRequestMessage to each recipient
	pattern := reg.String()
	for i, dst := range recips {
		if buds[i] == 0 {
			continue
		}
		req := types.SearchRequestMessage{
			RequestID: reqID,
			Origin:    my,
			Pattern:   pattern,
			Budget:    buds[i],
		}
		tmsg, err := n.conf.MessageRegistry.MarshalMessage(&req)
		if err != nil {
			return nil, xerrors.Errorf("search-all: marshal request failed: %v", err)
		}
		if err := n.Unicast(dst, tmsg); err != nil {
			plog.Warn().Msgf("search-all: send to %s failed: %v", dst, err)
		}
	}

	// Collect replies for timeout
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()

	seen := make(map[string]struct{})
	for _, name := range n.localNameMatches(reg) {
		seen[name] = struct{}{}
	}

	for {
		select {
		case sr, ok := <-w.ch:
			if !ok {
				goto out
			}
			for _, fi := range sr.Files {
				if fi.Name != "" && reg.MatchString(fi.Name) {
					seen[fi.Name] = struct{}{}
				}
			}
		case <-deadline.C:
			goto out
		}
	}

out:
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// localNameMatches scans local naming store for keys matching the regexp.
func (n *node) localNameMatches(re regexp.Regexp) []string {
	var out []string
	if n == nil || n.conf.Storage == nil {
		return out
	}
	ns := n.conf.Storage.GetNamingStore()
	if ns == nil {
		return out
	}

	// Optional: listing support (if the store implements Keys()).
	type keyLister interface{ Keys() []string }
	if l, ok := any(ns).(keyLister); ok {
		for _, name := range l.Keys() {
			if re.MatchString(name) && ns.Get(name) != nil {
				out = append(out, name)
			}
		}
	}
	return out
}
