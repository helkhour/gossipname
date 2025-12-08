package dns

import (
	"net"

	"github.com/miekg/dns"
)

// indirect wrapper for miekg/dns (you use the infos here for calls on dns)
type DNSServer struct {
	State *DNSState
	Addr  string
}

func NewDNSServer(state *DNSState, addr string) *DNSServer {
	if state == nil {
		state = NewDNSState()
	}
	return &DNSServer{
		State: state,
		Addr:  addr,
	}
}

// RUN IN A GOROUTINE
func (s *DNSServer) Start() error {
	if s.Addr == "" {
		s.Addr = ":5353" // default -> all interfaces on port 5353
	}

	server := &dns.Server{
		Addr:    s.Addr,
		Net:     "udp",
		Handler: dns.HandlerFunc(s.handleDNS),
	}
	return server.ListenAndServe()
}

func (s *DNSServer) handleDNS(w dns.ResponseWriter, r *dns.Msg) {
	msg := new(dns.Msg)
	msg.SetReply(r)
	msg.Authoritative = true

	if len(r.Question) == 0 {
		_ = w.WriteMsg(msg)
		return
	}

	q := r.Question[0]
	switch q.Qtype {
	case dns.TypeA:
		s.answerARecord(msg, q.Name)
	default:
		// For other types we just give an empty answer for now. Might add support for ipv6 ?
	}

	_ = w.WriteMsg(msg)
}

func (s *DNSServer) answerARecord(msg *dns.Msg, qname string) {
	if s.State == nil {
		return
	}

	rec, ok := s.State.Lookup(qname)
	if !ok || rec.IPv4 == "" {
		// No data for this name: empty answer (should register domain ?)
		return
	}

	ip := net.ParseIP(rec.IPv4).To4()
	if ip == nil {
		// Stored IPv4 is invalid; ignore.
		return
	}

	rr := &dns.A{
		Hdr: dns.RR_Header{
			Name:   dns.Fqdn(qname),
			Rrtype: dns.TypeA,
			Class:  dns.ClassINET,
			Ttl:    60, // placeholder TTL; real expiry can be hooked to block height later
		},
		A: ip,
	}
	msg.Answer = append(msg.Answer, rr)
}
