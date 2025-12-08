package impl

import (
"time"

	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/peer/impl/dns"
	"go.dedis.ch/cs438/types"
)

// node implements peer.Peer
type node struct {
	peer.Peer
	conf      peer.Configuration
	bc        *blockchain.Blockchain
	dnsState  *dns.DNSState
	dnsServer *dns.DNSServer
}

// NewPeer creates a new peer.
func NewPeer(conf peer.Configuration) peer.Peer {
	return &node{
		conf: conf,
	}
}

// GetBlockchain exposes the local blockchain instance.
func (n *node) GetBlockchain() *blockchain.Blockchain {
	if n.bc == nil {
		n.bc = blockchain.NewBlockchain()
	}

	return n.bc
}


func (n *node) StartDNS(addr string) {
    // Build DNS state from the blockchain
    state := n.getDNSState()
    if n.dnsServer == nil {
        n.dnsServer = dns.NewDNSServer(state, addr)
    }

    go func() {
        if err := n.dnsServer.Start(); err != nil {
            plog.Warn().Msgf("DNS server error: %v", err)
        }
    }()
}


// Lazily build DNSState from the current chain.
func (n *node) getDNSState() *dns.DNSState {
	if n.dnsState == nil {
		n.dnsState = dns.NewDNSStateFromBlockchain(n.GetBlockchain())
	}
	return n.dnsState
}

// MineBlock appends a block *and* updates the DNS view.
func (n *node) MineBlock(txs []*blockchain.Transaction) *blockchain.Block {
	blk := n.GetBlockchain().AddBlock(txs)
	if n.dnsState != nil {
		n.dnsState.ApplyBlock(blk) // incremental update
	}
	return blk
}

func (n *node) MinePendingBlock() *blockchain.Block {
    ps := getPendingTxState(n)

    // 1) Grab and clear pending txs atomically
    ps.mu.Lock()
    if len(ps.txs) == 0 {
        ps.mu.Unlock()
        return nil
    }
    txs := make([]*types.Transaction, len(ps.txs))
    copy(txs, ps.txs)
    ps.txs = nil
    ps.mu.Unlock()

    bc := n.GetBlockchain()
    currHeight := uint64(bc.LastBlock().Index)

    var accepted []*types.Transaction

    // 2) Validate & apply each tx on the NameCoinState, using height = currHeight+1
    for _, tx := range txs {
        if tx == nil {
            continue
        }

        if err := tx.ValidateFormatTx(); err != nil {
            plog.Warn().Err(err).Msg("dropping tx: invalid format")
            continue
        }
        if err := n.ValidateStateTx(tx, currHeight+1); err != nil {
            plog.Warn().Err(err).Msg("dropping tx: invalid state")
            continue
        }

        // Now mutate NameCoinState based on type.
        switch tx.Type {
        case types.TxNameNew:
            if err := setNameNewEntry(n, tx, currHeight+1); err != nil {
                plog.Warn().Err(err).Msg("failed to apply name_new")
                continue
            }

        case types.TxNameFirstUpdate:
            if err := setNameFirstUpdateEntry(n, tx, currHeight+1); err != nil {
                plog.Warn().Err(err).Msg("failed to apply name_firstupdate")
                continue
            }
            // remove commitment; reveal done
            deleteCommitEntry(n, tx.NameHash)

        case types.TxNameUpdate:
            updateDomain(n, tx.DomainName, tx.Value, currHeight+1)

        default:
            plog.Warn().Msgf("unknown tx type %d", tx.Type)
            continue
        }

        accepted = append(accepted, tx)
    }

    if len(accepted) == 0 {
        return nil
    }

    // 3) Map accepted Namecoin txs to blockchain.Transaction
    var blkTxs []*blockchain.Transaction
    for _, ntx := range accepted {
        btx := encodeNamecoinTxToBlockTx(ntx)
        if btx != nil {
            blkTxs = append(blkTxs, btx)
        }
    }

    if len(blkTxs) == 0 {
        return nil
    }

    // 4) Mine and append the block (also updates DNSState via MineBlock())
    start := time.Now()
    blk := n.MineBlock(blkTxs)
    plog.Info().
        Int("height", blk.Index).
        Int("ntxs", len(blk.Transactions)).
        Dur("pow_time", time.Since(start)).
        Msg("mined Namecoin block")

    return blk
}
