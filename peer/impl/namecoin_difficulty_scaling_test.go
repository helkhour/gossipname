package impl

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/transport/channel"
	"go.dedis.ch/cs438/types"
)

// TestNameCoin_DifficultyScaling tests REAL difficulty scaling with the updated PoW implementation
func TestNameCoin_DifficultyScaling(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping difficulty scaling test in short mode")
	}

	transp := channel.NewTransport()
	testNode := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	defer testNode.Stop()

	peer := testNode.Peer.(*node)
	addr := testNode.GetAddr()

	// Test different difficulty levels (1-2 only, as 3+ takes VERY long!)
	// Difficulty 1: ~0.01s per block
	// Difficulty 2: ~2-5s per block (256× harder)
	// Difficulty 3: ~10 minutes per block (256× harder again) - TOO SLOW!
	difficulties := []int{1, 2}
	blocksPerDifficulty := 5 // Mine 5 blocks per difficulty level

	fmt.Println("\n╔══════════════════════════════════════════════════════════╗")
	fmt.Println("║   DIFFICULTY SCALING TEST (With Real PoW Scaling!)      ║")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()
	fmt.Println("Testing how mining time ACTUALLY scales with difficulty...")
	fmt.Println("Each difficulty level requires one more leading zero byte.")
	fmt.Println()

	results := make(map[int][]float64) // difficulty -> mining times

	for _, diff := range difficulties {
		fmt.Printf("Testing Difficulty %d (%d leading zero bytes)...\n", diff, diff)
		
		times := make([]float64, 0, blocksPerDifficulty)

		for i := 0; i < blocksPerDifficulty; i++ {
			// Create a simple transaction
			domain := fmt.Sprintf("diff-test-%d-%d.bit", diff, i)
			salt := []byte(fmt.Sprintf("salt-%d-%d", diff, i))
			nameHash := types.ComputeTxNameHash(domain, salt)
			tx := NewNameNewTx(addr, nameHash, 2, peer.Sign(addr))

			// Encode to blockchain transaction
			btx := encodeNamecoinTxToBlockTx(tx)
			require.NotNil(t, btx, "Transaction should encode")

			// Mine with custom difficulty and measure time
			start := time.Now()
			blk := peer.MineBlockWithDifficulty([]*blockchain.Transaction{btx}, diff)
			elapsed := time.Since(start).Seconds()

			require.NotNil(t, blk, "Block should be mined")
			require.Equal(t, diff, blk.Difficulty, "Block should have correct difficulty")
			
			// Verify the hash meets the difficulty requirement
			validZeros := 0
			for j := 0; j < len(blk.Hash) && j < diff; j++ {
				if blk.Hash[j] == 0 {
					validZeros++
				} else {
					break
				}
			}
			require.GreaterOrEqual(t, validZeros, diff, 
				"Block hash should have at least %d leading zero bytes", diff)

			times = append(times, elapsed)
			fmt.Printf("  Block %d: %.3fs (hash: %x...)\n", i+1, elapsed, blk.Hash[:8])
		}

		results[diff] = times
		fmt.Println()
	}

	// Calculate and display statistics
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("                   RESULTS SUMMARY")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("%-12s %-10s %-10s %-10s %-10s\n", "Difficulty", "Min (s)", "Max (s)", "Avg (s)", "Median (s)")
	fmt.Println("───────────────────────────────────────────────────────────")

	for _, diff := range difficulties {
		times := results[diff]
		min, max, avg, median := calculateStats(times)
		fmt.Printf("%-12d %-10.3f %-10.3f %-10.3f %-10.3f\n", diff, min, max, avg, median)
	}

	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()

	// Show scaling ratios
	fmt.Println("SCALING ANALYSIS:")
	fmt.Println("═══════════════════════════════════════════════════════════")
	for i := 1; i < len(difficulties); i++ {
		prevDiff := difficulties[i-1]
		currDiff := difficulties[i]
		
		_, _, avgPrev, _ := calculateStats(results[prevDiff])
		_, _, avgCurr, _ := calculateStats(results[currDiff])

		ratio := avgCurr / avgPrev
		expectedRatio := 256.0 // Each additional zero byte = 256× harder
		
		fmt.Printf("Difficulty %d → %d:\n", prevDiff, currDiff)
		fmt.Printf("  Average time: %.3fs → %.3fs\n", avgPrev, avgCurr)
		fmt.Printf("  Actual ratio: %.1fx\n", ratio)
		fmt.Printf("  Expected ratio: ~%.0fx (each zero byte = 256× harder)\n", expectedRatio)
		fmt.Printf("  Efficiency: %.1f%%\n\n", (ratio/expectedRatio)*100)
	}

	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()

	// Verify difficulty actually scales (each level should be significantly harder)
	for i := 1; i < len(difficulties); i++ {
		prevDiff := difficulties[i-1]
		currDiff := difficulties[i]
		
		_, _, avgPrev, _ := calculateStats(results[prevDiff])
		_, _, avgCurr, _ := calculateStats(results[currDiff])

		// Each additional zero byte should make it at least 10× harder on average
		// (Theoretical is 256×, but we use 10× as conservative threshold due to variance)
		require.Greater(t, avgCurr, avgPrev*10.0, 
			"Difficulty %d should be at least 10× harder than difficulty %d", currDiff, prevDiff)
		
		fmt.Printf("✅ Verified: Difficulty %d is %.0fx harder than difficulty %d\n", 
			currDiff, avgCurr/avgPrev, prevDiff)
	}

	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("  ✅ DIFFICULTY SCALING WORKING CORRECTLY!")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("Mining time now scales exponentially with difficulty! 🎉")
	fmt.Println()
}

// Note: calculateStats function is defined in namecoin_performance_test.go

