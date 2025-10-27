package impl

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
	"bytes"

	"github.com/rs/xid"
	"golang.org/x/xerrors"

	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/types"
	"go.dedis.ch/cs438/storage"
)


func (n *node) Download(metahash string) ([]byte, error) {
	if err := n.validateDownloadInputs(metahash); err != nil {
		return nil, err
	}

	blob := n.conf.Storage.GetDataBlobStore()

	// 1) Load metafile (local-first, else remote with integrity check)
	metaVal, err := n.loadMetafile(blob, metahash)
	if err != nil { return nil, err }

	// 2) Parse metafile into chunk keys
	chunkKeys := n.parseMetafile(metaVal)

	// 3) Fetch chunks (local-first, else remote with integrity + peer pruning)
	buf := bytes.NewBuffer(make([]byte, 0, len(metaVal)))
	for _, ck := range chunkKeys {
		if ck == "" { continue }
		chunk, err := n.loadChunk(blob, ck)
		if err != nil { return nil, err }
		buf.Write(chunk)
	}

	return buf.Bytes(), nil
}

// --- helpers ---

func (n *node) validateDownloadInputs(metahash string) error {
	if n == nil || n.conf.Storage == nil {
		return xerrors.Errorf("no configuration for download")
	}
	if metahash == "" {
		return xerrors.Errorf("no metahash for download")
	}
	if n.conf.Storage.GetDataBlobStore() == nil {
		return xerrors.Errorf("no blob store for download")
	}
	return nil
}

func (n *node) loadMetafile(blob storage.Store, metahash string) ([]byte, error) {
	if v := blob.Get(metahash); v != nil { return v, nil }

	dst, err := n.pickCatalogPeer(metahash)
	if err != nil { return nil, err }

	v, err := n.fetchRemoteOnce(metahash, dst)
	if err != nil { return nil, err }
	if len(v) == 0 {
		return nil, xerrors.Errorf("empty metafile (download)from %s", dst)
	}
	if !hashMatchesKey(v, metahash) {
		return nil, xerrors.Errorf("tampered metafile (download) from %s", dst)
	}

	blob.Set(metahash, v)
	return v, nil
}

func (n *node) parseMetafile(meta []byte) []string {
	return strings.Split(string(meta), peer.MetafileSep)
}

func (n *node) loadChunk(blob storage.Store, chunkKey string) ([]byte, error) {
	// Local-first
	if v := blob.Get(chunkKey); v != nil {
		return v, nil
	}

	// Remote fallback
	dst, err := n.pickCatalogPeer(chunkKey)
	if err != nil {
		return nil, xerrors.Errorf("download: no catalog entry for chunk %s", chunkKey)
	}

	v, err := n.fetchRemoteOnce(chunkKey, dst)
	if err != nil {
		n.removeCatalogPeer(chunkKey, dst)
		return nil, err
	}
	if len(v) == 0 {
		n.removeCatalogPeer(chunkKey, dst)
		return nil, xerrors.Errorf("download: empty chunk for %s from %s", chunkKey, dst)
	}
	if !hashMatchesKey(v, chunkKey) {
		n.removeCatalogPeer(chunkKey, dst)
		return nil, xerrors.Errorf("download: tampered chunk %s from %s", chunkKey, dst)
	}

	blob.Set(chunkKey, v)
	return v, nil
}

func (n *node) fetchRemoteOnce(key, dst string) ([]byte, error) {
	if n.conf.MessageRegistry == nil {
		return nil, xerrors.Errorf("no message registry")
	}
	// Check we can at least send to dst
	if nextHopFor(n, dst) == "" { return nil, xerrors.Errorf("download: no route to %s", dst) }

	I := n.conf.BackoffDataRequest.Initial
	F := n.conf.BackoffDataRequest.Factor
	R := n.conf.BackoffDataRequest.Retry

	// Avoid immediate re-send storms (for duplication test):
	if I <= 0 { I = 50 * time.Millisecond }
	if F < 1 { F = 1 }
	if R <= 0 { R = 1 }

	reqID := xid.New().String()
	w := registerDataWait(n, reqID)
	defer stopDataWait(n, reqID)

	req := types.DataRequestMessage{
		RequestID: reqID,
		Key:       key,
	}
	tmsg, err := n.conf.MessageRegistry.MarshalMessage(&req)
	if err != nil {
		return nil, xerrors.Errorf("marshal request failed: %v", err)
	}

	timeout := I
	for attempt := uint(0); attempt < R; attempt++ {
		if err := n.Unicast(dst, tmsg); err != nil {
			return nil, xerrors.Errorf("send to %s failed: %v", dst, err)
		}

		select {
		case dr, ok := <-w.ch:
			if !ok {
				return nil, xerrors.Errorf("waiter closed in download for %s", key)
			}
			if dr.Key != key {
				return nil, xerrors.Errorf("mismatched key in reply in download (got %s, want %s)", dr.Key, key)
			}
			return dr.Value, nil

		case <-time.After(timeout):
			// Exponential backoff for next attempt 
			// timeout = timeout * F  (with float)
			next := time.Duration(float64(timeout) * float64(F))
			if next < timeout { next = timeout }
			timeout = next
		}
	}

	return nil, xerrors.Errorf("timeout waiting for download %s from %s", key, dst)
}

func hashMatchesKey(val []byte, key string) bool {
	sum := sha256.Sum256(val)
	return hex.EncodeToString(sum[:]) == key
}
