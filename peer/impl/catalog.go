package impl

import (
    "go.dedis.ch/cs438/peer"
	"golang.org/x/xerrors"
	"math/rand"
)


// UpdateCatalog implements peer.DataSharing.
func (n *node) UpdateCatalog(key string, addr string) {
    if key == "" || addr == "" || n == nil || n.conf.Socket == nil { return  }
    my := n.conf.Socket.GetAddress()
    if my == "" || addr == my { return }

    cs := getCatalogState(n)

    cs.mu.Lock()
    defer cs.mu.Unlock()

    set, ok := cs.cat[key]
    if !ok {
        set = make(map[string]struct{})
        cs.cat[key] = set
    }
    set[addr] = struct{}{}
}

// GetCatalog implements peer.DataSharing.
// It returns a deep copy of the local catalog.
func (n *node) GetCatalog() peer.Catalog {
	cs := getCatalogState(n)

	cs.mu.RLock()
	defer cs.mu.RUnlock()

	out := make(peer.Catalog, len(cs.cat))
	for k, peers := range cs.cat {
		inner := make(map[string]struct{}, len(peers))
		for p := range peers {
			inner[p] = struct{}{}
		}
		out[k] = inner
	}
	return out
}

func (n *node) pickCatalogPeer(key string) (string, error) {
	cat := n.GetCatalog() 
	peers, ok := cat[key]
	if !ok || len(peers) == 0 {
		return "", xerrors.Errorf("catalog: no entry for key %s", key)
	}
	
	list := make([]string, 0, len(peers))
	for p := range peers {
		list = append(list, p)
	}
	return list[rand.Intn(len(list))], nil
}

func (n *node) removeCatalogPeer(key, p string) {
	cs := getCatalogState(n)
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if bag, ok := cs.cat[key]; ok {
		delete(bag, p)
		if len(bag) == 0 {
			delete(cs.cat, key)
		}
	}
}
