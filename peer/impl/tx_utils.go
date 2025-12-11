package impl

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"go.dedis.ch/cs438/types"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"golang.org/x/xerrors"
)

func (n *node) miningLoop(stop <-chan struct{}, interval time.Duration) {
    t := time.NewTicker(interval)
    defer t.Stop()

    for {
        select {
        case <-stop:
            return
        case <-t.C:
            n.MinePendingBlock()
        }
    }
}

// encode a Namecoin-style transaction into a PoW blockchain.Transaction
// Uses JSON encoding to match what dns.go expects when parsing blocks
func encodeNamecoinTxToBlockTx(tx *types.Transaction) *blockchain.Transaction {
	if tx == nil {
		return nil
	}

	// Encode as JSON to match the format expected by dns.go's extractDomainTxsFromBlock
	// This ensures consistency between transaction creation and parsing
	data, err := json.Marshal(tx)
	if err != nil {
		plog.Warn().Err(err).Msg("failed to marshal transaction to JSON")
		return nil
	}

	return blockchain.NewTransaction(data)
}

// Validate the transaction regarding the state of the blockchain
func (n *node) validateStateNameNewTx(tx *types.Transaction) error {

	key := hex.EncodeToString(tx.NameHash)
	ns := getNameCoinState(n)

	ns.mu.RLock()
	defer ns.mu.RUnlock()

	if _, ok := ns.commitments[key]; ok {
		return fmt.Errorf("commitment already exists")
	}
	if tx.Fee < types.NameNewFee {
		return xerrors.Errorf("insufficient fee for name_new")
	}
	return nil

}

func (n *node) validateStateNameFirstUpdateTx(tx *types.Transaction, height uint64) error {

	nameHash := types.ComputeTxNameHash(tx.DomainName, tx.Salt)
	nameHashHex := hex.EncodeToString(nameHash)

	ns := getNameCoinState(n)
	ns.mu.RLock()
	defer ns.mu.RUnlock()

	commit, ok := ns.commitments[nameHashHex]

	if !ok {
		return xerrors.Errorf("commitment does not exists")
	}
	if n.GetTxOwner(tx) != commit.FromOwner {
		return xerrors.Errorf("name_new: sender is not owner")
	}
	//Ensure we have waited MinCommitDelay before reveal
	if height < commit.CommitHeight+types.MinCommitDelay {
		return xerrors.Errorf("Too early reveal")
	}
	if height > commit.CommitHeight+types.MaxCommitDelay {
		return xerrors.Errorf("Commit expired")
	}

	if tx.Fee < uint64(types.NameFirstUpdateFee) {
		return xerrors.Errorf("insufficient Fee for name_firstupdate")
	}
	d, ok := ns.domains[tx.DomainName]

	if ok {
		// Domain exists - check if it's expired
		if isDomainExpired(d, height) {
			// Domain is expired, allow re-registration
			return nil
		}
		// Domain exists and is not expired - cannot register
		return xerrors.Errorf("domain %s already in use", tx.DomainName)
	}

	return nil

}

func (n *node) validateStateNameUpdateTx(tx *types.Transaction, height uint64) error {

	ns := getNameCoinState(n)
	ns.mu.RLock()
	defer ns.mu.RUnlock()

	d, ok := ns.domains[tx.DomainName]

	if !ok {
		return xerrors.Errorf("Domain does not exists")
	}
	if tx.FromOwner != d.Owner {
		return xerrors.Errorf("name_update: sender is not owner")
	}
	if height > d.ExpireHeight {
		return xerrors.Errorf("name_update: domain expired")
	}

	return nil

}

func isDomainExpired(d *domainEntry, height uint64) bool {

	return height >= d.ExpireHeight
}
func (n *node) EmbedTxMsg(tx *types.Transaction) error {
	// Create a transport MSG from transaction
	//transportMSG := n.conf.MessageRegistry.MarshalMessage()
	return nil
}
func (n *node) waitBlocks() {
	// Wait for MinCommitDelay blocks to be mined (prevents frontrunning)
	// Use polling with timeout to avoid infinite blocking
	registeredHeight := n.GetBlockchain().LastBlock().Index
	targetHeight := registeredHeight + int(types.MinCommitDelay)
	
	timeout := time.After(30 * time.Second) // 30 second timeout
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	
	for {
		select {
		case <-timeout:
			// Timeout reached - proceed anyway (for testing/development)
			plog.Warn().
				Int("registered_at", registeredHeight).
				Int("current", n.GetBlockchain().LastBlock().Index).
				Int("target", targetHeight).
				Msg("waitBlocks timeout - proceeding with name_firstupdate")
			return
		case <-ticker.C:
			currentHeight := n.GetBlockchain().LastBlock().Index
			if currentHeight >= targetHeight {
				plog.Info().
					Int("registered_at", registeredHeight).
					Int("current", currentHeight).
					Msg("waited sufficient blocks for commit-reveal")
				return
			}
		}
	}
}
