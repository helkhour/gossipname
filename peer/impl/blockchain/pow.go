package blockchain

const defaultDifficulty = 2 // Default difficulty if not specified

// Mine performs a simple proof-of-work search updating the block hash and nonce.
// Uses the block's Difficulty field to determine target leading zeros.
func (b *Block) Mine() {
	b.Nonce = 0
	
	// Use default difficulty if not set
	if b.Difficulty <= 0 {
		b.Difficulty = defaultDifficulty
	}

	for {
		hash := b.ComputeHash()
		if isValidHash(hash, b.Difficulty) { 
			b.Hash = hash
			return 
		}
		b.Nonce++
	}
}

// isValidHash checks whether the hash meets the difficulty target.
// difficulty specifies the number of leading zero bytes required.
func isValidHash(hash []byte, difficulty int) bool {
	if difficulty <= 0 {
		difficulty = defaultDifficulty
	}
	
	if len(hash) < difficulty { 
		return false 
	}

	for i := 0; i < difficulty; i++ { 
		if hash[i] != 0 { 
			return false 
		} 
	}

	return true
}
