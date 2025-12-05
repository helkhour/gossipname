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

// extractDomainTxsFromBlock scans a block and extracts domain transactions into a
// higher-level view the DNS state can work with.
func extractDomainTxsFromBlock(b *blockchain.Block) []DomainTxView {
    var out []DomainTxView

    if b == nil {
        return out
    }

    for _, tx := range b.Transactions {
        if tx == nil || len(tx.Data) == 0 {
            continue
        }

        raw := tx.Data
        kind := DomainTxKind(raw[0])
        payload := raw[1:]

        switch kind {
        case DomainTxNameNew:
            // name_new only contains a salted hash commitment, no DNS info.
            // We keep Raw for potential future commitment validation (salt/domain matching).
            out = append(out, DomainTxView{
                Kind: kind,
                Raw:  raw,
            })

        case DomainTxNameFirstUpdate:
            dom, ip, ok := decodeFirstUpdatePayload(payload)
            if !ok {
                // Malformed tx; ignore for DNS.
                continue
            }
            out = append(out, DomainTxView{
                Kind:   kind,
                Domain: dom,
                IPv4:   ip,
                Raw:    raw,
            })

        case DomainTxNameUpdate:
            dom, ip, ok := decodeUpdatePayload(payload)
            if !ok {
                continue
            }
            out = append(out, DomainTxView{
                Kind:   kind,
                Domain: dom,
                IPv4:   ip,
                Raw:    raw,
            })

        default:
            // Unknown opcode: ignore to be forward-compatible.
            continue
        }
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
