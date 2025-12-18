package impl

import (
	"fmt"

	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/types"
)

// NodeWrapper provides convenient access to node methods for CLI usage
type NodeWrapper struct {
	node *node
	addr string
}

// WrapNode wraps a peer.Peer into a NodeWrapper for CLI convenience
func WrapNode(p peer.Peer) *NodeWrapper {
	n, ok := p.(*node)
	if !ok {
		return nil
	}
	
	addr := ""
	if n.conf.Socket != nil {
		addr = n.conf.Socket.GetAddress()
	}
	
	return &NodeWrapper{
		node: n,
		addr: addr,
	}
}

// GetBlockchain returns the blockchain
func (w *NodeWrapper) GetBlockchain() *blockchain.Blockchain {
	return w.node.GetBlockchain()
}

// DNSRecordView represents a DNS record for CLI display
type DNSRecordView struct {
	IP         string
	Owner      string
	Data       string
	LastUpdate int
}

// GetDNSState returns the DNS state as a map for CLI display
func (w *NodeWrapper) GetDNSState() map[string]DNSRecordView {
	dnsState := w.node.getDNSState()
	allRecords := dnsState.GetAllRecords()
	
	result := make(map[string]DNSRecordView)
	for name, rec := range allRecords {
		result[name] = DNSRecordView{
			IP:         rec.IPv4,
			Owner:      "",  // Owner info not directly in DNSRecord
			Data:       string(rec.Raw),
			LastUpdate: rec.RegisteredAt,
		}
	}
	
	return result
}

// GetTokenBalance returns the token balance for this peer
func (w *NodeWrapper) GetTokenBalance() uint64 {
	ts := getTokenState(w.node)
	return ts.GetBalance(w.addr)
}

// MineBlock mines a new empty block (no pending transactions)
func (w *NodeWrapper) MineBlock() {
	// Mine an empty block
	blk := w.node.MineBlock(nil)
	if blk == nil {
		return
	}
	
	// Award mining reward (like MinePendingBlock does)
	ts := getTokenState(w.node)
	if ts != nil && w.addr != "" {
		ts.ApplyBlockReward(w.addr)
	}
}

// MinePendingBlock mines a block with pending transactions
func (w *NodeWrapper) MinePendingBlock() {
	w.node.MinePendingBlock()
}

// NameNew initiates the domain reservation process
func (w *NodeWrapper) NameNew(domain string, salt string) error {
	// Get token state to get the actual fee
	ts := getTokenState(w.node)
	fee := ts.FeeNameNew
	
	// Check balance
	balance := w.GetTokenBalance()
	
	if balance < fee {
		return fmt.Errorf("insufficient balance: have %d, need %d", balance, fee)
	}
	
	// Create the name_new transaction
	nameHash := types.ComputeTxNameHash(domain, []byte(salt))
	signature := w.node.Sign(w.addr)
	tx := NewNameNewTx(w.addr, nameHash, fee, signature)
	
	// Validate the transaction format
	err := tx.ValidateFormatTx()
	if err != nil {
		return fmt.Errorf("transaction format validation failed: %w", err)
	}
	
	// Validate the transaction state
	currentHeight := uint64(w.GetBlockchain().Length())
	err = w.node.ValidateStateTx(tx, currentHeight)
	if err != nil {
		return fmt.Errorf("transaction state validation failed: %w", err)
	}
	
	// Broadcast the transaction to other peers first
	txMsg := &types.TxMsg{Tx: *tx}
	transportMsg, err := w.node.conf.MessageRegistry.MarshalMessage(txMsg)
	if err != nil {
		return fmt.Errorf("failed to marshal transaction message: %w", err)
	}
	
	// Broadcast to neighbors (this will also process locally via execTxMsg)
	err = w.node.Broadcast(transportMsg)
	if err != nil {
		return fmt.Errorf("failed to broadcast transaction: %w", err)
	}
	
	// Note: The transaction is now in pending transactions (added by execTxMsg)
	// The automatic mining loop will pick it up, or it can be mined manually
	// We don't immediately mine here to give other peers a chance to see it
	
	return nil
}

