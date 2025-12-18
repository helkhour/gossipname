package dns

import (
	"encoding/json"
	"strings"
	"sync"

	"go.dedis.ch/cs438/peer/impl/blockchain"
)

// Kind of tx represented by an int from 0 to 2
type DomainTxKind int

const (
	DomainTxNameNew         DomainTxKind = iota //0
	DomainTxNameFirstUpdate                     //1
	DomainTxNameUpdate                          //2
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

		// Try to parse as JSON-serialized types.Transaction first
		var txStruct struct {
			Type       uint8  `json:"Type"`
			DomainName string `json:"DomainName"`
			Value      string `json:"Value"`
			FromOwner  string `json:"FromOwner"`
		}

		kind := DomainTxKind(0)
		domain := ""
		ipv4 := ""

		if err := json.Unmarshal(raw, &txStruct); err == nil {
			// Successfully parsed as JSON
			kind = DomainTxKind(txStruct.Type)
			domain = txStruct.DomainName
			if kind == DomainTxNameFirstUpdate || kind == DomainTxNameUpdate {
				ipv4 = txStruct.Value
			}
		} else {
			// Fallback: try old format [type_byte][...]
			if len(raw) > 0 {
				kind = DomainTxKind(raw[0])
				// Old format parsing would go here if needed
				// For now, we rely on JSON format
				_ = raw[1:] // payload available for future use
			}
		}

		switch kind {
		case DomainTxNameNew:
			// name_new only contains a salted hash commitment, no DNS info.
			// We keep Raw for potential future commitment validation (salt/domain matching).
			out = append(out, DomainTxView{
				Kind: kind,
				Raw:  raw,
			})

		case DomainTxNameFirstUpdate:
			if domain != "" {
				out = append(out, DomainTxView{
					Kind:   kind,
					Domain: domain,
					IPv4:   ipv4,
					Raw:    raw,
				})
			}

		case DomainTxNameUpdate:
			if domain != "" {
				out = append(out, DomainTxView{
					Kind:   kind,
					Domain: domain,
					IPv4:   ipv4,
					Raw:    raw,
				})
			}

		default:
			// Unknown opcode: ignore to be forward-compatible.
			continue
		}
	}

	return out
}

type DNSRecord struct {
	Name         string
	IPv4         string
	Raw          []byte
	BlockIdx     int
	RegisteredAt int
	ExpiresAt    int
}

const (
	ExpirationBlocks = 36000
)

// mem view of all mappings
type DNSState struct {
	mu            sync.RWMutex
	records       map[string]DNSRecord
	currentHeight int
}

func NewDNSState() *DNSState {
	return &DNSState{
		records:       make(map[string]DNSRecord),
		currentHeight: 0,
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
	if len(bc.Blocks) > 0 {
		ds.mu.Lock()
		ds.currentHeight = bc.Blocks[len(bc.Blocks)-1].Index
		ds.mu.Unlock()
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

	ds.mu.Lock()
	if b.Index > ds.currentHeight {
		ds.currentHeight = b.Index
	}
	ds.mu.Unlock()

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
		case DomainTxNameFirstUpdate:
			existing, exists := ds.records[name]
			if exists && !ds.isExpired(existing, b.Index) {
				continue
			}
			rec := DNSRecord{
				Name:         name,
				IPv4:         tx.IPv4,
				Raw:          tx.Raw,
				BlockIdx:     b.Index,
				RegisteredAt: b.Index,
				ExpiresAt:    b.Index + ExpirationBlocks,
			}
			ds.records[name] = rec

		case DomainTxNameUpdate:
			existing, exists := ds.records[name]
			if !exists || ds.isExpired(existing, b.Index) {
				continue
			}
			rec := DNSRecord{
				Name:         name,
				IPv4:         tx.IPv4,
				Raw:          tx.Raw,
				BlockIdx:     b.Index,
				RegisteredAt: existing.RegisteredAt,
				ExpiresAt:    b.Index + ExpirationBlocks,
			}
			ds.records[name] = rec

		case DomainTxNameNew:
			// name_new only contains a salted hash commitment, no DNS info.
			// The DNS server can't answer anything useful yet, so we ignore it here.
		}
	}
}

func (ds *DNSState) Lookup(domain string) (DNSRecord, bool) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()
	rec, ok := ds.records[normalizeDomain(domain)]
	if !ok {
		return rec, false
	}
	if ds.isExpired(rec, ds.currentHeight) {
		return DNSRecord{}, false
	}
	return rec, true
}

func (ds *DNSState) isExpired(rec DNSRecord, currentHeight int) bool {
	return currentHeight >= rec.ExpiresAt
}

// GetAllRecords returns all non-expired DNS records
func (ds *DNSState) GetAllRecords() map[string]DNSRecord {
	ds.mu.RLock()
	defer ds.mu.RUnlock()
	
	result := make(map[string]DNSRecord)
	for name, rec := range ds.records {
		if !ds.isExpired(rec, ds.currentHeight) {
			result[name] = rec
		}
	}
	return result
}
