package dns

import (
	"encoding/json"
	"net"
	"testing"

	"github.com/miekg/dns"
	"github.com/stretchr/testify/require"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/types"
)

// -----------------------------------------------------------------------------
// Helpers
// -----------------------------------------------------------------------------

// createFirstUpdateTx creates a blockchain.Transaction for name_firstupdate
func createFirstUpdateTx(domain, ipv4, owner string) *blockchain.Transaction {
	txStruct := types.Transaction{
		Type:       types.TxNameFirstUpdate,
		DomainName: domain,
		Value:      ipv4,
		FromOwner:  owner,
		Fee:        0,
	}
	data, _ := json.Marshal(txStruct)
	return blockchain.NewTransaction(data)
}

// createUpdateTx creates a blockchain.Transaction for name_update
func createUpdateTx(domain, ipv4, owner string) *blockchain.Transaction {
	txStruct := types.Transaction{
		Type:       types.TxNameUpdate,
		DomainName: domain,
		Value:      ipv4,
		FromOwner:  owner,
		Fee:        0,
	}
	data, _ := json.Marshal(txStruct)
	return blockchain.NewTransaction(data)
}

// createBlock creates a blockchain.Block with the given index and transactions
func createBlock(index int, txs []*blockchain.Transaction) *blockchain.Block {
	return &blockchain.Block{
		Index:        index,
		Transactions: txs,
	}
}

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

	ds.mu.Lock()
	ds.records["example.com"] = DNSRecord{
		Name:         "example.com",
		IPv4:         "1.2.3.4",
		Raw:          []byte("raw"),
		BlockIdx:     42,
		RegisteredAt: 42,
		ExpiresAt:    42 + ExpirationBlocks,
	}
	ds.currentHeight = 100 // Set height so domain is not expired
	ds.mu.Unlock()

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
	ds.mu.Lock()
	ds.records["example.com"] = DNSRecord{
		Name:         "example.com",
		IPv4:         "1.2.3.4",
		RegisteredAt: 100,
		ExpiresAt:    100 + ExpirationBlocks,
	}
	ds.currentHeight = 100 // Set height so domain is not expired
	ds.mu.Unlock()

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
	ds.mu.Lock()
	ds.records["example.com"] = DNSRecord{
		Name:         "example.com",
		IPv4:         "1.2.3.4",
		RegisteredAt: 100,
		ExpiresAt:    100 + ExpirationBlocks,
	}
	ds.currentHeight = 100 // Set height so domain is not expired
	ds.mu.Unlock()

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

// -----------------------------------------------------------------------------
// Domain Expiration Tests
// -----------------------------------------------------------------------------

func TestDNSStateExpiration_NotExpired(t *testing.T) {
	ds := NewDNSState()

	// Register domain at block 100
	tx := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block := createBlock(100, []*blockchain.Transaction{tx})
	ds.ApplyBlock(block)

	// Check at block 100 (just registered)
	rec, ok := ds.Lookup("example.com")
	require.True(t, ok, "domain should be found immediately after registration")
	require.Equal(t, "1.2.3.4", rec.IPv4)
	require.Equal(t, 100, rec.RegisteredAt)
	require.Equal(t, 100+ExpirationBlocks, rec.ExpiresAt)

	// Check at block 10000 (well before expiration)
	ds.mu.Lock()
	ds.currentHeight = 10000
	ds.mu.Unlock()

	rec, ok = ds.Lookup("example.com")
	require.True(t, ok, "domain should not be expired at block 10000")
	require.Equal(t, "1.2.3.4", rec.IPv4)
}

func TestDNSStateExpiration_Expired(t *testing.T) {
	ds := NewDNSState()

	// Register domain at block 100
	tx := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block := createBlock(100, []*blockchain.Transaction{tx})
	ds.ApplyBlock(block)

	// Move to block after expiration (100 + 36000 = 36100)
	ds.mu.Lock()
	ds.currentHeight = 36100
	ds.mu.Unlock()

	// Domain should be expired
	_, ok := ds.Lookup("example.com")
	require.False(t, ok, "domain should be expired at block 36100")
}

