package impl

import "go.dedis.ch/cs438/peer"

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