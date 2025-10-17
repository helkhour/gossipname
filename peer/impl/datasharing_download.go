package impl

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/rs/xid"
	"golang.org/x/xerrors"

	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/types"
)

func (n *node) Download(metahash string) ([]byte, error) {
	if n == nil || n.conf.Storage == nil {
		return nil, xerrors.Errorf("download: nil configuration")
	}
	if metahash == "" {
		return nil, xerrors.Errorf("download: empty metahash")
	}

	blob := n.conf.Storage.GetDataBlobStore()
	if blob == nil {
		return nil, xerrors.Errorf("download: nil blob store")
	}

	// 1) Metafile: local first, else remote
	metaVal := blob.Get(metahash)
	if metaVal == nil {
		dst, err := n.pickCatalogPeer(metahash)
		if err != nil {
			return nil, err
		}
		v, err := n.fetchRemoteOnce(metahash, dst)
		if err != nil {
			return nil, err
		}
		if len(v) == 0 {
			return nil, xerrors.Errorf("download: empty metafile from %s", dst)
		}
		if !hashMatchesKey(v, metahash) {
			return nil, xerrors.Errorf("download: tampered metafile from %s", dst)
		}
		blob.Set(metahash, v)
		metaVal = v
	}

	// 2) Parse metafile into chunk keys
	chunkKeys := strings.Split(string(metaVal), peer.MetafileSep)

	// 3) Fetch chunks sequentially
	out := make([]byte, 0, len(metaVal))
	for _, ck := range chunkKeys {
		if ck == "" {
			continue
		}

		// Local first
		if v := blob.Get(ck); v != nil {
			out = append(out, v...)
			continue
		}

		// Remote fallback
		dst, err := n.pickCatalogPeer(ck)
		if err != nil {
			return nil, xerrors.Errorf("download: no catalog entry for chunk %s", ck)
		}

		v, err := n.fetchRemoteOnce(ck, dst)
		if err != nil {
			n.removeCatalogPeer(ck, dst)
			return nil, err
		}
		if len(v) == 0 {
			n.removeCatalogPeer(ck, dst)
			return nil, xerrors.Errorf("download: empty chunk for %s from %s", ck, dst)
		}
		if !hashMatchesKey(v, ck) {
			n.removeCatalogPeer(ck, dst)
			return nil, xerrors.Errorf("download: tampered chunk %s from %s", ck, dst)
		}

		blob.Set(ck, v)
		out = append(out, v...)
	}

	return out, nil
}

func (n *node) fetchRemoteOnce(key, dst string) ([]byte, error) {
	if n.conf.MessageRegistry == nil {
		return nil, xerrors.Errorf("download: nil message registry")
	}
	// Check we can at least send to dst (forward path)
	if nextHopFor(n, dst) == "" {
		return nil, xerrors.Errorf("download: no route to %s", dst)
	}

	// ---- Backoff parameters with sane floors ----
	I := n.conf.BackoffDataRequest.Initial
	F := n.conf.BackoffDataRequest.Factor
	R := n.conf.BackoffDataRequest.Retry

	// Avoid immediate re-send storms (duplication test):
	if I <= 0 {
		I = 50 * time.Millisecond // minimal positive initial timeout
	}
	if F < 1 {
		F = 1
	}
	if R <= 0 {
		R = 1
	}

	reqID := xid.New().String()
	w := registerDataWait(n, reqID)
	defer stopDataWait(n, reqID)

	req := types.DataRequestMessage{
		RequestID: reqID,
		Key:       key,
	}
	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&req)
	if err != nil {
		return nil, xerrors.Errorf("download: marshal request failed: %v", err)
	}

	timeout := I
	for attempt := uint(0); attempt < R; attempt++ {
		if err := n.Unicast(dst, tmsg); err != nil {
			return nil, xerrors.Errorf("download: send to %s failed: %v", dst, err)
		}

		select {
		case dr, ok := <-w.ch:
			if !ok {
				return nil, xerrors.Errorf("download: waiter closed for %s", key)
			}
			if dr.Key != key {
				return nil, xerrors.Errorf("download: mismatched key in reply (got %s, want %s)", dr.Key, key)
			}
			return dr.Value, nil

		case <-time.After(timeout):
			// Exponential backoff for next attempt (use float factor safely)
			// timeout = timeout * F  (with float)
			next := time.Duration(float64(timeout) * float64(F))
			if next < timeout { // overflow guard
				next = timeout
			}
			timeout = next
		}
	}

	return nil, xerrors.Errorf("download: timeout waiting for %s from %s", key, dst)
}

func hashMatchesKey(val []byte, key string) bool {
	sum := sha256.Sum256(val)
	return hex.EncodeToString(sum[:]) == key
}
