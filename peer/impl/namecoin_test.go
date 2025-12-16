package impl

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/transport/perfchannel"
	"go.dedis.ch/cs438/types"
)

// func Test_performance_ApplyTx(t *testing.T) {
//
//		res := testing.Benchmark(Test)
//
//		// assess allocation against thresholds, the performance thresholds is the allocation on GitHub
//		assessAllocs(t, res, []allocThresholds{
//			{"allocs great", 123_000, 12_500_000},
//			{"allocs ok", 165_000, 15_150_000},
//			{"allocs passable", 235_000, 20_188_000},
//		})
//
//		// assess execution speed against thresholds, the performance thresholds is the execution speed on GitHub
//		assessSpeed(t, res, []speedThresholds{
//			{"speed great", 60 * time.Millisecond},
//			{"speed ok", 200 * time.Millisecond},
//			{"speed passable", 800 * time.Millisecond},
//		})
//	}
//
// // Test measuring alloc and time for applying transacation
// func BenchmarkApplyTx(b *testing.B) {
//
//	transp := channelFac()
//
//	n := z.NewTestNode(b, peerFac, transp, "127.0.0.1:0", z.WithTotalPeers(1),
//		z.WithPaxosThreshold(threshold)) // build node with state + blockchain
//	defer n.Stop()
//
//	// Pre-state: register "alice" so updates are valid
//	require.NoError(b, seedRegisteredDomi(n, "alice"))
//
//	// Prepare txs (unique or toggling)
//	txs := make([]*types.Transaction, b.N)
//	for i := 0; i < b.N; i++ {
//		name := "alice" // or fmt.Sprintf("alice-%d", i) if your state needs uniqueness
//		addr := n.conf.Socket.GetAddress()
//		txs[i] = NewNameUpdateTx(addr, name, addr, 1, n.Sign(addr))
//	}
//
//	b.ReportAllocs()
//	b.ResetTimer()
//
//	for i := 0; i < b.N; i++ {
//		require.NoError(b, n.ApplyTx(txs[i]))
//	}
//
// }
var channelFac transport.Factory = perfchannel.NewTransport

// Small end-to-end test to quantify registration performance
func Test_Namecoin_E2E_RegisterToDNS_AllNodes_Latency(t *testing.T) {
	transp := channelFac()

	const N = 5
	nodes := make([]*node, N)
	for i := range nodes {
		nodes[i] = z.NewTestNode(
			t, peerFac, transp, "127.0.0.1:0",
			z.WithTotalPeers(N),
		).Peer.(*node)

		// ============================================================================
		// 1. INITIAL STATE: Bootstrap Tokens
		// ============================================================================
		t.Run("1. Bootstrap Tokens", func(t *testing.T) {
			ts := getTokenState(nodes[i])
			balance := ts.GetBalance(nodes[i].conf.Socket.GetAddress())
			require.Equal(t, uint64(5), balance, "peer should start with 5 tokens")
			t.Logf("✅ Peer starts with %d tokens", balance)
		})

		// ============================================================================
		// 2. BLOCKCHAIN: Genesis Block with PoW
		// ============================================================================
		t.Run("2. Blockchain with PoW", func(t *testing.T) {
			bc := nodes[i].GetBlockchain()
			require.Equal(t, 1, bc.Length(), "should have genesis block")

			genesis := bc.Blocks[0]
			require.NotNil(t, genesis)
			require.Equal(t, 0, genesis.Index)
			t.Logf("✅ Blockchain initialized with genesis block")
		})

	}
	defer func() {
		for i := range nodes {
			nodes[i].Stop()
		}
	}()

	for _, n1 := range nodes {
		for _, n2 := range nodes {
			n1.AddPeer(n2.conf.Socket.GetAddress())
		}
	}
	registrar := nodes[0]
	name := "bench-latency-all-1"
	wantValue := registrar.conf.Socket.GetAddress()

	start := time.Now()
	fmt.Print("Registering Domain")
	err := registrar.RegisterDomain(name, types.NameNewFee)
	require.NoError(t, err)

	timeout := 10 * time.Second
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		allOK := true

		for i := range nodes {
			ds := nodes[i].getDNSState() // your existing helper

			rec, ok := ds.Lookup(name)
			if !ok || rec.IPv4 != wantValue {
				allOK = false
				break
			}
		}

		if allOK {
			t.Logf("E2E latency RegisterDomain -> DNS updated on ALL %d nodes: %v",
				N, time.Since(start))
			return
		}

		time.Sleep(2 * time.Millisecond)
	}

	// Helpful debug: count how many nodes have it at timeout
	have := 0
	for i := range nodes {
		node := nodes[i]
		ds := node.getDNSState()
		rec, ok := ds.Lookup(name)
		if ok && rec.IPv4 == wantValue {
			have++
		}
	}

	t.Fatalf("timeout after %v waiting for DNS convergence: %d/%d nodes updated for %q",
		timeout, have, N, name)

}
