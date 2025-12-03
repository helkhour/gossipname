package impl

import (
	"encoding/hex"
	"fmt"

	"go.dedis.ch/cs438/peer"
	"golang.org/x/xerrors"
)

// Validate the transaction regarding the state of the blockchain
func (n *node) validateStateNameNewTx(tx *peer.Transaction) error {

	key := hex.EncodeToString(tx.NameHash)
	ns := getNameCoinState(n)

	ns.mu.RLock()
	defer ns.mu.RUnlock()

	if _, ok := ns.commitments[key]; ok {
		return fmt.Errorf("commitment already exists")
	}
	if tx.Fee < peer.NameNewFee {
		return xerrors.Errorf("insufficient fee for name_new")
	}
	return nil

}

func (n *node) validateStateNameFirstUpdateTx(tx *peer.Transaction, height uint64) error {

	nameHash := peer.ComputeTxNameHash(tx.DomainName, tx.Salt)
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
	if height < commit.CommitHeight+peer.MinCommitDelay {
		return xerrors.Errorf("Too early reveal")
	}
	if height > commit.CommitHeight+peer.MaxCommitDelay {
		return xerrors.Errorf("Commit expired")
	}

	if tx.Fee < uint64(peer.NameFirstUpdateFee) {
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

func (n *node) validateStateNameUpdateTx(tx *peer.Transaction, height uint64) error {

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
func (n *node) ProcessNameNewEntry(tx *peer.Transaction, commitHeight uint64) error {

	err := setNameNewEntry(n, tx, commitHeight)
	return err
}
func (n *node) ProcessNameFirstUpdatate(tx *peer.Transaction, registerHeight uint64) error {
	err := setNameFirstUpdateEntry(n, tx, registerHeight)
	return err
}
