package dns

import (
    "bytes"
    "crypto/sha256"
    "encoding/binary"
    "fmt"
)

// writeVarString writes len(s) (uint16 BE) + s bytes into buf.
func writeVarString(buf *bytes.Buffer, s string) error {
    b := []byte(s)
    if len(b) > 0xFFFF {
        return fmt.Errorf("string too long: %d bytes", len(b))
    }
    var l [2]byte
    binary.BigEndian.PutUint16(l[:], uint16(len(b)))
    if _, err := buf.Write(l[:]); err != nil {
        return err
    }
    _, err := buf.Write(b)
    return err
}

// readVarString reads a uint16 BE length + that many bytes from data starting at *off.
func readVarString(data []byte, off *int) (string, bool) {
    if *off+2 > len(data) {
        return "", false
    }
    l := int(binary.BigEndian.Uint16(data[*off : *off+2]))
    *off += 2
    if *off+l > len(data) {
        return "", false
    }
    s := string(data[*off : *off+l])
    *off += l
    return s, true
}

// commitment computes H( salt || "|" || normalizeDomain(domain) ).
func commitment(salt, domain string) [32]byte {
    d := normalizeDomain(domain)
    payload := salt + "|" + d
    return sha256.Sum256([]byte(payload))
}



// decodeFirstUpdatePayload parses:
//   varstring: salt
//   varstring: domain
//   varstring: ipv4
func decodeFirstUpdatePayload(data []byte) (domain string, ipv4 string, ok bool) {
    off := 0

    // salt (we currently ignore it at the DNS layer)
    if _, ok = readVarString(data, &off); !ok {
        return "", "", false
    }

    dom, ok := readVarString(data, &off)
    if !ok {
        return "", "", false
    }

    ip, ok := readVarString(data, &off)
    if !ok {
        return "", "", false
    }

    return normalizeDomain(dom), ip, true
}

// decodeUpdatePayload parses:
//   varstring: domain
//   varstring: ipv4
func decodeUpdatePayload(data []byte) (domain string, ipv4 string, ok bool) {
    off := 0

    dom, ok := readVarString(data, &off)
    if !ok {
        return "", "", false
    }
    ip, ok := readVarString(data, &off)
    if !ok {
        return "", "", false
    }

    return normalizeDomain(dom), ip, true
}

