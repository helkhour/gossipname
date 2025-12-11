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
	// Broadcast the new block to neighbors for longest chain consensus
	n.broadcastBlock(blk)
	return blk
}

// broadcastBlock broadcasts a newly mined block to all neighbors
func (n *node) broadcastBlock(blk *blockchain.Block) {
	if blk == nil {
		return
	}

	// Convert blockchain.Block to types.BlockData
	bd := convertBlockToBlockData(blk)
	if bd == nil {
		return
	}

	blockMsg := &types.BlockMsg{Block: *bd}
	msg, err := n.conf.MessageRegistry.MarshalMessage(blockMsg)
	if err != nil {
		plog.Warn().Err(err).Msg("failed to marshal block message")
		return
	}

	// Broadcast to all neighbors
	n.Broadcast(msg)
}

// convertBlockToBlockData converts blockchain.Block to types.BlockData
func convertBlockToBlockData(b *blockchain.Block) *types.BlockData {
	if b == nil {
		return nil
	}

	txs := make([]types.BlockTransaction, len(b.Transactions))
	for i, tx := range b.Transactions {
		if tx != nil {
			txs[i] = types.BlockTransaction{
				ID:   tx.ID,
				Data: tx.Data,
			}
		}
	}

	return &types.BlockData{
		Index:        b.Index,
		Timestamp:    b.Timestamp,
		PrevHash:     b.PrevHash,
		Hash:         b.Hash,
		Nonce:        b.Nonce,
		Transactions: txs,
	}
}

// rebuildStateFromBlockchain rebuilds all state (DNS, NameCoin, Tokens) from the blockchain
func (n *node) rebuildStateFromBlockchain(bc *blockchain.Blockchain) {
	if bc == nil {
		return
	}

	// Rebuild DNS state
	n.dnsState = dns.NewDNSStateFromBlockchain(bc)

	// Rebuild NameCoin state by applying all blocks
	ns := getNameCoinState(n)
	ns.mu.Lock()
	// Clear existing state
	ns.commitments = make(map[string]*nameCommitEntry)
	ns.domains = make(map[string]*domainEntry)
	ns.mu.Unlock()

	// Apply all blocks to rebuild state
	for i := 1; i < len(bc.Blocks); i++ { // Skip genesis
		block := bc.Blocks[i]
		txs := extractTransactionsFromBlock(block)
		applyBlockToNameCoinState(n, uint64(block.Index), txs)

		// Also update DNS state incrementally (though it's already built)
		if n.dnsState != nil {
			n.dnsState.ApplyBlock(block)
		}
	}

	// Rebuild token state
	// Note: TokenState is not stored per-node in state.go like other states
	// If you have a TokenState instance, update it here
	// For now, we'll skip token state rebuild as it's not stored per-node
	// If needed, you can add TokenState to state.go similar to NameCoinState

	plog.Info().
		Int("blocks", len(bc.Blocks)).
		Msg("rebuilt all state from blockchain")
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

	// 2) Validate transactions WITHOUT applying to state (state will be updated after block is mined)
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
	if blk == nil {
		return nil
	}

	// 5) After block is successfully mined, apply transactions to NameCoinState
	// This ensures state is only updated when blocks are confirmed
	applyBlockToNameCoinState(n, uint64(blk.Index), accepted)

	plog.Info().
		Int("height", blk.Index).
		Int("ntxs", len(blk.Transactions)).
		Dur("pow_time", time.Since(start)).
		Msg("mined Namecoin block")

	return blk
}
