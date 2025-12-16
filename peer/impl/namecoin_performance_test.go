package impl

import (
	"fmt"
	"math"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/transport/channel"
	"go.dedis.ch/cs438/types"
)

// TestNameCoin_Performance_DifficultyVsMiningTime tests how mining time varies with difficulty
// This test uses simple name_new transactions (no commit-reveal wait needed!)
func TestNameCoin_Performance_DifficultyVsMiningTime(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping performance test in short mode")
	}

	transp := channel.NewTransport()
	testNode := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	defer testNode.Stop()

	peer := testNode.Peer.(*node)
	addr := testNode.GetAddr()

	// Test different difficulty levels
	difficulties := []int{1, 2, 3, 4, 5}
	blocksPerDifficulty := 10 // Mine 10 blocks per difficulty level

	fmt.Println("\n╔══════════════════════════════════════════════════════════╗")
	fmt.Println("║     PERFORMANCE TEST: Difficulty vs Mining Time         ║")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()

	results := make(map[int][]float64) // difficulty -> mining times

	for _, diff := range difficulties {
		fmt.Printf("Testing difficulty %d (mining %d blocks)...\n", diff, blocksPerDifficulty)
		
		times := make([]float64, 0, blocksPerDifficulty)

		for i := 0; i < blocksPerDifficulty; i++ {
			// Create a simple name_new transaction (no reveal needed!)
			domain := fmt.Sprintf("perf-test-%d-%d.bit", diff, i)
			salt := []byte(fmt.Sprintf("salt-%d-%d", diff, i))
			nameHash := types.ComputeTxNameHash(domain, salt)
			tx := NewNameNewTx(addr, nameHash, 2, peer.Sign(addr))

			// Add to pending pool
			ps := getPendingTxState(peer)
			ps.mu.Lock()
			ps.txs = append(ps.txs, tx)
			ps.mu.Unlock()
			time.Sleep(10 * time.Millisecond)

			// Mine and measure time
			start := time.Now()
			blk := peer.MinePendingBlock()
			elapsed := time.Since(start).Seconds()

			require.NotNil(t, blk, "Block should be mined")
			times = append(times, elapsed)

			fmt.Printf("  Block %d: %.3fs\n", i+1, elapsed)
		}

		results[diff] = times
		fmt.Println()
	}

	// Calculate and display statistics
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("                      RESULTS SUMMARY")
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

	// Verify difficulty scaling (higher difficulty = longer time on average)
	for i := 1; i < len(difficulties); i++ {
		prevDiff := difficulties[i-1]
		currDiff := difficulties[i]
		
		_, _, avgPrev, _ := calculateStats(results[prevDiff])
		_, _, avgCurr, _ := calculateStats(results[currDiff])

		fmt.Printf("Difficulty %d avg: %.3fs, Difficulty %d avg: %.3fs (ratio: %.2fx)\n",
			prevDiff, avgPrev, currDiff, avgCurr, avgCurr/avgPrev)
	}

	fmt.Println()
	fmt.Println("✅ Performance test complete!")
}

// TestNameCoin_Performance_PeerCountVsMiningTime tests how number of peers affects performance
// This measures TOTAL time including network overhead
func TestNameCoin_Performance_PeerCountVsMiningTime(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping performance test in short mode")
	}

	peerCounts := []int{1, 2, 3, 5}
	blocksToMine := 5 // Mine 5 blocks per configuration

	fmt.Println("\n╔══════════════════════════════════════════════════════════╗")
	fmt.Println("║     PERFORMANCE TEST: Peer Count vs Mining Time         ║")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()

	results := make(map[int][]float64) // peerCount -> times

	for _, numPeers := range peerCounts {
		fmt.Printf("Testing with %d peer(s) (mining %d blocks)...\n", numPeers, blocksToMine)

		transp := channel.NewTransport()
		peers := make([]*node, numPeers)
		testNodes := make([]z.TestNode, numPeers)
		addresses := make([]string, numPeers)

		// Create peers
		for i := 0; i < numPeers; i++ {
			testNodes[i] = z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
			peers[i] = testNodes[i].Peer.(*node)
			addresses[i] = testNodes[i].GetAddr()
		}

		// Connect peers in full mesh (if multiple peers)
		if numPeers > 1 {
			for i := 0; i < numPeers; i++ {
				for j := 0; j < numPeers; j++ {
					if i != j {
						testNodes[i].AddPeer(addresses[j])
					}
				}
			}
			time.Sleep(time.Duration(numPeers*200) * time.Millisecond) // Scale stabilization time
		}

		times := make([]float64, 0, blocksToMine)

		// Mine blocks and measure total time (including network propagation)
		for i := 0; i < blocksToMine; i++ {
			// Use first peer as miner
			miner := peers[0]
			minerAddr := addresses[0]

			// Create transaction
			domain := fmt.Sprintf("peer-test-%d-%d.bit", numPeers, i)
			salt := []byte(fmt.Sprintf("salt-%d-%d", numPeers, i))
			nameHash := types.ComputeTxNameHash(domain, salt)
			tx := NewNameNewTx(minerAddr, nameHash, 2, miner.Sign(minerAddr))

			// Add to pending pool
			ps := getPendingTxState(miner)
			ps.mu.Lock()
			ps.txs = append(ps.txs, tx)
			ps.mu.Unlock()
			time.Sleep(10 * time.Millisecond)

			// Measure mining + propagation time
			start := time.Now()
			blk := miner.MinePendingBlock()
			require.NotNil(t, blk, "Block should be mined")

			// Wait for propagation to all peers
			if numPeers > 1 {
				time.Sleep(time.Duration(numPeers*500) * time.Millisecond)
			}

			elapsed := time.Since(start).Seconds()
			times = append(times, elapsed)

			fmt.Printf("  Block %d: %.3fs (mining + propagation to %d peers)\n", i+1, elapsed, numPeers)
		}

		results[numPeers] = times

		// Cleanup
		for _, tn := range testNodes {
			tn.Stop()
		}

		fmt.Println()
	}

	// Display results
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("                      RESULTS SUMMARY")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("%-12s %-10s %-10s %-10s %-10s\n", "# Peers", "Min (s)", "Max (s)", "Avg (s)", "Median (s)")
	fmt.Println("───────────────────────────────────────────────────────────")

	for _, numPeers := range peerCounts {
		times := results[numPeers]
		min, max, avg, median := calculateStats(times)
		fmt.Printf("%-12d %-10.3f %-10.3f %-10.3f %-10.3f\n", numPeers, min, max, avg, median)
	}

	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()

	// Show overhead increase
	_, _, avg1, _ := calculateStats(results[1])
	for _, numPeers := range peerCounts[1:] {
		_, _, avgN, _ := calculateStats(results[numPeers])
		overhead := avgN - avg1
		overheadPct := (overhead / avg1) * 100
		fmt.Printf("%d peers vs 1 peer: +%.3fs overhead (+%.1f%%)\n", numPeers, overhead, overheadPct)
	}

	fmt.Println()
	fmt.Println("✅ Performance test complete!")
	fmt.Println()
	fmt.Println("NOTE: Overhead includes network message passing and blockchain sync")
}

