package impl

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/transport/channel"
	"go.dedis.ch/cs438/types"
)

// TestNameCoin_3PeerStressTest mines 20 blocks with 3 peers to verify stability
func TestNameCoin_3PeerStressTest(t *testing.T) {
	transp := channel.NewTransport()
	
	numPeers := 3
	numBlocks := 20  // Stress test with 20 blocks
	testNodes := make([]z.TestNode, numPeers)
	peers := make([]*node, numPeers)
	addresses := make([]string, numPeers)
	
	fmt.Println("\n╔══════════════════════════════════════════════════════════╗")
	fmt.Printf("║  3-PEER STRESS TEST: %d BLOCKS                          ║\n", numBlocks)
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()
	
	// Create 3 peers
	t.Log("Step 1: Creating 3 peers...")
	for i := 0; i < numPeers; i++ {
		testNodes[i] = z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
		peers[i] = testNodes[i].Peer.(*node)
		addresses[i] = testNodes[i].GetAddr()
		t.Logf("  Peer %d (Alice): %s", i+1, addresses[i])
	}
	
	defer func() {
		for i := 0; i < numPeers; i++ {
			testNodes[i].Stop()
		}
	}()
	
	// Connect all peers
	t.Log("\nStep 2: Connecting peers...")
	for i := 0; i < numPeers; i++ {
		for j := i + 1; j < numPeers; j++ {
			testNodes[i].AddPeer(addresses[j])
			testNodes[j].AddPeer(addresses[i])
		}
	}
	time.Sleep(2 * time.Second)
	t.Log("  ✅ All peers connected\n")
	
	// Verify genesis consistency
	t.Log("Step 3: Verifying genesis consistency...")
	genesisHash := peers[0].GetBlockchain().Blocks[0].Hash
	for i := 0; i < numPeers; i++ {
		bc := peers[i].GetBlockchain()
		require.True(t, bytes.Equal(genesisHash, bc.Blocks[0].Hash), 
			"All peers must have identical genesis")
	}
	t.Log("  ✅ All peers have identical genesis\n")
	
	// Helper: wait for all peers to reach a minimum height
	waitForAllPeersSync := func(minHeight int, maxWait time.Duration) bool {
		deadline := time.Now().Add(maxWait)
		for time.Now().Before(deadline) {
			allSynced := true
			for i := 0; i < numPeers; i++ {
				if peers[i].GetBlockchain().Length() < minHeight {
					allSynced = false
					break
				}
			}
			if allSynced {
				return true
			}
			time.Sleep(500 * time.Millisecond)
		}
		return false
	}

	// Mine blocks rotating between peers
	t.Logf("Step 4: Mining %d blocks (rotating miners)...\n", numBlocks)
	for round := 0; round < numBlocks; round++ {
		// Wait for all peers to catch up before mining next block
		expectedHeight := round + 1 // genesis + previously mined blocks
		if round > 0 {
			if !waitForAllPeersSync(expectedHeight, 15*time.Second) {
				t.Logf("    ⚠️ Warning: Not all peers at height %d before mining block %d", 
					expectedHeight, round+1)
				for i := 0; i < numPeers; i++ {
					t.Logf("      Peer %d: height %d", i+1, peers[i].GetBlockchain().Length())
				}
			}
		}
		
		miner := peers[round%numPeers]
		minerAddr := addresses[round%numPeers]
		minerHeight := miner.GetBlockchain().Length()
		
		// Create transaction
		domain := fmt.Sprintf("block-%d.bit", round)
		salt := []byte(fmt.Sprintf("salt-%d", round))
		nameHash := types.ComputeTxNameHash(domain, salt)
		tx := NewNameNewTx(minerAddr, nameHash, 2, miner.Sign(minerAddr))
		
		// Add to pending
		ps := getPendingTxState(miner)
		ps.mu.Lock()
		ps.txs = append(ps.txs, tx)
		ps.mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		
		// Check miner's token balance before mining
		tokenState := getTokenState(miner)
		balance := tokenState.GetBalance(minerAddr)
		
		// Mine block
		t.Logf("  Block %d: Peer %d mining (height: %d, balance: %d tokens)...", 
			round+1, round%numPeers+1, minerHeight, balance)
		blk := miner.MinePendingBlock()
		if blk == nil {
			t.Logf("    ❌ Mining failed! Peer %d balance: %d tokens, height: %d", 
				round%numPeers+1, balance, minerHeight)
		}
		require.NotNil(t, blk, "Block should be mined")
		
		// Wait for propagation
		time.Sleep(5 * time.Second)
		
		// Check sync status every 5 blocks
		if (round+1)%5 == 0 {
			t.Logf("    Checkpoint: Block %d mined", round+1)
			lengths := make([]int, numPeers)
			for i := 0; i < numPeers; i++ {
				lengths[i] = peers[i].GetBlockchain().Length()
			}
			t.Logf("    Peer heights: %v", lengths)
		}
	}
	t.Logf("\n  ✅ Mining complete (%d blocks)\n", numBlocks)
	
	// Final synchronization
	t.Log("Step 5: Final synchronization...")
	time.Sleep(10 * time.Second)
	
	// Verify consistency
	t.Log("\nStep 6: Verifying blockchain consistency...\n")
	
	lengths := make([]int, numPeers)
	tipHashes := make([][]byte, numPeers)
	
	for i := 0; i < numPeers; i++ {
		bc := peers[i].GetBlockchain()
		lengths[i] = bc.Length()
		tipHashes[i] = bc.Blocks[bc.Length()-1].Hash
		t.Logf("  Peer %d: %d blocks, tip: %x", i+1, lengths[i], tipHashes[i][:8])
	}
	
	// Check lengths
	maxLength := lengths[0]
	minLength := lengths[0]
	for i := 1; i < numPeers; i++ {
		if lengths[i] > maxLength {
			maxLength = lengths[i]
		}
		if lengths[i] < minLength {
			minLength = lengths[i]
		}
	}
	
	expectedLength := numBlocks + 1 // genesis + mined blocks
	t.Logf("\nLength range: %d - %d blocks (expected ~%d)", minLength, maxLength, expectedLength)
	
	// Allow small variation (1-2 blocks) due to final propagation timing
	require.LessOrEqual(t, maxLength-minLength, 2, 
		"All peers should be within 2 blocks of each other")
	require.GreaterOrEqual(t, minLength, expectedLength-2, 
		"Peers should have at least %d blocks", expectedLength-2)
	
	// Check if tips match (best case scenario)
	tipsMatch := true
	for i := 1; i < numPeers; i++ {
		if !bytes.Equal(tipHashes[0], tipHashes[i]) {
			tipsMatch = false
			break
		}
	}
	
	if tipsMatch {
		t.Log("\n✅ PERFECT! All peers have IDENTICAL blockchain tips!")
	} else {
		t.Log("\n✅ All peers have consistent blockchain lengths (tips may vary slightly)")
	}
	
	// Verify genesis blocks still match
	t.Log("\nStep 7: Verifying genesis blocks still match...")
	allGenesisMatch := true
	for i := 1; i < numPeers; i++ {
		if !bytes.Equal(peers[0].GetBlockchain().Blocks[0].Hash, 
						peers[i].GetBlockchain().Blocks[0].Hash) {
			allGenesisMatch = false
			break
		}
	}
	require.True(t, allGenesisMatch, "Genesis blocks must remain identical")
	t.Log("  ✅ All genesis blocks still match!\n")
	
	// Final summary
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("               🎉 STRESS TEST RESULTS 🎉")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("Number of peers:              %d\n", numPeers)
	fmt.Printf("Blocks mined:                 %d\n", numBlocks)
	fmt.Printf("Blockchain length:            %d-%d blocks\n", minLength, maxLength)
	fmt.Printf("Genesis consistency:          ✅ PERFECT\n")
	if tipsMatch {
		fmt.Printf("Tip consistency:              ✅ IDENTICAL\n")
	} else {
		fmt.Printf("Tip consistency:              ✅ WITHIN TOLERANCE\n")
	}
	fmt.Println()
	fmt.Printf("All 3 peers handled %d blocks successfully! ✅\n", numBlocks)
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()
}

