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

// TestNameCoin_3Peers_20Blocks tests that 3 peers can maintain consistency
// through 20 blocks of mining activity
func TestNameCoin_3Peers_20Blocks(t *testing.T) {
	transp := channel.NewTransport()
	
	// Create 3 peers
	alice := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	bob := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	charlie := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	
	aliceNode := alice.Peer.(*node)
	bobNode := bob.Peer.(*node)
	charlieNode := charlie.Peer.(*node)
	
	aliceAddr := alice.GetAddr()
	bobAddr := bob.GetAddr()
	charlieAddr := charlie.GetAddr()
	
	defer alice.Stop()
	defer bob.Stop()
	defer charlie.Stop()
	
	fmt.Println("\n╔══════════════════════════════════════════════════════════╗")
	fmt.Printf("║  3-PEER STRESS TEST: 20 BLOCKS                           ║\n")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()
	
	// Connect all peers in a mesh
	t.Log("Step 1: Creating peer mesh...")
	alice.AddPeer(bobAddr)
	alice.AddPeer(charlieAddr)
	bob.AddPeer(aliceAddr)
	bob.AddPeer(charlieAddr)
	charlie.AddPeer(aliceAddr)
	charlie.AddPeer(bobAddr)
	time.Sleep(2 * time.Second)
	t.Log("  ✅ All peers connected\n")
	
	// Verify genesis consistency
	t.Log("Step 2: Verifying hardcoded genesis...")
	aliceGenesis := aliceNode.GetBlockchain().Blocks[0].Hash
	bobGenesis := bobNode.GetBlockchain().Blocks[0].Hash
	charlieGenesis := charlieNode.GetBlockchain().Blocks[0].Hash
	
	require.True(t, bytes.Equal(aliceGenesis, bobGenesis), "Alice and Bob must have same genesis")
	require.True(t, bytes.Equal(bobGenesis, charlieGenesis), "Bob and Charlie must have same genesis")
	t.Logf("  Genesis hash: %x", aliceGenesis[:16])
	t.Log("  ✅ All peers have identical genesis\n")
	
	// Helper: Wait for all peers to reach a minimum height
	waitForSync := func(minHeight int, maxWait time.Duration) bool {
		deadline := time.Now().Add(maxWait)
		for time.Now().Before(deadline) {
			if aliceNode.GetBlockchain().Length() >= minHeight &&
			   bobNode.GetBlockchain().Length() >= minHeight &&
			   charlieNode.GetBlockchain().Length() >= minHeight {
				return true
			}
			time.Sleep(300 * time.Millisecond)
		}
		return false
	}
	
	// Mine 20 blocks with domain registrations
	t.Log("Step 3: Mining 20 blocks...")
	miners := []*node{aliceNode, bobNode, charlieNode}
	minerAddrs := []string{aliceAddr, bobAddr, charlieAddr}
	minerNames := []string{"Alice", "Bob", "Charlie"}
	
	for i := 0; i < 20; i++ {
		minerIdx := i % 3
		miner := miners[minerIdx]
		minerAddr := minerAddrs[minerIdx]
		minerName := minerNames[minerIdx]
		
		// Wait for all peers to be synchronized before mining
		expectedHeight := i + 1 // genesis + blocks so far
		if i > 0 {
			if !waitForSync(expectedHeight, 15*time.Second) {
				t.Logf("    ⚠️ Sync timeout at round %d (heights: A=%d, B=%d, C=%d)", 
					i, aliceNode.GetBlockchain().Length(), 
					bobNode.GetBlockchain().Length(), 
					charlieNode.GetBlockchain().Length())
			}
		}
		
		// Create a domain registration transaction
		domain := fmt.Sprintf("block%d.bit", i)
		salt := []byte(fmt.Sprintf("salt%d", i))
		nameHash := types.ComputeTxNameHash(domain, salt)
		tx := NewNameNewTx(minerAddr, nameHash, 2, miner.Sign(minerAddr))
		
		// Add to pending pool
		ps := getPendingTxState(miner)
		ps.mu.Lock()
		ps.txs = append(ps.txs, tx)
		ps.mu.Unlock()
		time.Sleep(100 * time.Millisecond)
		
		// Mine the block
		currentHeight := miner.GetBlockchain().Length()
		t.Logf("  Block %d/%d: %s mining from height %d...", i+1, 20, minerName, currentHeight)
		blk := miner.MinePendingBlock()
		if blk == nil {
			t.Logf("    ⚠️ Mining returned nil (heights: A=%d, B=%d, C=%d)", 
				aliceNode.GetBlockchain().Length(), 
				bobNode.GetBlockchain().Length(), 
				charlieNode.GetBlockchain().Length())
			// Add transaction back and retry
			ps.mu.Lock()
			ps.txs = append(ps.txs, tx)
			ps.mu.Unlock()
			time.Sleep(500 * time.Millisecond)
			blk = miner.MinePendingBlock()
		}
		require.NotNil(t, blk, "Block %d should be mined", i+1)
		
		// Wait for propagation (3 peers = moderate delay)
		time.Sleep(5 * time.Second)
		
		// Check sync every 5 blocks
		if (i+1)%5 == 0 {
			aliceHeight := aliceNode.GetBlockchain().Length()
			bobHeight := bobNode.GetBlockchain().Length()
			charlieHeight := charlieNode.GetBlockchain().Length()
			
			t.Logf("    Heights: Alice=%d, Bob=%d, Charlie=%d", aliceHeight, bobHeight, charlieHeight)
			
			// All should be within 2 blocks of each other
			maxHeight := max(aliceHeight, max(bobHeight, charlieHeight))
			minHeight := min(aliceHeight, min(bobHeight, charlieHeight))
			require.LessOrEqual(t, maxHeight-minHeight, 2, 
				"After block %d, all peers should be within 2 blocks", i+1)
		}
	}
	t.Log("  ✅ 20 blocks mined\n")
	
	// Final synchronization
	t.Log("Step 4: Final synchronization...")
	time.Sleep(10 * time.Second)
	
	// Verify final state
	t.Log("\nStep 5: Verifying final blockchain state...\n")
	
	aliceBC := aliceNode.GetBlockchain()
	bobBC := bobNode.GetBlockchain()
	charlieBC := charlieNode.GetBlockchain()
	
	aliceHeight := aliceBC.Length()
	bobHeight := bobBC.Length()
	charlieHeight := charlieBC.Length()
	
	t.Logf("  Alice:   %d blocks, tip: %x", aliceHeight, aliceBC.LastBlock().Hash[:8])
	t.Logf("  Bob:     %d blocks, tip: %x", bobHeight, bobBC.LastBlock().Hash[:8])
	t.Logf("  Charlie: %d blocks, tip: %x", charlieHeight, charlieBC.LastBlock().Hash[:8])
	
	// All should have the same length (or within 1 block)
	maxHeight := max(aliceHeight, max(bobHeight, charlieHeight))
	minHeight := min(aliceHeight, min(bobHeight, charlieHeight))
	
	require.LessOrEqual(t, maxHeight-minHeight, 1, "All peers should have similar blockchain length")
	t.Logf("\n  Length range: %d-%d blocks (difference: %d)", minHeight, maxHeight, maxHeight-minHeight)
	
	// Verify block-by-block consistency for common prefix
	t.Log("\n  Verifying block-by-block consistency...")
	commonLength := minHeight
	allMatch := true
	
	for i := 0; i < commonLength; i++ {
		aliceBlock := aliceBC.Blocks[i]
		bobBlock := bobBC.Blocks[i]
		charlieBlock := charlieBC.Blocks[i]
		
		aliceBobMatch := bytes.Equal(aliceBlock.Hash, bobBlock.Hash)
		bobCharlieMatch := bytes.Equal(bobBlock.Hash, charlieBlock.Hash)
		
		if !aliceBobMatch || !bobCharlieMatch {
			t.Logf("    Block %d: MISMATCH", i)
			t.Logf("      Alice:   %x", aliceBlock.Hash[:8])
			t.Logf("      Bob:     %x", bobBlock.Hash[:8])
			t.Logf("      Charlie: %x", charlieBlock.Hash[:8])
			allMatch = false
		}
	}
	
	if allMatch {
		t.Logf("    ✅ All %d blocks are IDENTICAL across all peers!", commonLength)
	} else {
		t.Log("    ⚠️ Some blocks don't match")
	}
	
	require.True(t, allMatch, "All blocks in common prefix should be identical")
	
	// Verify tips match (best case)
	aliceTip := aliceBC.LastBlock().Hash
	bobTip := bobBC.LastBlock().Hash
	charlieTip := charlieBC.LastBlock().Hash
	
	tipsMatch := bytes.Equal(aliceTip, bobTip) && bytes.Equal(bobTip, charlieTip)
	if tipsMatch {
		t.Log("\n  ✅ All blockchain tips are IDENTICAL!")
	}
	
	// Verify token economy
	t.Log("\nStep 6: Verifying token economy...")
	
	aliceTokens := getTokenState(aliceNode)
	bobTokens := getTokenState(bobNode)
	charlieTokens := getTokenState(charlieNode)
	
	aliceBalance := aliceTokens.GetBalance(aliceAddr)
	bobBalance := bobTokens.GetBalance(bobAddr)
	charlieBalance := charlieTokens.GetBalance(charlieAddr)
	
	t.Logf("  Alice balance:   %d tokens", aliceBalance)
	t.Logf("  Bob balance:     %d tokens", bobBalance)
	t.Logf("  Charlie balance: %d tokens", charlieBalance)
	
	// Each peer should have earned rewards from mining
	// Initial 5 + (20 tokens reward - 2 tokens fee) * blocks_mined
	// With 20 blocks split among 3 peers, each mined ~6-7 blocks
	require.Greater(t, aliceBalance, uint64(100), "Alice should have earned mining rewards")
	require.Greater(t, bobBalance, uint64(100), "Bob should have earned mining rewards")
	require.Greater(t, charlieBalance, uint64(100), "Charlie should have earned mining rewards")
	
	t.Log("  ✅ Token economy working correctly\n")
	
	// Summary
	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("               🎉 STRESS TEST COMPLETE! 🎉")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("✅ 3 peers maintained consensus through 20 blocks\n")
	fmt.Printf("✅ All peers have %d-%d blocks\n", minHeight, maxHeight)
	fmt.Printf("✅ All blocks in common prefix are identical\n")
	if tipsMatch {
		fmt.Printf("✅ All peers have the SAME blockchain tip\n")
	}
	fmt.Printf("✅ Token economy working (all balances > 100 tokens)\n")
	fmt.Println()
	fmt.Println("This proves the system can handle sustained mining")
	fmt.Println("activity across multiple peers!")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()
}

// Helper functions
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

