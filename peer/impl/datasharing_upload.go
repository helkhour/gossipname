package impl

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"

	"golang.org/x/xerrors"
	"go.dedis.ch/cs438/peer"
)

func (n *node) Upload(r io.Reader) (string, error) {
	if n == nil || n.conf.Storage == nil {
		return "", xerrors.Errorf("upload: nil storage")
	}
	blob := n.conf.Storage.GetDataBlobStore()
	if blob == nil {
		return "", xerrors.Errorf("upload: nil blob store")
	}

	chunkSize := int(n.conf.ChunkSize)
	if chunkSize <= 0 {
		return "", xerrors.Errorf("upload: invalid chunk size %d", chunkSize)
	}

	br := bufio.NewReader(r)
	var chunkHashes []string
	total := 0

	for {
		buf := make([]byte, chunkSize)
		nRead, err := io.ReadFull(br, buf)

		// EOF with nothing read: we're done (no new chunk)
		if err == io.EOF && nRead == 0 {
			break
		}
		// Any other non-nil error that's not the "last partial chunk" is fatal
		if err != nil && err != io.ErrUnexpectedEOF {
			return "", xerrors.Errorf("upload: read error: %w", err)
		}
		// Safety: if nothing was read, stop
		if nRead == 0 {
			break
		}

		chunk := buf[:nRead]
		total += nRead
		if total > 2*1024*1024 {
			return "", xerrors.Errorf("upload: file too large (%d bytes > 2MiB)", total)
		}

		sum := sha256.Sum256(chunk)
		key := hex.EncodeToString(sum[:])

		// Store chunk (no return value)
		blob.Set(key, chunk)
		chunkHashes = append(chunkHashes, key)

		// Last partial chunk: process it (above) then stop
		if err == io.ErrUnexpectedEOF {
			break
		}
	}

	if len(chunkHashes) == 0 {
		return "", xerrors.Errorf("upload: empty data")
	}

	metafileValue := strings.Join(chunkHashes, peer.MetafileSep)
	msum := sha256.Sum256([]byte(metafileValue))
	metaKey := hex.EncodeToString(msum[:])

	blob.Set(metaKey, []byte(metafileValue))
	return metaKey, nil
}
