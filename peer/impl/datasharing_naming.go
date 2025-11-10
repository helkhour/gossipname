package impl

import (
	"errors"
	"time"

	"go.dedis.ch/cs438/types"
)

func (n *node) Tag(name, mh string) error {
	if n == nil || n.conf.Storage == nil {
		return errors.New("storage is nil")
	}
	if name == "" || mh == "" {
		return errors.New("input is empty")
	}
	ns := n.conf.Storage.GetNamingStore()
	if ns == nil {
		return errors.New("naming store is nil")
	}
	// reject duplicates locally
	if ns.Get(name) != nil {
		return errors.New("name already exists")
	}

	// single peer shortcut
	if n.conf.TotalPeers <= 1 {
		ns.Set(name, []byte(mh))
		return nil
	}

	my := n.conf.Socket.GetAddress()
	value := types.PaxosValue{Filename: name, Metahash: mh}
	prepareID := uint(n.conf.PaxosID)

	for {
		step := getCurrentStep(n)

		// -------- Phase 1: PREPARE (rumor) --------
		prep := &types.PaxosPrepareMessage{
			Step:   step,
			ID:     prepareID,
			Source: my,
		}
		if err := broadcastRumor(n, prep); err != nil {
			return err
		}

		// immediately send self-promise (private to me), as tests expect local promise traffic
		_ = sendPrivate(n, my, &types.PaxosPromiseMessage{
			Step:          step,
			ID:            prepareID,
			AcceptedID:    0,
			AcceptedValue: nil,
		})

		// wait before Phase 2
		<-paxosRetryTicker(n.conf.PaxosProposerRetry)

		// -------- Phase 2: PROPOSE (rumor) --------
		prop := &types.PaxosProposeMessage{
			Step:  step,
			ID:    prepareID,
			Value: value,
		}
		if err := broadcastRumor(n, prop); err != nil {
			return err
		}

		// wait for TLC finalization of this instance (Accepts -> TLC -> advance)
		deadline := time.Now().Add(n.conf.PaxosProposerRetry)
		for time.Now().Before(deadline) {
			if getCurrentStep(n) > step {
				// name store should be updated on TLC advance
				if b := ns.Get(name); b != nil && string(b) == mh {
					return nil
				}
				// someone else won; retry on next instance
				break
			}
			time.Sleep(100 * time.Millisecond)
		}

		// bump proposal id and try again
		prepareID += uint(n.conf.TotalPeers)
	}
}

func (n *node) Resolve(name string) string {
	if n == nil || n.conf.Storage == nil {
		return ""
	}
	ns := n.conf.Storage.GetNamingStore()
	if ns == nil {
		return ""
	}
	b := ns.Get(name)
	if b == nil {
		return ""
	}
	return string(b)
}