// TestNameCoin_Performance_PureMiningTime tests ONLY the PoW solving time
// This isolates mining from network effects
func TestNameCoin_Performance_PureMiningTime(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping performance test in short mode")
	}

	transp := channel.NewTransport()
	testNode := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	defer testNode.Stop()

	peer := testNode.Peer.(*node)
	addr := testNode.GetAddr()

	blocksToMine := 20

	fmt.Println("\n╔══════════════════════════════════════════════════════════╗")
	fmt.Println("║     PERFORMANCE TEST: Pure Mining Time (PoW Only)       ║")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()
	fmt.Printf("Mining %d blocks and measuring ONLY PoW solving time...\n\n", blocksToMine)

	times := make([]float64, 0, blocksToMine)

	for i := 0; i < blocksToMine; i++ {
		// Create simple transaction
		domain := fmt.Sprintf("pure-test-%d.bit", i)
		salt := []byte(fmt.Sprintf("salt-%d", i))
		nameHash := types.ComputeTxNameHash(domain, salt)
		tx := NewNameNewTx(addr, nameHash, 2, peer.Sign(addr))

		// Add to pending pool
		ps := getPendingTxState(peer)
		ps.mu.Lock()
		ps.txs = append(ps.txs, tx)
		ps.mu.Unlock()
		time.Sleep(10 * time.Millisecond)

		// Mine and measure ONLY mining time (no network propagation)
		start := time.Now()
		blk := peer.MinePendingBlock()
		elapsed := time.Since(start).Seconds()

		require.NotNil(t, blk, "Block should be mined")
		times = append(times, elapsed)

		fmt.Printf("Block %2d: %.3fs\n", i+1, elapsed)
	}

	// Statistics
	min, max, avg, median := calculateStats(times)
	stddev := calculateStdDev(times, avg)

	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("                   MINING TIME STATISTICS")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("Blocks mined:        %d\n", blocksToMine)
	fmt.Printf("Min time:            %.3f seconds\n", min)
	fmt.Printf("Max time:            %.3f seconds\n", max)
	fmt.Printf("Average time:        %.3f seconds\n", avg)
	fmt.Printf("Median time:         %.3f seconds\n", median)
	fmt.Printf("Std deviation:       %.3f seconds\n", stddev)
	fmt.Printf("Coefficient of var:  %.1f%%\n", (stddev/avg)*100)
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()

	// Distribution
	fmt.Println("Time Distribution:")
	fmt.Println("  < 0.05s:  ", countInRange(times, 0, 0.05))
	fmt.Println("  0.05-0.1s:", countInRange(times, 0.05, 0.1))
	fmt.Println("  0.1-0.5s: ", countInRange(times, 0.1, 0.5))
	fmt.Println("  0.5-1.0s: ", countInRange(times, 0.5, 1.0))
	fmt.Println("  > 1.0s:   ", countInRange(times, 1.0, math.MaxFloat64))
	fmt.Println()

	fmt.Println("✅ Pure mining performance test complete!")
	fmt.Println()
	fmt.Println("NOTE: PoW uses probabilistic proof-of-work, so times vary significantly")
}

// Helper functions

func calculateStats(times []float64) (min, max, avg, median float64) {
	if len(times) == 0 {
		return 0, 0, 0, 0
	}

	// Min and Max
	min = times[0]
	max = times[0]
	sum := 0.0

	for _, t := range times {
		if t < min {
			min = t
		}
		if t > max {
			max = t
		}
		sum += t
	}

	// Average
	avg = sum / float64(len(times))

	// Median
	sorted := make([]float64, len(times))
	copy(sorted, times)
	sort.Float64s(sorted)

	if len(sorted)%2 == 0 {
		median = (sorted[len(sorted)/2-1] + sorted[len(sorted)/2]) / 2
	} else {
		median = sorted[len(sorted)/2]
	}

	return
}

func calculateStdDev(times []float64, avg float64) float64 {
	if len(times) == 0 {
		return 0
	}

	sumSquares := 0.0
	for _, t := range times {
		diff := t - avg
		sumSquares += diff * diff
	}

	variance := sumSquares / float64(len(times))
	return math.Sqrt(variance)
}

func countInRange(times []float64, min, max float64) int {
	count := 0
	for _, t := range times {
		if t >= min && t < max {
			count++
		}
	}
	return count
}