func TestDNSStateExpiration_ExactExpiration(t *testing.T) {
	ds := NewDNSState()

	// Register domain at block 100
	tx := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block := createBlock(100, []*blockchain.Transaction{tx})
	ds.ApplyBlock(block)

	// Check at exact expiration boundary (100 + 36000 = 36100)
	ds.mu.Lock()
	ds.currentHeight = 36100
	ds.mu.Unlock()

	// Domain should be expired (currentHeight >= ExpiresAt)
	_, ok := ds.Lookup("example.com")
	require.False(t, ok, "domain should be expired at exact expiration block")
}

func TestDNSStateRenewal_BeforeExpiration(t *testing.T) {
	ds := NewDNSState()

	// Register domain at block 100
	tx1 := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block1 := createBlock(100, []*blockchain.Transaction{tx1})
	ds.ApplyBlock(block1)

	// Renew at block 20000 (before expiration)
	tx2 := createUpdateTx("example.com", "5.6.7.8", "owner1")
	block2 := createBlock(20000, []*blockchain.Transaction{tx2})
	ds.ApplyBlock(block2)

	// Check that RegisteredAt is preserved but ExpiresAt is extended
	rec, ok := ds.Lookup("example.com")
	require.True(t, ok)
	require.Equal(t, "5.6.7.8", rec.IPv4, "IPv4 should be updated")
	require.Equal(t, 100, rec.RegisteredAt, "RegisteredAt should be preserved")
	require.Equal(t, 20000+ExpirationBlocks, rec.ExpiresAt, "ExpiresAt should be extended")

	// Check at block 50000 (still before new expiration)
	ds.mu.Lock()
	ds.currentHeight = 50000
	ds.mu.Unlock()

	rec, ok = ds.Lookup("example.com")
	require.True(t, ok, "domain should still be valid after renewal")
	require.Equal(t, "5.6.7.8", rec.IPv4)
}

func TestDNSStateRenewal_AfterExpiration(t *testing.T) {
	ds := NewDNSState()

	// Register domain at block 100
	tx1 := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block1 := createBlock(100, []*blockchain.Transaction{tx1})
	ds.ApplyBlock(block1)

	// Move past expiration
	ds.mu.Lock()
	ds.currentHeight = 50000
	ds.mu.Unlock()

	// Try to renew after expiration (should fail - domain doesn't exist anymore)
	tx2 := createUpdateTx("example.com", "5.6.7.8", "owner1")
	block2 := createBlock(50000, []*blockchain.Transaction{tx2})
	ds.ApplyBlock(block2)

	// Domain should still not be found (renewal failed)
	_, ok := ds.Lookup("example.com")
	require.False(t, ok, "renewal after expiration should fail")
}

func TestDNSStateReRegistration_AfterExpiration(t *testing.T) {
	ds := NewDNSState()

	// Register domain at block 100
	tx1 := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block1 := createBlock(100, []*blockchain.Transaction{tx1})
	ds.ApplyBlock(block1)

	// Move past expiration
	ds.mu.Lock()
	ds.currentHeight = 50000
	ds.mu.Unlock()

	// Re-register the expired domain (should succeed)
	tx2 := createFirstUpdateTx("example.com", "9.10.11.12", "owner2")
	block2 := createBlock(50000, []*blockchain.Transaction{tx2})
	ds.ApplyBlock(block2)

	// Domain should be found with new registration
	rec, ok := ds.Lookup("example.com")
	require.True(t, ok, "re-registration should succeed")
	require.Equal(t, "9.10.11.12", rec.IPv4)
	require.Equal(t, 50000, rec.RegisteredAt, "RegisteredAt should be reset")
	require.Equal(t, 50000+ExpirationBlocks, rec.ExpiresAt, "ExpiresAt should be reset")
}

func TestDNSStateReRegistration_BeforeExpiration(t *testing.T) {
	ds := NewDNSState()

	// Register domain at block 100
	tx1 := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block1 := createBlock(100, []*blockchain.Transaction{tx1})
	ds.ApplyBlock(block1)

	// Try to re-register before expiration (should fail - domain already exists)
	tx2 := createFirstUpdateTx("example.com", "9.10.11.12", "owner2")
	block2 := createBlock(20000, []*blockchain.Transaction{tx2})
	ds.ApplyBlock(block2)

	// Original registration should still be there
	rec, ok := ds.Lookup("example.com")
	require.True(t, ok)
	require.Equal(t, "1.2.3.4", rec.IPv4, "original IP should be preserved")
	require.Equal(t, 100, rec.RegisteredAt, "original RegisteredAt should be preserved")
	require.Equal(t, 100+ExpirationBlocks, rec.ExpiresAt, "original ExpiresAt should be preserved")
}

