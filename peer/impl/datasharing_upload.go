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
		nRead, readErr := io.ReadFull(br, buf)
		
		chunk := buf[:nRead]
		total += nRead
		if total > 2*1024*1024 { // 2 MiB cap
			return "", xerrors.Errorf("upload: file too large (%d bytes > 2MiB)", total)
		}

		sum := sha256.Sum256(chunk)
		key := hex.EncodeToString(sum[:])

		// NOTE: blob.Set returns no value in this codebase.
		blob.Set(key, chunk)

		chunkHashes = append(chunkHashes, key)
		if readErr == io.ErrUnexpectedEOF {
			break
		}
	}

	if len(chunkHashes) == 0 {
		return "", xerrors.Errorf("upload: empty data")
	}

	metafileValue := strings.Join(chunkHashes, peer.MetafileSep)
	msum := sha256.Sum256([]byte(metafileValue))
	metaKey := hex.EncodeToString(msum[:])

	// Also no return value here.
	blob.Set(metaKey, []byte(metafileValue))

	return metaKey, nil
}
