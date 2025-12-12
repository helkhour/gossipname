//go:build performance
// +build performance

package perf

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/types"
)

func Test_performance_ApplyTx(t *testing.T) {

	res := testing.Benchmark(Test)

	// assess allocation against thresholds, the performance thresholds is the allocation on GitHub
	assessAllocs(t, res, []allocThresholds{
		{"allocs great", 123_000, 12_500_000},
		{"allocs ok", 165_000, 15_150_000},
		{"allocs passable", 235_000, 20_188_000},
	})

	// assess execution speed against thresholds, the performance thresholds is the execution speed on GitHub
	assessSpeed(t, res, []speedThresholds{
		{"speed great", 60 * time.Millisecond},
		{"speed ok", 200 * time.Millisecond},
		{"speed passable", 800 * time.Millisecond},
	})
}
func BenchmarkApplyTx(b *testing.B) {

	transp := channelFac()

	n := z.NewTestNode(b, peerFac, transp, "127.0.0.1:0", z.WithTotalPeers(1),
		z.WithPaxosThreshold(threshold)) // build node with state + blockchain
	defer n.Stop()

	// Pre-state: register "alice" so updates are valid
	require.NoError(b, seedRegisteredDomain(n, "alice"))

	// Prepare txs (unique or toggling)
	txs := make([]*types.Transaction, b.N)
	for i := 0; i < b.N; i++ {
		name := "alice" // or fmt.Sprintf("alice-%d", i) if your state needs uniqueness
		addr := n.conf.Socket.GetAddress()
		txs[i] = NewNameUpdateTx(addr, name, addr, 1, n.Sign(addr))
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		require.NoError(b, n.ApplyTx(txs[i]))
	}

}
