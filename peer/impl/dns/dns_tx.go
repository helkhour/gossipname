package dns

import (
    "bytes"

    "go.dedis.ch/cs438/peer/impl/blockchain"
)

// NewNameNewTx creates a name_new transaction containing only the salted commitment.
// This does NOT directly create DNS state; it is only used for front-running protection.
func NewNameNewTx(domain, salt string) *blockchain.Transaction {
    var buf bytes.Buffer
    buf.WriteByte(byte(DomainTxNameNew))

    c := commitment(salt, domain)
    buf.Write(c[:]) // 32 bytes

    return blockchain.NewTransaction(buf.Bytes())
}

// NewNameFirstUpdateTx reveals salt + domain + IPv4 and actually registers the domain.
func NewNameFirstUpdateTx(domain, salt, ipv4 string) (*blockchain.Transaction, error) {
    var buf bytes.Buffer
    buf.WriteByte(byte(DomainTxNameFirstUpdate))

    if err := writeVarString(&buf, salt); err != nil {
        return nil, err
    }
    if err := writeVarString(&buf, normalizeDomain(domain)); err != nil {
        return nil, err
    }
    if err := writeVarString(&buf, ipv4); err != nil {
        return nil, err
    }

    return blockchain.NewTransaction(buf.Bytes()), nil
}

// NewNameUpdateTx updates the IPv4 address for an existing domain.
func NewNameUpdateTx(domain, ipv4 string) (*blockchain.Transaction, error) {
    var buf bytes.Buffer
    buf.WriteByte(byte(DomainTxNameUpdate))

    if err := writeVarString(&buf, normalizeDomain(domain)); err != nil {
        return nil, err
    }
    if err := writeVarString(&buf, ipv4); err != nil {
        return nil, err
    }

    return blockchain.NewTransaction(buf.Bytes()), nil
}
