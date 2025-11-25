package impl

import (
	"math"
	"sync"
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

// PLACEHOLDER TYPES (REMOVE WHEN MERGED)
type TxType int

const (
	TxNameNew TxType = iota
	TxNameFirstUpdate
	TxNameUpdate
)

type Transaction interface {
	GetType() TxType
	GetOwner() string
}

type Block struct {
	Index        int
	Timestamp    int64
	PrevHash     []byte
	Hash         []byte
	Nonce        uint64
	Transactions []*Transaction
}

type Blockchain struct {
	Blocks []*Block
}

func (b *Block) GetMiner() string {
	return ""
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

func (ts *TokenState) getFee(txType TxType) uint64 {
	switch txType {
	case TxNameNew:
		return ts.FeeNameNew
	case TxNameFirstUpdate:
		return ts.FeeFirstUpdate
	case TxNameUpdate:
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

func (ts *TokenState) ChargeFee(owner string, ty TxType) bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	fee := ts.getFee(ty)
	return ts.debitLocked(owner, fee)
}

// UpdateFromBlockchain reconstructs balances from genesis → tip.
// This ALSO credits the miner with all transaction fees.
func (ts *TokenState) UpdateFromBlockchain(chain *Blockchain) {
	ts.mu.Lock()
	ts.balances = make(map[string]uint64)
	ts.mu.Unlock()

	for _, block := range chain.Blocks {

		miner := block.GetMiner()

		var minerFees uint64

		for _, tx := range block.Transactions {
			if tx == nil {
				continue
			}

			txType := (*tx).GetType()
			owner := (*tx).GetOwner()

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
