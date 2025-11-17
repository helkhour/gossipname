package impl

// AI-assited for HW3 debugging and commenting
import (
	"errors"
	"time"
	"go.dedis.ch/cs438/storage"
	"go.dedis.ch/cs438/types"
)

func (n *node) Tag(name, mh string) error {
	if err := n.validateTagInputs(name, mh); err != nil {
		return err
	}
	ns := n.conf.Storage.GetNamingStore()
	if err := ensureNamingStoreReady(ns, name); err != nil {
		return err
	}
	// single peer shortcut
	if n.conf.TotalPeers <= 1 {
		ns.Set(name, []byte(mh))
		return nil
	}

	return n.runTagConsensus(ns, name, mh)
}

func (n *node) Resolve(name string) string {
	if n == nil || n.conf.Storage == nil {	return "" }
	ns := n.conf.Storage.GetNamingStore()
	if ns == nil { return "" }
	b := ns.Get(name)
	if b == nil { return "" }
	return string(b)
}

func (n *node) validateTagInputs(name, mh string) error {
	if n == nil || n.conf.Storage == nil {
		return errors.New("storage is nil")
	}
	if name == "" || mh == "" {
		return errors.New("input is empty")
	}
	return nil
}

func ensureNamingStoreReady(ns storage.Store, name string) error {
	if ns == nil {
		return errors.New("naming store is nil")
	}
	if ns.Get(name) != nil {
		return errors.New("name already exists")
	}
	return nil
}

func (n *node) runTagConsensus(ns storage.Store, name, mh string) error {
	value := types.PaxosValue{Filename: name, Metahash: mh}
	prepareID := uint(n.conf.PaxosID)

	for {
		step := getCurrentStep(n)
		if err := n.proposeTagValue(step, prepareID, value); err != nil {
			return err
		}
		if n.waitForTagConsensus(ns, name, mh, step) {
			return nil
		}
		prepareID += uint(n.conf.TotalPeers)
	}
}
func (n *node) proposeTagValue(step, prepareID uint, value types.PaxosValue) error {
	startPromiseRound(n, step, prepareID, value)
	prep := &types.PaxosPrepareMessage{
		Step:   step,
		ID:     prepareID,
		Source: n.conf.Socket.GetAddress(),
	}
	return broadcastRumor(n, prep)
}

func (n *node) waitForTagConsensus(ns storage.Store, name, mh string, step uint) bool {
	retry := n.conf.PaxosProposerRetry
	if retry <= 0 {
		retry = 2 * time.Second
	}
	deadline := time.Now().Add(retry)
	for time.Now().Before(deadline) {
		if getCurrentStep(n) > step {
			if b := ns.Get(name); b != nil && string(b) == mh {
				return true
			}
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}
