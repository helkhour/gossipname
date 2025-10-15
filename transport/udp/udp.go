package udp

import (
	"errors"
	"net"
	"sync"
	"time"

	"go.dedis.ch/cs438/transport"
	"golang.org/x/xerrors"
)

// It is advised to define a constant (max) size for all relevant byte buffers, e.g:
const bufSize = 65000

const traceLimit = 256

// NewUDP returns a new udp transport implementation.
func NewUDP() transport.Transport {
	return &UDP{}
}

// UDP implements a transport layer using UDP
//
// - implements transport.Transport
type UDP struct {
}

// CreateSocket implements transport.Transport
func (n *UDP) CreateSocket(address string) (transport.ClosableSocket, error) {
	if address == "" {
		address = "127.0.0.1:0"
	}

	udpAddr, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, xerrors.Errorf("create socket: resolve address %q: %v", address, err)
	}

	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, xerrors.Errorf("create socket: listen udp on %q: %v", address, err)
	}

	s := &Socket{
		conn: conn,
		addr: conn.LocalAddr().String(),
	}
	return s, nil
}

// Socket implements a network socket using UDP.
//
// - implements transport.Socket
// - implements transport.ClosableSocket
type Socket struct {
	conn *net.UDPConn
	addr string

	// (thread-safe)
	insMu  sync.Mutex
	outsMu sync.Mutex
	ins    []transport.Packet
	outs   []transport.Packet

	closed    bool
	closeMu   sync.RWMutex
}

// Close implements transport.Socket. It returns an error if already closed.
func (s *Socket) Close() error {
	s.closeMu.Lock()
	defer s.closeMu.Unlock()

	if s.closed {
		return xerrors.Errorf("close: already closed")
	}
	s.closed = true

	if s.conn != nil {
		if err := s.conn.Close(); err != nil {
			return xerrors.Errorf("close: %v", err)
		}
	}
	return nil
}


// Send implements transport.Socket
func (s *Socket) Send(addr string, pkt transport.Packet, timeout time.Duration) error {
	if addr == "" {
		return xerrors.Errorf("send: empty destination address")
	}

	s.closeMu.RLock()
	closed := s.closed
	s.closeMu.RUnlock()
	if closed {
		return xerrors.Errorf("send: socket closed")
	}

	raddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return xerrors.Errorf("send: resolve addr %q: %v", addr, err)
	}

	// Marshal once; reuse bytes for tracing.
	buf, err := pkt.Marshal()
	if err != nil {
		return xerrors.Errorf("send: marshal packet: %v", err)
	}

	// Set write deadline if requested.
	if timeout > 0 {
		if err := s.conn.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
			return xerrors.Errorf("send: set write deadline: %v", err)
		}
	} else {
		// Clear deadline (block indefinitely).
		if err := s.conn.SetWriteDeadline(time.Time{}); err != nil {
			return xerrors.Errorf("send: clear write deadline: %v", err)
		}
	}

	if _, err := s.conn.WriteToUDP(buf, raddr); err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return transport.TimeoutError(0)
		}
		return xerrors.Errorf("send: write to %q: %v", addr, err)
	}

	// Deep copy into outs trace using the on-the-wire bytes.
	var cp transport.Packet
	if err := cp.Unmarshal(buf); err == nil {
		s.outsMu.Lock()
		s.outs = appendPacketWithLimit(s.outs, cp, traceLimit)
		s.outsMu.Unlock()
	}

	return nil
}

// Recv implements transport.Socket. It blocks until a packet is received, or
// the timeout is reached. In the case the timeout is reached, return a
// TimeoutErr.
func (s *Socket) Recv(timeout time.Duration) (transport.Packet, error) {
	var zero transport.Packet

	s.closeMu.RLock()
	closed := s.closed
	s.closeMu.RUnlock()
	if closed {
		return zero, xerrors.Errorf("recv: socket closed")
	}

	// Configure read deadline based on timeout.
	if timeout > 0 {
		if err := s.conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
			return zero, xerrors.Errorf("recv: set read deadline: %v", err)
		}
	} else {
		if err := s.conn.SetReadDeadline(time.Time{}); err != nil {
			return zero, xerrors.Errorf("recv: clear read deadline: %v", err)
		}
	}

	buf := make([]byte, bufSize)
	n, _, err := s.conn.ReadFromUDP(buf)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return zero, transport.TimeoutError(0)
		}
		return zero, xerrors.Errorf("recv: read: %v", err)
	}
	// Unmarshal into the return value
	var pkt transport.Packet
	if err := pkt.Unmarshal(buf[:n]); err != nil {
		return zero, xerrors.Errorf("recv: unmarshal packet: %v", err)
	}

	// Deep copy into ins trace, freezing as-received state.
	var cp transport.Packet
	if err := cp.Unmarshal(buf[:n]); err == nil {
		s.insMu.Lock()
		s.ins = appendPacketWithLimit(s.ins, cp, traceLimit)
		s.insMu.Unlock()
	}

	return pkt, nil
}

// GetAddress implements transport.Socket. It returns the address assigned. Can
// be useful in the case one provided a :0 address, which makes the system use a
// random free port.
func (s *Socket) GetAddress() string {
	return s.addr
}

// GetIns implements transport.Socket
func (s *Socket) GetIns() []transport.Packet {
	s.insMu.Lock()
	defer s.insMu.Unlock()
	cp := make([]transport.Packet, len(s.ins))
	copy(cp, s.ins)
	return cp
}

// GetOuts implements transport.Socket
func (s *Socket) GetOuts() []transport.Packet {
	s.outsMu.Lock()
	defer s.outsMu.Unlock()
	cp := make([]transport.Packet, len(s.outs))
	copy(cp, s.outs)
	return cp
}

func appendPacketWithLimit(xs []transport.Packet, pkt transport.Packet, limit int) []transport.Packet {
	xs = append(xs, pkt)
	if limit > 0 && len(xs) > limit {
		start := len(xs) - limit
		xs = append([]transport.Packet(nil), xs[start:]...)
	}
	return xs
}