func TestDNSStateRenewal_MultipleRenewals(t *testing.T) {
	ds := NewDNSState()

	// Register domain at block 100
	tx1 := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block1 := createBlock(100, []*blockchain.Transaction{tx1})
	ds.ApplyBlock(block1)

	// First renewal at block 10000
	tx2 := createUpdateTx("example.com", "5.6.7.8", "owner1")
	block2 := createBlock(10000, []*blockchain.Transaction{tx2})
	ds.ApplyBlock(block2)

	// Second renewal at block 20000
	tx3 := createUpdateTx("example.com", "9.10.11.12", "owner1")
	block3 := createBlock(20000, []*blockchain.Transaction{tx3})
	ds.ApplyBlock(block3)

	// Check final state
	rec, ok := ds.Lookup("example.com")
	require.True(t, ok)
	require.Equal(t, "9.10.11.12", rec.IPv4, "IPv4 should be from last renewal")
	require.Equal(t, 100, rec.RegisteredAt, "RegisteredAt should be from original registration")
	require.Equal(t, 20000+ExpirationBlocks, rec.ExpiresAt, "ExpiresAt should be from last renewal")

	// Check at block 40000 (before expiration)
	ds.mu.Lock()
	ds.currentHeight = 40000
	ds.mu.Unlock()

	rec, ok = ds.Lookup("example.com")
	require.True(t, ok, "domain should still be valid")
}

func TestDNSStateExpiration_MultipleDomains(t *testing.T) {
	ds := NewDNSState()

	// Register domain1 at block 100
	tx1 := createFirstUpdateTx("domain1.com", "1.2.3.4", "owner1")
	block1 := createBlock(100, []*blockchain.Transaction{tx1})
	ds.ApplyBlock(block1)

	// Register domain2 at block 200
	tx2 := createFirstUpdateTx("domain2.com", "5.6.7.8", "owner2")
	block2 := createBlock(200, []*blockchain.Transaction{tx2})
	ds.ApplyBlock(block2)

	// Move to block where domain1 expires but domain2 doesn't
	ds.mu.Lock()
	ds.currentHeight = 36200 // domain1 expires at 36100, domain2 expires at 36200
	ds.mu.Unlock()

	// domain1 should be expired
	_, ok := ds.Lookup("domain1.com")
	require.False(t, ok, "domain1 should be expired")

	// domain2 should still be valid (exactly at expiration boundary, so expired)
	_, ok = ds.Lookup("domain2.com")
	require.False(t, ok, "domain2 should be expired at exact boundary")

	// Move to block 36100 (domain1 expired, domain2 not expired)
	ds.mu.Lock()
	ds.currentHeight = 36100
	ds.mu.Unlock()

	_, ok = ds.Lookup("domain1.com")
	require.False(t, ok, "domain1 should be expired")

	rec, ok := ds.Lookup("domain2.com")
	require.True(t, ok, "domain2 should not be expired yet")
	require.Equal(t, "5.6.7.8", rec.IPv4)
}

func TestDNSStateExpiration_CurrentHeightTracking(t *testing.T) {
	ds := NewDNSState()

	// Apply blocks out of order (should still track max height)
	block1 := createBlock(100, []*blockchain.Transaction{})
	block2 := createBlock(200, []*blockchain.Transaction{})
	block3 := createBlock(150, []*blockchain.Transaction{})

	ds.ApplyBlock(block1)
	ds.ApplyBlock(block2)
	ds.ApplyBlock(block3)

	ds.mu.RLock()
	height := ds.currentHeight
	ds.mu.RUnlock()

	require.Equal(t, 200, height, "currentHeight should be max of all applied blocks")
}

func TestDNSStateExpiration_ApplyBlockWithExpiredDomain(t *testing.T) {
	ds := NewDNSState()

	// Register domain at block 100
	tx1 := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block1 := createBlock(100, []*blockchain.Transaction{tx1})
	ds.ApplyBlock(block1)

	// Move past expiration
	ds.mu.Lock()
	ds.currentHeight = 50000
	ds.mu.Unlock()

	// Apply a block that doesn't touch the expired domain
	block2 := createBlock(50000, []*blockchain.Transaction{})
	ds.ApplyBlock(block2)

	// Domain should still be expired
	_, ok := ds.Lookup("example.com")
	require.False(t, ok, "expired domain should remain expired")
}

