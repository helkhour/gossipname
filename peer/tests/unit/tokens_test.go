package unit

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"go.dedis.ch/cs438/peer/impl"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/types"
)

// createTxWithOwner creates a blockchain.Transaction with JSON-serialized types.Transaction
func createTxWithOwner(txType types.TxType, owner string) *blockchain.Transaction {
	txStruct := types.Transaction{
		Type:      txType,
		FromOwner: owner,
		Fee:       0, // Fee doesn't matter for tests
	}
	data, _ := json.Marshal(txStruct)
	return blockchain.NewTransaction(data)
}

func Test_Tokens_NewTokenState(t *testing.T) {
	ts := impl.NewTokenState()
	require.NotNil(t, ts)
	require.Equal(t, uint64(20), ts.RewardPerBlock)
	require.Equal(t, uint64(2), ts.FeeNameNew)
	require.Equal(t, uint64(2), ts.FeeFirstUpdate)
	require.Equal(t, uint64(1), ts.FeeUpdate)
}

func Test_Tokens_GetBalance_Empty(t *testing.T) {
	ts := impl.NewTokenState()
	require.Equal(t, uint64(0), ts.GetBalance("addr1"))
	require.Equal(t, uint64(0), ts.GetBalance(""))
	require.Equal(t, uint64(0), ts.GetBalance("nonexistent"))
}

func Test_Tokens_ApplyBlockReward(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("miner1")
	require.Equal(t, uint64(20), ts.GetBalance("miner1"))

	ts.ApplyBlockReward("miner1")
	require.Equal(t, uint64(40), ts.GetBalance("miner1"))

	ts.ApplyBlockReward("miner2")
	require.Equal(t, uint64(40), ts.GetBalance("miner1"))
	require.Equal(t, uint64(20), ts.GetBalance("miner2"))

	ts.ApplyBlockReward("")
	require.Equal(t, uint64(40), ts.GetBalance("miner1"))
	require.Equal(t, uint64(20), ts.GetBalance("miner2"))
	require.Equal(t, uint64(0), ts.GetBalance(""))
}

func Test_Tokens_ChargeFee_SufficientFunds(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))

	success := ts.ChargeFee("alice", types.TxNameNew)
	require.True(t, success)
	require.Equal(t, uint64(18), ts.GetBalance("alice"))

	success = ts.ChargeFee("alice", types.TxNameFirstUpdate)
	require.True(t, success)
	require.Equal(t, uint64(16), ts.GetBalance("alice"))

	success = ts.ChargeFee("alice", types.TxNameUpdate)
	require.True(t, success)
	require.Equal(t, uint64(15), ts.GetBalance("alice"))
}

func Test_Tokens_ChargeFee_InsufficientFunds(t *testing.T) {
	ts := impl.NewTokenState()

	success := ts.ChargeFee("bob", types.TxNameNew)
	require.False(t, success)
	require.Equal(t, uint64(0), ts.GetBalance("bob"))

	ts.ApplyBlockReward("bob")
	require.Equal(t, uint64(20), ts.GetBalance("bob"))

	ts.ChargeFee("bob", types.TxNameNew)
	ts.ChargeFee("bob", types.TxNameNew)
	ts.ChargeFee("bob", types.TxNameNew)
	ts.ChargeFee("bob", types.TxNameNew)
	ts.ChargeFee("bob", types.TxNameNew)
	ts.ChargeFee("bob", types.TxNameNew)
	ts.ChargeFee("bob", types.TxNameNew)
	ts.ChargeFee("bob", types.TxNameNew)
	ts.ChargeFee("bob", types.TxNameNew)
	ts.ChargeFee("bob", types.TxNameNew)
	require.Equal(t, uint64(0), ts.GetBalance("bob"))

	success = ts.ChargeFee("bob", types.TxNameUpdate)
	require.False(t, success)
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
}

func Test_Tokens_ChargeFee_ExactBalance(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("charlie")
	ts.ChargeFee("charlie", types.TxNameNew)
	ts.ChargeFee("charlie", types.TxNameNew)
	for ts.GetBalance("charlie") > 2 {
		ts.ChargeFee("charlie", types.TxNameNew)
	}
	ts.ApplyBlockReward("charlie")
	ts.ChargeFee("charlie", types.TxNameNew)
	ts.ChargeFee("charlie", types.TxNameNew)
	ts.ChargeFee("charlie", types.TxNameFirstUpdate)
	for ts.GetBalance("charlie") > 1 {
		ts.ChargeFee("charlie", types.TxNameUpdate)
	}
	require.Equal(t, uint64(1), ts.GetBalance("charlie"))

	success := ts.ChargeFee("charlie", types.TxNameUpdate)
	require.True(t, success)
	require.Equal(t, uint64(0), ts.GetBalance("charlie"))
}

func Test_Tokens_ChargeFee_EmptyOwner(t *testing.T) {
	ts := impl.NewTokenState()

	success := ts.ChargeFee("", types.TxNameNew)
	require.False(t, success)
	require.Equal(t, uint64(0), ts.GetBalance(""))
}

func Test_Tokens_UpdateFromBlockchain_Empty(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
}

func Test_Tokens_UpdateFromBlockchain_SingleBlock_NoMiner(t *testing.T) {
	ts := impl.NewTokenState()

	tx1 := createTxWithOwner(types.TxNameNew, "alice")
	tx2 := createTxWithOwner(types.TxNameUpdate, "bob")

	block := &blockchain.Block{
		Index:        0,
		Transactions: []*blockchain.Transaction{tx1, tx2},
	}

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
}

func Test_Tokens_UpdateFromBlockchain_GenesisBlock(t *testing.T) {
	ts := impl.NewTokenState()

	block := &blockchain.Block{
		Index:        0,
		Transactions: []*blockchain.Transaction{},
	}

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("miner1"))
}

