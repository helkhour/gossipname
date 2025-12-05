package unit

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.dedis.ch/cs438/peer/impl"
)

type mockTransaction struct {
	txType impl.TxType
	owner  string
}

func (m *mockTransaction) GetType() impl.TxType {
	return m.txType
}

func (m *mockTransaction) GetOwner() string {
	return m.owner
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

	success := ts.ChargeFee("alice", impl.TxNameNew)
	require.True(t, success)
	require.Equal(t, uint64(18), ts.GetBalance("alice"))

	success = ts.ChargeFee("alice", impl.TxNameFirstUpdate)
	require.True(t, success)
	require.Equal(t, uint64(16), ts.GetBalance("alice"))

	success = ts.ChargeFee("alice", impl.TxNameUpdate)
	require.True(t, success)
	require.Equal(t, uint64(15), ts.GetBalance("alice"))
}

func Test_Tokens_ChargeFee_InsufficientFunds(t *testing.T) {
	ts := impl.NewTokenState()

	success := ts.ChargeFee("bob", impl.TxNameNew)
	require.False(t, success)
	require.Equal(t, uint64(0), ts.GetBalance("bob"))

	ts.ApplyBlockReward("bob")
	require.Equal(t, uint64(20), ts.GetBalance("bob"))

	ts.ChargeFee("bob", impl.TxNameNew)
	ts.ChargeFee("bob", impl.TxNameNew)
	ts.ChargeFee("bob", impl.TxNameNew)
	ts.ChargeFee("bob", impl.TxNameNew)
	ts.ChargeFee("bob", impl.TxNameNew)
	ts.ChargeFee("bob", impl.TxNameNew)
	ts.ChargeFee("bob", impl.TxNameNew)
	ts.ChargeFee("bob", impl.TxNameNew)
	ts.ChargeFee("bob", impl.TxNameNew)
	ts.ChargeFee("bob", impl.TxNameNew)
	require.Equal(t, uint64(0), ts.GetBalance("bob"))

	success = ts.ChargeFee("bob", impl.TxNameUpdate)
	require.False(t, success)
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
}

func Test_Tokens_ChargeFee_ExactBalance(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("charlie")
	ts.ChargeFee("charlie", impl.TxNameNew)
	ts.ChargeFee("charlie", impl.TxNameNew)
	for ts.GetBalance("charlie") > 2 {
		ts.ChargeFee("charlie", impl.TxNameNew)
	}
	ts.ApplyBlockReward("charlie")
	ts.ChargeFee("charlie", impl.TxNameNew)
	ts.ChargeFee("charlie", impl.TxNameNew)
	ts.ChargeFee("charlie", impl.TxNameFirstUpdate)
	for ts.GetBalance("charlie") > 1 {
		ts.ChargeFee("charlie", impl.TxNameUpdate)
	}
	require.Equal(t, uint64(1), ts.GetBalance("charlie"))

	success := ts.ChargeFee("charlie", impl.TxNameUpdate)
	require.True(t, success)
	require.Equal(t, uint64(0), ts.GetBalance("charlie"))
}

func Test_Tokens_ChargeFee_EmptyOwner(t *testing.T) {
	ts := impl.NewTokenState()

	success := ts.ChargeFee("", impl.TxNameNew)
	require.False(t, success)
	require.Equal(t, uint64(0), ts.GetBalance(""))
}

func Test_Tokens_UpdateFromBlockchain_Empty(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))

	chain := &impl.Blockchain{Blocks: []*impl.Block{}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
}

