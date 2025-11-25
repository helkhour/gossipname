package blockchain

const targetLeadingZeros = 2

// Mine performs a simple proof-of-work search updating the block hash and nonce.
func (b *Block) Mine() {
	b.Nonce = 0

	for {
		hash := b.ComputeHash()
		if isValidHash(hash) {
			b.Hash = hash
			return
		}

		b.Nonce++
	}
}

// isValidHash checks whether the hash meets the difficulty target.
func isValidHash(hash []byte) bool {
	if len(hash) < targetLeadingZeros {
		return false
	}

	for i := 0; i < targetLeadingZeros; i++ {
		if hash[i] != 0 {
			return false
		}
	}

	return true
}