func Test_Tokens_UpdateFromBlockchain_MultipleBlocks(t *testing.T) {
	ts := impl.NewTokenState()

	block0 := &blockchain.Block{
		Index:        0,
		Transactions: []*blockchain.Transaction{},
	}

	tx1 := createTxWithOwner(types.TxNameNew, "alice")
	block1 := &blockchain.Block{
		Index:        1,
		Transactions: []*blockchain.Transaction{tx1},
	}

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{block0, block1}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
}

func Test_Tokens_UpdateFromBlockchain_TransactionFees(t *testing.T) {
	ts := impl.NewTokenState()

	tx1 := createTxWithOwner(types.TxNameNew, "alice")
	tx2 := createTxWithOwner(types.TxNameFirstUpdate, "bob")
	tx3 := createTxWithOwner(types.TxNameUpdate, "charlie")

	block := &blockchain.Block{
		Index:        0,
		Transactions: []*blockchain.Transaction{tx1, tx2, tx3},
	}

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
	require.Equal(t, uint64(0), ts.GetBalance("charlie"))
}

func Test_Tokens_UpdateFromBlockchain_NilTransactions(t *testing.T) {
	ts := impl.NewTokenState()

	block := &blockchain.Block{
		Index:        0,
		Transactions: []*blockchain.Transaction{nil, nil},
	}

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
}

func Test_Tokens_UpdateFromBlockchain_EmptyOwner(t *testing.T) {
	ts := impl.NewTokenState()

	tx := createTxWithOwner(types.TxNameNew, "")
	block := &blockchain.Block{
		Index:        0,
		Transactions: []*blockchain.Transaction{tx},
	}

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance(""))
}

func Test_Tokens_UpdateFromBlockchain_InvalidTxType(t *testing.T) {
	ts := impl.NewTokenState()

	invalidTx := createTxWithOwner(types.TxType(255), "alice")
	block := &blockchain.Block{
		Index:        0,
		Transactions: []*blockchain.Transaction{invalidTx},
	}

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
}

func Test_Tokens_UpdateFromBlockchain_ResetsBalances(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	ts.ApplyBlockReward("bob")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))
	require.Equal(t, uint64(20), ts.GetBalance("bob"))

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
}

func Test_Tokens_ConcurrentAccess(t *testing.T) {
	ts := impl.NewTokenState()

	const numGoroutines = 10
	const rewardsPerGoroutine = 5
	done := make(chan bool, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			for j := 0; j < rewardsPerGoroutine; j++ {
				ts.ApplyBlockReward("miner1")
			}
			done <- true
		}(i)
	}

	for i := 0; i < numGoroutines; i++ {
		<-done
	}

	expected := uint64(numGoroutines * rewardsPerGoroutine * 20)
	require.Equal(t, expected, ts.GetBalance("miner1"))
}

func Test_Tokens_ConcurrentChargeFee(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	ts.ApplyBlockReward("alice")
	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(60), ts.GetBalance("alice"))

	const numCharges = 20
	done := make(chan bool, numCharges)

	for i := 0; i < numCharges; i++ {
		go func() {
			ts.ChargeFee("alice", types.TxNameUpdate)
			done <- true
		}()
	}

	for i := 0; i < numCharges; i++ {
		<-done
	}

	require.Equal(t, uint64(40), ts.GetBalance("alice"))
}

func Test_Tokens_ChargeFee_AllTypes(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(40), ts.GetBalance("alice"))

	success := ts.ChargeFee("alice", types.TxNameNew)
	require.True(t, success)
	require.Equal(t, uint64(38), ts.GetBalance("alice"))

	success = ts.ChargeFee("alice", types.TxNameFirstUpdate)
	require.True(t, success)
	require.Equal(t, uint64(36), ts.GetBalance("alice"))

	success = ts.ChargeFee("alice", types.TxNameUpdate)
	require.True(t, success)
	require.Equal(t, uint64(35), ts.GetBalance("alice"))
}

func Test_Tokens_ChargeFee_InvalidType(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))

	invalidType := types.TxType(255)
	success := ts.ChargeFee("alice", invalidType)
	require.True(t, success)
	require.Equal(t, uint64(20), ts.GetBalance("alice"))
}

func Test_Tokens_UpdateFromBlockchain_MixedTransactions(t *testing.T) {
	ts := impl.NewTokenState()

	tx1 := createTxWithOwner(types.TxNameNew, "alice")
	tx2 := createTxWithOwner(types.TxType(255), "bob")
	tx3 := createTxWithOwner(types.TxNameUpdate, "charlie")
	tx4 := createTxWithOwner(types.TxNameNew, "")

	block := &blockchain.Block{
		Index:        0,
		Transactions: []*blockchain.Transaction{tx1, tx2, tx3, tx4},
	}

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
	require.Equal(t, uint64(0), ts.GetBalance("charlie"))
}

func Test_Tokens_GetBalance_AfterUpdate(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))

	chain := &blockchain.Blockchain{Blocks: []*blockchain.Block{}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("newaddress"))
}

func Test_Tokens_MultipleUpdates(t *testing.T) {
	ts := impl.NewTokenState()

	chain1 := &blockchain.Blockchain{Blocks: []*blockchain.Block{}}
	ts.UpdateFromBlockchain(chain1)
	require.Equal(t, uint64(0), ts.GetBalance("alice"))

	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))

	chain2 := &blockchain.Blockchain{Blocks: []*blockchain.Block{}}
	ts.UpdateFromBlockchain(chain2)
	require.Equal(t, uint64(0), ts.GetBalance("alice"))
}