func Test_Tokens_UpdateFromBlockchain_SingleBlock_NoMiner(t *testing.T) {
	ts := impl.NewTokenState()

	tx1 := impl.Transaction(&mockTransaction{txType: impl.TxNameNew, owner: "alice"})
	tx2 := impl.Transaction(&mockTransaction{txType: impl.TxNameUpdate, owner: "bob"})

	block := &impl.Block{
		Index:        0,
		Transactions: []*impl.Transaction{&tx1, &tx2},
	}

	chain := &impl.Blockchain{Blocks: []*impl.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
}

func Test_Tokens_UpdateFromBlockchain_GenesisBlock(t *testing.T) {
	ts := impl.NewTokenState()

	block := &impl.Block{
		Index:        0,
		Transactions: []*impl.Transaction{},
	}

	chain := &impl.Blockchain{Blocks: []*impl.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("miner1"))
}

func Test_Tokens_UpdateFromBlockchain_MultipleBlocks(t *testing.T) {
	ts := impl.NewTokenState()

	block0 := &impl.Block{
		Index:        0,
		Transactions: []*impl.Transaction{},
	}

	tx1 := impl.Transaction(&mockTransaction{txType: impl.TxNameNew, owner: "alice"})
	block1 := &impl.Block{
		Index:        1,
		Transactions: []*impl.Transaction{&tx1},
	}

	chain := &impl.Blockchain{Blocks: []*impl.Block{block0, block1}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
}

func Test_Tokens_UpdateFromBlockchain_TransactionFees(t *testing.T) {
	ts := impl.NewTokenState()

	tx1 := impl.Transaction(&mockTransaction{txType: impl.TxNameNew, owner: "alice"})
	tx2 := impl.Transaction(&mockTransaction{txType: impl.TxNameFirstUpdate, owner: "bob"})
	tx3 := impl.Transaction(&mockTransaction{txType: impl.TxNameUpdate, owner: "charlie"})

	block := &impl.Block{
		Index:        0,
		Transactions: []*impl.Transaction{&tx1, &tx2, &tx3},
	}

	chain := &impl.Blockchain{Blocks: []*impl.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
	require.Equal(t, uint64(0), ts.GetBalance("charlie"))
}

func Test_Tokens_UpdateFromBlockchain_NilTransactions(t *testing.T) {
	ts := impl.NewTokenState()

	block := &impl.Block{
		Index:        0,
		Transactions: []*impl.Transaction{nil, nil},
	}

	chain := &impl.Blockchain{Blocks: []*impl.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
}

func Test_Tokens_UpdateFromBlockchain_EmptyOwner(t *testing.T) {
	ts := impl.NewTokenState()

	tx := impl.Transaction(&mockTransaction{txType: impl.TxNameNew, owner: ""})
	block := &impl.Block{
		Index:        0,
		Transactions: []*impl.Transaction{&tx},
	}

	chain := &impl.Blockchain{Blocks: []*impl.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance(""))
}

func Test_Tokens_UpdateFromBlockchain_InvalidTxType(t *testing.T) {
	ts := impl.NewTokenState()

	invalidTx := impl.Transaction(&mockTransaction{txType: impl.TxType(999), owner: "alice"})
	block := &impl.Block{
		Index:        0,
		Transactions: []*impl.Transaction{&invalidTx},
	}

	chain := &impl.Blockchain{Blocks: []*impl.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
}

func Test_Tokens_UpdateFromBlockchain_ResetsBalances(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	ts.ApplyBlockReward("bob")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))
	require.Equal(t, uint64(20), ts.GetBalance("bob"))

	chain := &impl.Blockchain{Blocks: []*impl.Block{}}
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
			ts.ChargeFee("alice", impl.TxNameUpdate)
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

	success := ts.ChargeFee("alice", impl.TxNameNew)
	require.True(t, success)
	require.Equal(t, uint64(38), ts.GetBalance("alice"))

	success = ts.ChargeFee("alice", impl.TxNameFirstUpdate)
	require.True(t, success)
	require.Equal(t, uint64(36), ts.GetBalance("alice"))

	success = ts.ChargeFee("alice", impl.TxNameUpdate)
	require.True(t, success)
	require.Equal(t, uint64(35), ts.GetBalance("alice"))
}

func Test_Tokens_ChargeFee_InvalidType(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))

	invalidType := impl.TxType(999)
	success := ts.ChargeFee("alice", invalidType)
	require.True(t, success)
	require.Equal(t, uint64(20), ts.GetBalance("alice"))
}

func Test_Tokens_UpdateFromBlockchain_MixedTransactions(t *testing.T) {
	ts := impl.NewTokenState()

	tx1 := impl.Transaction(&mockTransaction{txType: impl.TxNameNew, owner: "alice"})
	tx2 := impl.Transaction(&mockTransaction{txType: impl.TxType(999), owner: "bob"})
	tx3 := impl.Transaction(&mockTransaction{txType: impl.TxNameUpdate, owner: "charlie"})
	tx4 := impl.Transaction(&mockTransaction{txType: impl.TxNameNew, owner: ""})

	block := &impl.Block{
		Index:        0,
		Transactions: []*impl.Transaction{&tx1, &tx2, &tx3, &tx4},
	}

	chain := &impl.Blockchain{Blocks: []*impl.Block{block}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("bob"))
	require.Equal(t, uint64(0), ts.GetBalance("charlie"))
}

func Test_Tokens_GetBalance_AfterUpdate(t *testing.T) {
	ts := impl.NewTokenState()

	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))

	chain := &impl.Blockchain{Blocks: []*impl.Block{}}
	ts.UpdateFromBlockchain(chain)

	require.Equal(t, uint64(0), ts.GetBalance("alice"))
	require.Equal(t, uint64(0), ts.GetBalance("newaddress"))
}

func Test_Tokens_MultipleUpdates(t *testing.T) {
	ts := impl.NewTokenState()

	chain1 := &impl.Blockchain{Blocks: []*impl.Block{}}
	ts.UpdateFromBlockchain(chain1)
	require.Equal(t, uint64(0), ts.GetBalance("alice"))

	ts.ApplyBlockReward("alice")
	require.Equal(t, uint64(20), ts.GetBalance("alice"))

	chain2 := &impl.Blockchain{Blocks: []*impl.Block{}}
	ts.UpdateFromBlockchain(chain2)
	require.Equal(t, uint64(0), ts.GetBalance("alice"))
}
