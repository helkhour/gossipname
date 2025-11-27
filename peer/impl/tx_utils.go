package impl

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"golang.org/x/xerrors"
)

// Validate the format of transaction
func (tx *Transaction) validateBasicNameNewTx() error {

	if tx.Type != TxNameNew {
		return xerrors.Errorf("Not a name_new tx")
	}

	//required field
	if len(tx.NameHash) == 0 {
		return xerrors.Errorf("name_new must include NameHash")
	}
	if tx.FromOwner == "" {
		return xerrors.Errorf("name_new must include FromOwner")
	}

	if len(tx.Signature) == 0 {
		return xerrors.Errorf("name_new must include Signature")
	}

	//forbidden fields
	if tx.DomainName != "" {
		return xerrors.Errorf("name_new must NOT include domain name")
	}
	if tx.Value != "" {
		return xerrors.Errorf("name_new must NOT include value")
	}
	if len(tx.Salt) != 0 {
		return xerrors.Errorf("name_new must Not include Salt")
	}
	if tx.ToOwner != "" {
		return xerrors.Errorf("Name_new must NOT include ToOwner")
	}

	return nil
}
func (tx *Transaction) validateBasicNameFirstUpdateTx() error {

	if tx.Type != TxNameFirstUpdate {
		return xerrors.Errorf("Not a name_firstupdate tx")
	}

	//required field
	if tx.DomainName == "" {
		return xerrors.Errorf("name_firstupdate must include Domain Name")
	}
	if len(tx.Salt) == 0 {
		return xerrors.Errorf("name_firstupdate must include Salt")
	}
	if len(tx.Signature) == 0 {
		return xerrors.Errorf("name_firstupdate must include Signature")
	}
	if tx.Fee < uint64(NameFirstUpdateFee) {
		return xerrors.Errorf("name_firstupdate insufficient fee")
	}
	if len(tx.Value) == 0 {
		return xerrors.Errorf("name_firstupdate doesn't link domain to metadata")
	}
	hash := ComputeNameHash(tx.DomainName, tx.Salt)

	if string(tx.NameHash) != string(hash) {
		return xerrors.Errorf("namefirstupdate wrong hash")
	}

	return nil
}

func (tx *Transaction) validateBasicNameUpdateTx() error {

	if tx.Type != TxNameUpdate {
		return xerrors.Errorf("Not a name_update tx")
	}

	if len(tx.Signature) == 0 {
		return xerrors.Errorf("name_update must include Signature")
	}
	return nil
}

// Validate the transaction regarding the state of the blockchain
func (ns *NameCoinState) validateStateNameNewTx(tx *Transaction) error {

	key := hex.EncodeToString(tx.NameHash)

	ns.mu.RLock()
	defer ns.mu.RUnlock()
	if _, ok := ns.commitments[key]; ok {
		return fmt.Errorf("commitment already exists")
	}
	if tx.Fee < NameNewFee {
		return xerrors.Errorf("insufficient fee for name_new")
	}
	return nil

}

func (ns *NameCoinState) validateStateNameFirstUpdateTx(tx *Transaction, height uint64) error {

	nameHash := ComputeNameHash(tx.DomainName, tx.Salt)
	nameHashHex := hex.EncodeToString(nameHash)

	ns.mu.RLock()
	defer ns.mu.RUnlock()

	commit, ok := ns.commitments[nameHashHex]

	if !ok {
		return xerrors.Errorf("commitment does not exists")
	}
	if tx.GetOwner() != commit.FromOwner {
		return xerrors.Errorf("name_new: sender is not owner")
	}
	//Ensure we have waited MinCommitDelay before reveal
	if height < commit.CommitHeight+MinCommitDelay {
		return xerrors.Errorf("Too early reveal")
	}
	if height > commit.CommitHeight+MaxCommitDelay {
		return xerrors.Errorf("Commit expired")
	}

	if tx.Fee < uint64(NameFirstUpdateFee) {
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

func (ns *NameCoinState) validateStateNameUpdateTx(tx *Transaction, height uint64) error {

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

func ComputeNameHash(domain string, salt []byte) []byte {
	h := sha256.New()

	// Write salt bytes
	h.Write(salt)

	// Write domain name bytes
	h.Write([]byte(domain))

	return h.Sum(nil)
}

func isDomainExpired(d *domainEntry, height uint64) bool {

	return height >= d.ExpireHeight
}