// NameFirstUpdate registers a domain after the commitment delay
func (w *NodeWrapper) NameFirstUpdate(domain string, salt string, ip string, data string) error {
	// Get token state to get the actual fee
	ts := getTokenState(w.node)
	fee := ts.FeeFirstUpdate
	
	// Check balance
	balance := w.GetTokenBalance()
	
	if balance < fee {
		return fmt.Errorf("insufficient balance: have %d, need %d", balance, fee)
	}
	
	// Combine IP and data into value string
	value := ip
	if data != "" {
		value = ip + "|" + data
	}
	
	// Create the name_firstupdate transaction
	signature := w.node.Sign(w.addr)
	tx := NewNameFirstUpdateTx(w.addr, domain, []byte(salt), value, fee, signature)
	
	// Validate the transaction format
	err := tx.ValidateFormatTx()
	if err != nil {
		return fmt.Errorf("transaction format validation failed: %w", err)
	}
	
	// Validate the transaction state
	currentHeight := uint64(w.GetBlockchain().Length())
	err = w.node.ValidateStateTx(tx, currentHeight)
	if err != nil {
		return fmt.Errorf("transaction state validation failed: %w", err)
	}
	
	// Broadcast the transaction to other peers first
	txMsg := &types.TxMsg{Tx: *tx}
	transportMsg, err := w.node.conf.MessageRegistry.MarshalMessage(txMsg)
	if err != nil {
		return fmt.Errorf("failed to marshal transaction message: %w", err)
	}
	
	// Broadcast to neighbors (this will also process locally via execTxMsg)
	err = w.node.Broadcast(transportMsg)
	if err != nil {
		return fmt.Errorf("failed to broadcast transaction: %w", err)
	}
	
	// Note: The transaction is now in pending transactions (added by execTxMsg)
	// The automatic mining loop will pick it up, or it can be mined manually
	
	return nil
}

// NameUpdate updates an existing domain
func (w *NodeWrapper) NameUpdate(domain string, newIP string, newData string) error {
	// Get token state to get the actual fee
	ts := getTokenState(w.node)
	fee := ts.FeeUpdate
	
	// Check balance
	balance := w.GetTokenBalance()
	
	if balance < fee {
		return fmt.Errorf("insufficient balance: have %d, need %d", balance, fee)
	}
	
	// Combine IP and data into value string
	value := newIP
	if newData != "" {
		value = newIP + "|" + newData
	}
	
	// Create the name_update transaction
	signature := w.node.Sign(w.addr)
	tx := NewNameUpdateTx(w.addr, domain, value, fee, signature)
	
	// Validate the transaction format
	err := tx.ValidateFormatTx()
	if err != nil {
		return fmt.Errorf("transaction format validation failed: %w", err)
	}
	
	// Validate the transaction state
	currentHeight := uint64(w.GetBlockchain().Length())
	err = w.node.ValidateStateTx(tx, currentHeight)
	if err != nil {
		return fmt.Errorf("transaction state validation failed: %w", err)
	}
	
	// Broadcast the transaction to other peers first
	txMsg := &types.TxMsg{Tx: *tx}
	transportMsg, err := w.node.conf.MessageRegistry.MarshalMessage(txMsg)
	if err != nil {
		return fmt.Errorf("failed to marshal transaction message: %w", err)
	}
	
	// Broadcast to neighbors (this will also process locally via execTxMsg)
	err = w.node.Broadcast(transportMsg)
	if err != nil {
		return fmt.Errorf("failed to broadcast transaction: %w", err)
	}
	
	// Note: The transaction is now in pending transactions (added by execTxMsg)
	// The automatic mining loop will pick it up, or it can be mined manually
	
	return nil
}

