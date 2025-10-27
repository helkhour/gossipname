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
	const maxFileSize = 2 * 1024 * 1024 // 2 MiB
	if n == nil || n.conf.Storage == nil { return "", xerrors.Errorf("no storage in upload") }
	blob := n.conf.Storage.GetDataBlobStore()
	if blob == nil { return "", xerrors.Errorf("no blob store in upload") }

	chunkSize := int(n.conf.ChunkSize)
	if chunkSize <= 0 { return "", xerrors.Errorf("upload ! invalid chunk size %d", chunkSize) }

	br := bufio.NewReader(r)
	var chunkHashes []string
	total := 0

	for {
		buf := make([]byte, chunkSize)
		nRead, err := io.ReadFull(br, buf)

		// EOF with nothing read: we're done (no new chunk)
		if err == io.EOF && nRead == 0 { break }
		// Any other error is fatal
		if err != nil && err != io.ErrUnexpectedEOF {
			return "", xerrors.Errorf("upload: read error: %w", err)
		}
		// Safety: if nothing was read, stop
		if nRead == 0 { break }

		chunk := buf[:nRead]
		total += nRead
		if total > maxFileSize { return "", xerrors.Errorf("file is too large (%d bytes > 2MiB)", total) }

		sum := sha256.Sum256(chunk)
		key := hex.EncodeToString(sum[:])

		// Store chunk 
		blob.Set(key, chunk)
		chunkHashes = append(chunkHashes, key)

		if err == io.ErrUnexpectedEOF { break }
	}

	if len(chunkHashes) == 0 { return "", xerrors.Errorf("upload: empty data") }

	metafileValue := strings.Join(chunkHashes, peer.MetafileSep)
	msum := sha256.Sum256([]byte(metafileValue))
	metaKey := hex.EncodeToString(msum[:])

	blob.Set(metaKey, []byte(metafileValue))
	
	return metaKey, nil
}
