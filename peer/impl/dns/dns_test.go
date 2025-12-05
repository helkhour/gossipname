package dns

import (
	"net"
	"testing"

	"github.com/miekg/dns"
	"go.dedis.ch/cs438/peer/impl/blockchain"
)

// -----------------------------------------------------------------------------
// Helpers
// -----------------------------------------------------------------------------

// testResponseWriter is a minimal dns.ResponseWriter implementation
// used to capture responses from handleDNS in tests.
type testResponseWriter struct {
	msg *dns.Msg
}

func (w *testResponseWriter) LocalAddr() net.Addr  { return &net.IPAddr{} }
func (w *testResponseWriter) RemoteAddr() net.Addr { return &net.IPAddr{} }
func (w *testResponseWriter) WriteMsg(m *dns.Msg) error {
	w.msg = m
	return nil
}

func (w *testResponseWriter) Write(b []byte) (int, error) { return len(b), nil }
func (w *testResponseWriter) Close() error                { return nil }
func (w *testResponseWriter) TsigStatus() error           { return nil }
func (w *testResponseWriter) TsigTimersOnly(bool)         {}
func (w *testResponseWriter) Hijack()                     {}

// -----------------------------------------------------------------------------
// normalizeDomain tests
// -----------------------------------------------------------------------------

