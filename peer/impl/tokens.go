package impl

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"sync"

	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/types"
)

type TokenState struct {
	mu sync.Mutex

	balances map[string]uint64

	RewardPerBlock uint64
	FeeNameNew     uint64
	FeeFirstUpdate uint64
	FeeUpdate      uint64
}

func NewTokenState() *TokenState {
	return &TokenState{
		balances:       make(map[string]uint64),
		RewardPerBlock: 20,
		FeeNameNew:     2,
		FeeFirstUpdate: 2,
		FeeUpdate:      1,
	}
}

// extractTxType extracts the transaction type from blockchain.Transaction.Data
// Assumes Data contains JSON-serialized types.Transaction
func extractTxType(tx *blockchain.Transaction) types.TxType {
	if tx == nil || len(tx.Data) == 0 {
		return types.TxType(255) // invalid (max uint8)
	}

	var txStruct types.Transaction
	if err := json.Unmarshal(tx.Data, &txStruct); err != nil {
		// Fallback: try old format [type_byte][...]
		if len(tx.Data) > 0 {
			return types.TxType(tx.Data[0])
		}
		return types.TxType(255) // invalid (max uint8)
	}
	return txStruct.Type
}

// extractTxOwner extracts the owner address from blockchain.Transaction.Data
// Assumes Data contains JSON-serialized types.Transaction
func extractTxOwner(tx *blockchain.Transaction) string {
	if tx == nil || len(tx.Data) == 0 {
		return ""
	}

	var txStruct types.Transaction
	if err := json.Unmarshal(tx.Data, &txStruct); err != nil {
		// Fallback: try old format [type_byte][owner_varstring][...]
		if len(tx.Data) < 3 {
			return ""
		}
		payload := tx.Data[1:] // Skip type byte
		off := 0
		owner, ok := readVarStringForTokens(payload, &off)
		if !ok {
			return ""
		}
		return owner
	}
	return txStruct.FromOwner
}

// readVarStringForTokens reads a uint16 BE length + that many bytes
func readVarStringForTokens(data []byte, off *int) (string, bool) {
	if *off+2 > len(data) {
		return "", false
	}
	l := int(binary.BigEndian.Uint16(data[*off : *off+2]))
	*off += 2
	if *off+l > len(data) {
		return "", false
	}
	s := string(data[*off : *off+l])
	*off += l
	return s, true
}

func getBlockMiner(block *blockchain.Block) string {
	if block == nil {
		return ""
	}
	return block.Miner
}

// Internal Helpers

// creditLocked, canDebitLocked and debitLocked assumes the mutex is already locked
func (ts *TokenState) creditLocked(addr string, amount uint64) {
	current := ts.balances[addr]
	if current > math.MaxUint64-amount {
		ts.balances[addr] = math.MaxUint64
	} else {
		ts.balances[addr] = current + amount
	}
}

func (ts *TokenState) canDebitLocked(addr string, amount uint64) bool {
	bal := ts.balances[addr]
	return bal >= amount
}

func (ts *TokenState) debitLocked(addr string, amount uint64) bool {
	if !ts.canDebitLocked(addr, amount) {
		return false
	}
	ts.balances[addr] -= amount
	return true
}

func (ts *TokenState) getFee(txType types.TxType) uint64 {
	switch txType {
	case types.TxNameNew:
		return ts.FeeNameNew
	case types.TxNameFirstUpdate:
		return ts.FeeFirstUpdate
	case types.TxNameUpdate:
		return ts.FeeUpdate
	default:
		return 0
	}
}

// Public API

func (ts *TokenState) GetBalance(addr string) uint64 {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.balances[addr]
}

func (ts *TokenState) ApplyBlockReward(miner string) {
	if miner == "" {
		return
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.creditLocked(miner, ts.RewardPerBlock)
}

func (ts *TokenState) ChargeFee(owner string, ty types.TxType) bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	fee := ts.getFee(ty)
	return ts.debitLocked(owner, fee)
}

func (ts *TokenState) ChargeFeeFromTx(tx *blockchain.Transaction) bool {
	if tx == nil {
		return false
	}
	owner := extractTxOwner(tx)
	if owner == "" {
		return false
	}
	txType := extractTxType(tx)
	return ts.ChargeFee(owner, txType)
}

// UpdateFromBlockchain reconstructs balances from genesis → tip.
// This ALSO credits the miner with all transaction fees.
// Transactions must include owner information in the data (JSON-serialized types.Transaction).
// Note: getBlockMiner() is a placeholder and returns empty string.
func (ts *TokenState) UpdateFromBlockchain(chain *blockchain.Blockchain) {
	ts.mu.Lock()
	ts.balances = make(map[string]uint64)
	ts.mu.Unlock()

	// Step 1: Collect all unique addresses that appear in the blockchain
	// (as miners or transaction owners) and bootstrap them with initial tokens
	uniqueAddrs := make(map[string]bool)
	
	for _, block := range chain.Blocks {
		if block == nil {
			continue
		}

		// Add miner address
		miner := getBlockMiner(block)
		if miner != "" {
			uniqueAddrs[miner] = true
		}

		// Add transaction owner addresses
		for _, tx := range block.Transactions {
			if tx == nil {
				continue
			}
			owner := extractTxOwner(tx)
			if owner != "" {
				uniqueAddrs[owner] = true
			}
		}
	}

	// Bootstrap all unique addresses with initial 5 tokens
	ts.mu.Lock()
	for addr := range uniqueAddrs {
		ts.balances[addr] = 5
	}
	ts.mu.Unlock()

	// Step 2: Apply all blocks to update balances
	for _, block := range chain.Blocks {
		if block == nil {
			continue
		}

		miner := getBlockMiner(block)
		var minerFees uint64

		// Charge fees for each transaction
		for _, tx := range block.Transactions {
			if tx == nil {
				continue
			}

			txType := extractTxType(tx)
			owner := extractTxOwner(tx)

			if owner == "" {
				continue
			}

			fee := ts.getFee(txType)

			ts.mu.Lock()
			if ts.debitLocked(owner, fee) {
				minerFees += fee
			}
			ts.mu.Unlock()
		}

		// Award miner reward and fees
		if miner != "" {
			ts.mu.Lock()
			ts.creditLocked(miner, ts.RewardPerBlock)
			if minerFees > 0 {
				ts.creditLocked(miner, minerFees)
			}
			ts.mu.Unlock()
		}
	}
}
