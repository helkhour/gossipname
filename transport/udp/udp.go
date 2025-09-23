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
	mu     sync.Mutex
	conn   *net.UDPConn
	addr   string
	closed bool

	insMu sync.Mutex
	outsMu sync.Mutex
	ins   []transport.Packet
	outs  []transport.Packet
}

// Close implements transport.Socket. It returns an error if already closed.
func (s *Socket) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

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
func (s *Socket) Send(dest string, pkt transport.Packet, timeout time.Duration) error {
	if dest == "" {
		return xerrors.Errorf("send: empty destination")
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return xerrors.Errorf("send: socket closed")
	}
	conn := s.conn
	s.mu.Unlock()

	raddr, err := net.ResolveUDPAddr("udp", dest)
	if err != nil {
		return xerrors.Errorf("send: resolve dest %q: %v", dest, err)
	}

	buf, err := pkt.Marshal()
	if err != nil {
		return xerrors.Errorf("send: marshal packet: %v", err)
	}

	// IMPORTANT: if timeout == 0, clear the deadline (block as needed)
	if timeout > 0 {
		if err := conn.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
			return xerrors.Errorf("send: set write deadline: %v", err)
		}
	} else {
		if err := conn.SetWriteDeadline(time.Time{}); err != nil {
			return xerrors.Errorf("send: clear write deadline: %v", err)
		}
	}

	n, err := conn.WriteToUDP(buf, raddr)
	if err != nil {
		return xerrors.Errorf("send: write udp: %v", err)
	}
	if n != len(buf) {
		return xerrors.Errorf("send: short write: wrote %d of %d", n, len(buf))
	}

	s.outsMu.Lock()
	s.outs = appendPacketWithLimit(s.outs, pkt, traceLimit)
	s.outsMu.Unlock()

	return nil
}

// Recv implements transport.Socket. It blocks until a packet is received, or
// the timeout is reached. In the case the timeout is reached, return a
// TimeoutErr.
func (s *Socket) Recv(timeout time.Duration) (transport.Packet, error) {
	var zero transport.Packet

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return zero, xerrors.Errorf("recv: socket closed")
	}
	conn := s.conn
	s.mu.Unlock()

	// if timeout == 0, clear deadline (block)
	if timeout > 0 {
		if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
			return zero, xerrors.Errorf("recv: set read deadline: %v", err)
		}
	} else {
		if err := conn.SetReadDeadline(time.Time{}); err != nil {
			return zero, xerrors.Errorf("recv: clear read deadline: %v", err)
		}
	}

	buf := make([]byte, bufSize)
	n, _, err := conn.ReadFromUDP(buf)
	if err != nil {
		// Translate net timeout to transport.TimeoutError(0) so upper layer can detect with errors.Is
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return zero, transport.TimeoutError(0)
		}
		return zero, xerrors.Errorf("recv: read udp: %v", err)
	}

	var pkt transport.Packet
	if err := pkt.Unmarshal(buf[:n]); err != nil {
		return zero, xerrors.Errorf("recv: unmarshal packet: %v", err)
	}

	s.insMu.Lock()
	s.ins = appendPacketWithLimit(s.ins, pkt, traceLimit)
	s.insMu.Unlock()

	return pkt, nil
}


// GetAddress implements transport.Socket. It returns the address assigned. Can
// be useful in the case one provided a :0 address, which makes the system use a
// random free port.
func (s *Socket) GetAddress() string {
	s.mu.Lock()
	defer s.mu.Unlock()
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