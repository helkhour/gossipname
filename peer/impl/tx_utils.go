package impl

import (
	"encoding/hex"
	"time"
	"fmt"
	"bytes"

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
func encodeNamecoinTxToBlockTx(tx *types.Transaction) *blockchain.Transaction {
    var op byte
    switch tx.Type {
    case types.TxNameNew:
        op = 0 // DomainTxNameNew
    case types.TxNameFirstUpdate:
        op = 1 // DomainTxNameFirstUpdate
    case types.TxNameUpdate:
        op = 2 // DomainTxNameUpdate
    default:
        return nil
    }

    buf := &bytes.Buffer{}
    buf.WriteByte(op)

    // name_firstupdate / name_update carry domain + value (used as IPv4 in DNS)
    if tx.Type == types.TxNameFirstUpdate || tx.Type == types.TxNameUpdate {
        buf.WriteString(tx.DomainName)
        buf.WriteByte(0) // separator
        buf.WriteString(tx.Value)
    }

    return blockchain.NewTransaction(buf.Bytes())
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
		return xerrors.Errorf("domain %s already in use", tx.DomainName)
	}
	if ok && isDomainExpired(d, height) {
		return xerrors.Errorf("domain expired")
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
	// This blocks until enough block are registered,
	// Currently when trying to register the first block,
	// it will then loop forever as no block can be registered
	registeredHeight := n.GetBlockchain().LastBlock().Index
	for registeredHeight+int(types.MinCommitDelay) > n.GetBlockchain().LastBlock().Index {

	}
}
