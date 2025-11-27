package dns

import (
	"strings"
	"sync"

	"go.dedis.ch/cs438/peer/impl/blockchain"
)

// Kind of tx represented by an int from 0 to 2
type DomainTxKind int

const (
	DomainTxNameNew DomainTxKind = iota //0
	DomainTxNameFirstUpdate //1
	DomainTxNameUpdate //2
)

// abstraction of a tx, cuz its easier to use :D
type DomainTxView struct {
	Kind   DomainTxKind
	Domain string
	IPv4   string
	Raw    []byte
}

// TODO: implement once Transaction.Data format is decided.
// How it should work:
// 1. Take a block
// 2. Inspect its TXs
// 3. if dns op convert into DomainTxView for processing
// 4. return slice
func extractDomainTxsFromBlock(b *blockchain.Block) []DomainTxView {
	var out []DomainTxView

	if b == nil {
		return out
	}

	for _, tx := range b.Transactions {
		if tx == nil || len(tx.Data) == 0 {
			continue
		}
		
		// AI assisted placeholder...
		// Here you will:
		//   - look at tx.Data[0] as an opcode (name_new / name_firstupdate / name_update)
		//   - parse the rest (domain, IP, arbitrary data)
		// For now, we do nothing so DNS sees no domain transactions.
		//
		// Example of what you *might* do later:
		//   op := tx.Data[0]
		//   payload := tx.Data[1:]
		//   switch op {
		//   case 0x01: // name_new
		//   case 0x02: // name_firstupdate
		//   case 0x03: // name_update
		//   }

		_ = tx // avoid unused warning for now
	}

	return out
}

type DNSRecord struct {
	Name     string
	IPv4     string
	Raw      []byte
	BlockIdx int
}

// mem view of all mappings
type DNSState struct {
	mu      sync.RWMutex
	records map[string]DNSRecord
}

func NewDNSState() *DNSState {
	return &DNSState{
		records: make(map[string]DNSRecord),
	}
}

func NewDNSStateFromBlockchain(bc *blockchain.Blockchain) *DNSState {
	ds := NewDNSState()
	if bc == nil {
		return ds
	}
	for _, b := range bc.Blocks {
		ds.ApplyBlock(b)
	}
	return ds
}

func normalizeDomain(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ".")
	return strings.ToLower(name)
}

func (ds *DNSState) ApplyBlock(b *blockchain.Block) {
	if b == nil {
		return
	}

	txs := extractDomainTxsFromBlock(b)
	if len(txs) == 0 {
		return
	}

	ds.mu.Lock()
	defer ds.mu.Unlock()

	for _, tx := range txs {
		name := normalizeDomain(tx.Domain)
		if name == "" {
			continue
		}

		switch tx.Kind {
		case DomainTxNameFirstUpdate, DomainTxNameUpdate:
			rec := DNSRecord{
				Name:     name,
				IPv4:     tx.IPv4,
				Raw:      tx.Raw,
				BlockIdx: b.Index,
			}
			ds.records[name] = rec

		case DomainTxNameNew:
			// name_new only contains a salted hash commitment, no DNS info.
			// The DNS server can’t answer anything useful yet, so we ignore it here.
		}
	}
}

func (ds *DNSState) Lookup(domain string) (DNSRecord, bool) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()
	rec, ok := ds.records[normalizeDomain(domain)]
	return rec, ok
}
