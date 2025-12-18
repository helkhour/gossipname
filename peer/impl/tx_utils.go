package impl

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/types"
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

// Ensures that blocks are mined as soon as a name_new transaction has been received
// empty blocks are mined until the name_firstUpdate is received to avoid deadlock situation
func (n *node) mineUntilFirstUpdate(tx *types.Transaction) {

	channel := make(chan *types.Transaction)
	hexEncodedHash := hex.EncodeToString(tx.NameHash)
	setfUpdateNotifier(n, hexEncodedHash, channel)
	plog.Info().Msgf("%s: commit key %s", n.conf.Socket.GetAddress(), hexEncodedHash)
	ticker := time.NewTicker(1 * time.Second)

	for {
		select {
		case txF := <-channel:
			plog.Info().Msgf("%s: received first update notification", n.conf.Socket.GetAddress())

			if err := txF.ValidateBasicNameFirstUpdateTx(); err == nil && hexEncodedHash == hex.EncodeToString(txF.NameHash) {
				deletefUpdateNotifier(n, hexEncodedHash)
				return
			}

		case <-ticker.C:

			plog.Info().Msgf("%s: mining empty block", n.conf.Socket.GetAddress())

			blk := n.GetBlockchain().AddBlockWithMiner(nil, n.conf.Socket.GetAddress())
			plog.Info().Msgf("%s: broadcasting empty block for consensus", n.conf.Socket.GetAddress())
			n.broadcastBlock(blk)
		}
	}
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

func (n *node) validateStateNameFirstUpdateTx(tx *types.Transaction) error {

	nameHash := types.ComputeTxNameHash(tx.DomainName, tx.Salt)
	nameHashHex := hex.EncodeToString(nameHash)

	ns := getNameCoinState(n)
	ns.mu.RLock()
	defer ns.mu.RUnlock()

	commit, ok := ns.commitments[nameHashHex]
	height := n.GetBlockchain().LastBlock().Index

	if !ok {
		return xerrors.Errorf("commitment does not exists")
	}
	if n.GetTxOwner(tx) != commit.FromOwner {
		return xerrors.Errorf("name_new: sender is not owner")
	}
	//Ensure we have waited MinCommitDelay before reveal
	plog.Info().Int("height", int(height)).Int("commit height", int(commit.CommitHeight)).Msg("height report")

	if uint64(height) < commit.CommitHeight+types.MinCommitDelay {
		return xerrors.Errorf(" 1 Too early reveal")
	}
	if uint64(height) > commit.CommitHeight+types.MaxCommitDelay {
		return xerrors.Errorf("Commit expired")
	}

	if tx.Fee < uint64(types.NameFirstUpdateFee) {
		return xerrors.Errorf("insufficient Fee for name_firstupdate")
	}
	d, ok := ns.domains[tx.DomainName]

	if ok {
		// Domain exists - check if it's expired
		if isDomainExpired(d, uint64(height)) {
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
func (n *node) waitBlocks(tx *types.Transaction) error {
	// Wait for MinCommitDelay blocks to be mined (prevents frontrunning)
	// Use polling with timeout to avoid infinite blocking
	// Wait for commitment to be valid

	err := n.waitCommit(tx.NameHash)

	go func() {
		n.mineUntilFirstUpdate(tx)
	}()

	if err != nil {
		plog.Err(err).Msg("Commit was not validated")
		return err
	}
	ns := getNameCoinState(n)
	// Get the height to which the transaction has been registered
	ns.mu.Lock()
	commit := ns.commitments[hex.EncodeToString(tx.NameHash)]
	ns.mu.Unlock()
	targetHeight := int(commit.CommitHeight) + int(types.MinCommitDelay)

	timeout := time.After(30 * time.Second) // 30 second timeout
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	plog.Info().
		Str("peer", n.conf.Socket.GetAddress()).
		Msg("waiting")
	for {
		select {
		case <-timeout:
			// Timeout reached - proceed anyway (for testing/development)
			plog.Warn().
				Int("registered_at", int(commit.CommitHeight)).
				Int("current", n.GetBlockchain().LastBlock().Index).
				Int("target", targetHeight).
				Msg("waitBlocks timeout - proceeding with name_firstupdate")
			return xerrors.Errorf("timeout: blockchain is growing")
		case <-ticker.C:
			currentHeight := n.GetBlockchain().LastBlock().Index
			plog.Info().Msgf("%s. curr h: %d, target h: %d", n.conf.Socket.GetAddress(), currentHeight, targetHeight)
			if currentHeight >= targetHeight {
				plog.Info().
					Int("registered_at", int(commit.CommitHeight)).
					Int("current", currentHeight).
					Msg("waited sufficient blocks for commit-reveal")
				return nil
			}
		}
	}
}
func (n *node) waitCommit(hash []byte) error {
	commitChan := make(chan *types.Transaction)
	setNameNewNotifier(n, hex.EncodeToString(hash), commitChan)

	timeout := 10 * time.Second

	for {
		select {
		case txNameNew := <-commitChan:
			err := txNameNew.ValidateBasicNameNewTx()
			if err != nil {
				plog.Info().Msg("not expected tx")
				continue
			}
			if hex.EncodeToString(txNameNew.NameHash) == hex.EncodeToString(hash) {
				deleteNameNewNotifier(n, hex.EncodeToString(hash))
				return nil
			}
		case <-time.After(timeout):
			return xerrors.Errorf("Commit never validated")
		}
	}

}
