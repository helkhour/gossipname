package blockchain

import "bytes"

// IsValid verifies the integrity of the blockchain by checking block linkage and proof-of-work.
func (bc *Blockchain) IsValid() bool {
	if len(bc.Blocks) == 0 { return false}

	for i := 1; i < len(bc.Blocks); i++ {
		prev := bc.Blocks[i-1]
		curr := bc.Blocks[i]

		if curr.Index != prev.Index+1 { return false }

		if !bytes.Equal(curr.PrevHash, prev.Hash) { return false }

		hashField := curr.Hash
		computed := curr.ComputeHash()

		if !bytes.Equal(computed, hashField) { return false }

		// Use the block's difficulty for validation
		difficulty := curr.Difficulty
		if difficulty <= 0 {
			difficulty = defaultDifficulty
		}
		if !isValidHash(hashField, difficulty) { return false }
	}

	return true
}