func TestNormalizeDomain(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"Example.COM", "example.com"},
		{" Example.COM. ", "example.com"},
		{"", ""},
		{".", ""},
		{"Sub.Domain.Example.COM.", "sub.domain.example.com"},
	}

	for _, tc := range tests {
		got := normalizeDomain(tc.in)
		if got != tc.want {
			t.Errorf("normalizeDomain(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// -----------------------------------------------------------------------------
// DNSState basic behavior
// -----------------------------------------------------------------------------

func TestNewDNSState_NotNil(t *testing.T) {
	ds := NewDNSState()
	if ds == nil {
		t.Fatal("NewDNSState() returned nil")
	}
	if ds.records == nil {
		t.Fatal("NewDNSState().records is nil")
	}
}

func TestNewDNSStateFromBlockchain_Nil(t *testing.T) {
	ds := NewDNSStateFromBlockchain(nil)
	if ds == nil {
		t.Fatal("NewDNSStateFromBlockchain(nil) returned nil")
	}
	// Should be empty
	if _, ok := ds.Lookup("example.com"); ok {
		t.Fatalf("expected no records, but Lookup returned something")
	}
}

func TestNewDNSStateFromBlockchain_EmptyChain(t *testing.T) {
	bc := &blockchain.Blockchain{} // no blocks
	ds := NewDNSStateFromBlockchain(bc)
	if ds == nil {
		t.Fatal("NewDNSStateFromBlockchain(empty) returned nil")
	}
	// With current placeholder extractDomainTxsFromBlock, no records are added.
	if _, ok := ds.Lookup("example.com"); ok {
		t.Fatalf("expected no records, but Lookup returned something")
	}
}

// This test checks current behavior of ApplyBlock with placeholder extractDomainTxsFromBlock.
// It should NOT add any records yet.
func TestDNSStateApplyBlock_NoDomainTxsYet(t *testing.T) {
	ds := NewDNSState()
	b := &blockchain.Block{
		Index: 1,
		// Transactions here are ignored by current extractDomainTxsFromBlock implementation.
		Transactions: []*blockchain.Transaction{
			{
				Data: []byte{0x01, 0x02, 0x03},
			},
		},
	}

	ds.ApplyBlock(b)

	if _, ok := ds.Lookup("example.com"); ok {
		t.Fatalf("expected no records after ApplyBlock with placeholder parser")
	}
}

// This test bypasses extractDomainTxsFromBlock by directly populating records,
// then checks that Lookup normalizes names correctly.
func TestDNSStateLookup_Normalization(t *testing.T) {
	ds := NewDNSState()

	ds.records["example.com"] = DNSRecord{
		Name:     "example.com",
		IPv4:     "1.2.3.4",
		Raw:      []byte("raw"),
		BlockIdx: 42,
	}

	// Various spellings should still hit the same record
	names := []string{
		"example.com",
		"Example.COM",
		"example.com.",
		"  Example.COM.  ",
	}

	for _, q := range names {
		rec, ok := ds.Lookup(q)
		if !ok {
			t.Errorf("Lookup(%q) = (nil, false), want a record", q)
			continue
		}
		if rec.IPv4 != "1.2.3.4" {
			t.Errorf("Lookup(%q).IPv4 = %q, want %q", q, rec.IPv4, "1.2.3.4")
		}
		if rec.BlockIdx != 42 {
			t.Errorf("Lookup(%q).BlockIdx = %d, want %d", q, rec.BlockIdx, 42)
		}
	}
}

// -----------------------------------------------------------------------------
// DNSServer.answerARecord tests
// -----------------------------------------------------------------------------

func TestDNSServerAnswerARecord_Found(t *testing.T) {
	ds := NewDNSState()
	ds.records["example.com"] = DNSRecord{
		Name: "example.com",
		IPv4: "1.2.3.4",
	}

	srv := &DNSServer{
		State: ds,
		Addr:  ":0",
	}

	msg := new(dns.Msg)
	srv.answerARecord(msg, "example.com.")

	if len(msg.Answer) != 1 {
		t.Fatalf("expected 1 answer, got %d", len(msg.Answer))
	}

	aRec, ok := msg.Answer[0].(*dns.A)
	if !ok {
		t.Fatalf("expected first answer to be *dns.A, got %T", msg.Answer[0])
	}

	if aRec.A.String() != "1.2.3.4" {
		t.Errorf("answer IP = %s, want %s", aRec.A.String(), "1.2.3.4")
	}

	if aRec.Hdr.Name != dns.Fqdn("example.com.") {
		t.Errorf("answer name = %q, want %q", aRec.Hdr.Name, dns.Fqdn("example.com."))
	}

	if aRec.Hdr.Rrtype != dns.TypeA {
		t.Errorf("answer type = %d, want %d", aRec.Hdr.Rrtype, dns.TypeA)
	}
}

func TestDNSServerAnswerARecord_NotFound(t *testing.T) {
	ds := NewDNSState()
	// No records

	srv := &DNSServer{
		State: ds,
	}

	msg := new(dns.Msg)
	srv.answerARecord(msg, "unknown.example.com.")

	if len(msg.Answer) != 0 {
		t.Fatalf("expected 0 answers for unknown name, got %d", len(msg.Answer))
	}
}

func TestDNSServerAnswerARecord_InvalidIP(t *testing.T) {
	ds := NewDNSState()
	ds.records["bad.example.com"] = DNSRecord{
		Name: "bad.example.com",
		IPv4: "not-an-ip",
	}

	srv := &DNSServer{
		State: ds,
	}

	msg := new(dns.Msg)
	srv.answerARecord(msg, "bad.example.com.")

	if len(msg.Answer) != 0 {
		t.Fatalf("expected 0 answers for invalid IP, got %d", len(msg.Answer))
	}
}

// -----------------------------------------------------------------------------
// DNSServer.handleDNS tests
// -----------------------------------------------------------------------------

func TestDNSServerHandleDNS_AQuery(t *testing.T) {
	ds := NewDNSState()
	ds.records["example.com"] = DNSRecord{
		Name: "example.com",
		IPv4: "1.2.3.4",
	}

	srv := &DNSServer{
		State: ds,
	}

	// Build a DNS query for example.com. type A
	qname := "example.com."
	req := new(dns.Msg)
	req.SetQuestion(qname, dns.TypeA)

	w := &testResponseWriter{}
	srv.handleDNS(w, req)

	if w.msg == nil {
		t.Fatal("handleDNS did not write any response")
	}

	if len(w.msg.Answer) != 1 {
		t.Fatalf("expected 1 answer in response, got %d", len(w.msg.Answer))
	}

	aRec, ok := w.msg.Answer[0].(*dns.A)
	if !ok {
		t.Fatalf("expected first answer to be *dns.A, got %T", w.msg.Answer[0])
	}

	if aRec.A.String() != "1.2.3.4" {
		t.Errorf("response IP = %s, want %s", aRec.A.String(), "1.2.3.4")
	}
}

func TestDNSServerHandleDNS_EmptyQuestions(t *testing.T) {
	srv := &DNSServer{
		State: NewDNSState(),
	}

	req := new(dns.Msg) // no questions
	w := &testResponseWriter{}

	srv.handleDNS(w, req)

	if w.msg == nil {
		t.Fatal("handleDNS should still send a reply even with no questions")
	}

	if len(w.msg.Answer) != 0 {
		t.Fatalf("expected 0 answers for empty question list, got %d", len(w.msg.Answer))
	}
}