func TestDNSStateExpiration_NewRegistrationAfterExpiration(t *testing.T) {
	ds := NewDNSState()

	// Register domain1 at block 100
	tx1 := createFirstUpdateTx("domain1.com", "1.2.3.4", "owner1")
	block1 := createBlock(100, []*blockchain.Transaction{tx1})
	ds.ApplyBlock(block1)

	// Move past expiration
	ds.mu.Lock()
	ds.currentHeight = 50000
	ds.mu.Unlock()

	// Register new domain2 (should work fine)
	tx2 := createFirstUpdateTx("domain2.com", "5.6.7.8", "owner2")
	block2 := createBlock(50000, []*blockchain.Transaction{tx2})
	ds.ApplyBlock(block2)

	// domain1 should be expired
	_, ok := ds.Lookup("domain1.com")
	require.False(t, ok, "domain1 should be expired")

	// domain2 should be valid
	rec, ok := ds.Lookup("domain2.com")
	require.True(t, ok, "domain2 should be valid")
	require.Equal(t, "5.6.7.8", rec.IPv4)
	require.Equal(t, 50000, rec.RegisteredAt)
	require.Equal(t, 50000+ExpirationBlocks, rec.ExpiresAt)
}

func TestDNSStateExpiration_DNSServerWithExpiredDomain(t *testing.T) {
	ds := NewDNSState()

	// Register domain at block 100
	tx := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block := createBlock(100, []*blockchain.Transaction{tx})
	ds.ApplyBlock(block)

	// Move past expiration
	ds.mu.Lock()
	ds.currentHeight = 50000
	ds.mu.Unlock()

	srv := &DNSServer{
		State: ds,
	}

	// Query expired domain
	req := new(dns.Msg)
	req.SetQuestion("example.com.", dns.TypeA)

	w := &testResponseWriter{}
	srv.handleDNS(w, req)

	require.NotNil(t, w.msg, "DNS server should respond")
	require.Equal(t, 0, len(w.msg.Answer), "expired domain should return no answer")
}

func TestDNSStateExpiration_NewDNSStateFromBlockchain(t *testing.T) {
	bc := &blockchain.Blockchain{}

	// Register domain at block 100
	tx1 := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block1 := createBlock(100, []*blockchain.Transaction{tx1})
	bc.Blocks = append(bc.Blocks, block1)

	// Renew at block 20000
	tx2 := createUpdateTx("example.com", "5.6.7.8", "owner1")
	block2 := createBlock(20000, []*blockchain.Transaction{tx2})
	bc.Blocks = append(bc.Blocks, block2)

	// Create DNS state from blockchain
	ds := NewDNSStateFromBlockchain(bc)

	// Check that currentHeight is set correctly
	ds.mu.RLock()
	height := ds.currentHeight
	ds.mu.RUnlock()

	require.Equal(t, 20000, height, "currentHeight should be set to last block index")

	// Check domain state
	rec, ok := ds.Lookup("example.com")
	require.True(t, ok)
	require.Equal(t, "5.6.7.8", rec.IPv4)
	require.Equal(t, 100, rec.RegisteredAt)
	require.Equal(t, 20000+ExpirationBlocks, rec.ExpiresAt)
}

func TestDNSStateExpiration_ExpiredDomainInBlockchain(t *testing.T) {
	bc := &blockchain.Blockchain{}

	// Register domain at block 100
	tx1 := createFirstUpdateTx("example.com", "1.2.3.4", "owner1")
	block1 := createBlock(100, []*blockchain.Transaction{tx1})
	bc.Blocks = append(bc.Blocks, block1)

	// Add a block at height 50000 (past expiration)
	block2 := createBlock(50000, []*blockchain.Transaction{})
	bc.Blocks = append(bc.Blocks, block2)

	// Create DNS state from blockchain
	ds := NewDNSStateFromBlockchain(bc)

	// Domain should be expired
	_, ok := ds.Lookup("example.com")
	require.False(t, ok, "domain should be expired when loaded from blockchain")
}
