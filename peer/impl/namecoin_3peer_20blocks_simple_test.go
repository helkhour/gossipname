package impl

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/transport/channel"
)

// TestNameCoin_3Peers_20Blocks_SimpleMining tests that 3 peers can stay in sync
// when one peer mines 20 blocks (avoids multi-miner race conditions)
func TestNameCoin_3Peers_20Blocks_SimpleMining(t *testing.T) {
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
	fmt.Printf("║  3-PEER SIMPLE TEST: 20 BLOCKS (ALICE MINING)           ║\n")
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
	t.Logf("  Peers: Alice=%s, Bob=%s, Charlie=%s", aliceAddr, bobAddr, charlieAddr)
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
	
	// Alice mines 20 blocks (avoids multi-miner race conditions)
	t.Log("Step 3: Alice mining 20 blocks...")
	
	for i := 0; i < 20; i++ {
		// Create a domain registration transaction
		domain := fmt.Sprintf("block%d.bit", i)
		salt := []byte(fmt.Sprintf("salt%d", i))
		
		// Ensure transaction is added to pending
		addTransaction := func() {
			tx := NewNameNewTx(aliceAddr, []byte(domain+string(salt)), 2, aliceNode.Sign(aliceAddr))
			ps := getPendingTxState(aliceNode)
			ps.mu.Lock()
			ps.txs = append(ps.txs, tx)
			ps.mu.Unlock()
		}
		
		addTransaction()
		time.Sleep(100 * time.Millisecond)
		
		// Mine the block (retry if nil)
		t.Logf("  Block %d/20: Mining...", i+1)
		var blk *blockchain.Block
		for attempt := 0; attempt < 3; attempt++ {
			blk = aliceNode.MinePendingBlock()
			if blk != nil {
				break
			}
			// Mining returned nil, add transaction again and retry
			t.Logf("    Retry %d: Mining returned nil, retrying...", attempt+1)
			addTransaction()
			time.Sleep(500 * time.Millisecond)
		}
		require.NotNil(t, blk, "Block %d should be mined after retries", i+1)
		
		// Wait for propagation to Bob and Charlie
		time.Sleep(4 * time.Second)
		
		// Check sync every 5 blocks
		if (i+1)%5 == 0 {
			aliceHeight := aliceNode.GetBlockchain().Length()
			bobHeight := bobNode.GetBlockchain().Length()
			charlieHeight := charlieNode.GetBlockchain().Length()
			
			t.Logf("    Heights after block %d: Alice=%d, Bob=%d, Charlie=%d", 
				i+1, aliceHeight, bobHeight, charlieHeight)
			
			// Bob and Charlie should be within 1 block of Alice
			require.LessOrEqual(t, aliceHeight-bobHeight, 1, 
				"Bob should be within 1 block after block %d", i+1)
			require.LessOrEqual(t, aliceHeight-charlieHeight, 1, 
				"Charlie should be within 1 block after block %d", i+1)
		}
	}
	t.Log("  ✅ 20 blocks mined\n")
	
	// Final synchronization
	t.Log("Step 4: Final synchronization...")
	time.Sleep(8 * time.Second)
	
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
	
	// All should have 21 blocks (genesis + 20 mined)
	require.Equal(t, 21, aliceHeight, "Alice should have 21 blocks")
	require.GreaterOrEqual(t, bobHeight, 20, "Bob should have at least 20 blocks")
	require.GreaterOrEqual(t, charlieHeight, 20, "Charlie should have at least 20 blocks")
	
	maxHeight := max3(aliceHeight, bobHeight, charlieHeight)
	minHeight := min3(aliceHeight, bobHeight, charlieHeight)
	
	t.Logf("\n  Length range: %d-%d blocks (difference: %d)", minHeight, maxHeight, maxHeight-minHeight)
	require.LessOrEqual(t, maxHeight-minHeight, 1, "All peers should be within 1 block")
	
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
			break
		}
	}
	
	if allMatch {
		t.Logf("    ✅ All %d blocks are IDENTICAL across all peers!", commonLength)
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
	
	// Alice should have earned from all 20 blocks:
	// 5 (initial) + 20 * (20 reward - 2 fee) = 5 + 20*18 = 365 tokens
	expectedAlice := uint64(5 + 20*18)
	require.Equal(t, expectedAlice, aliceBalance, "Alice should have correct token balance")
	
	// Bob and Charlie should still have initial 5 tokens
	require.Equal(t, uint64(5), bobBalance, "Bob should have initial tokens")
	require.Equal(t, uint64(5), charlieBalance, "Charlie should have initial tokens")
	
	t.Log("  ✅ Token economy working correctly\n")
	
	// Summary
	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("               🎉 20-BLOCK TEST COMPLETE! 🎉")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("✅ 3 peers maintained consensus through 20 blocks\n")
	fmt.Printf("✅ All peers have %d-%d blocks (within 1 block)\n", minHeight, maxHeight)
	fmt.Printf("✅ All %d blocks in common prefix are IDENTICAL\n", commonLength)
	if tipsMatch {
		fmt.Printf("✅ All peers have the SAME blockchain tip\n")
	}
	fmt.Printf("✅ Alice earned %d tokens from mining\n", aliceBalance)
	fmt.Printf("✅ Bob and Charlie retained 5 initial tokens\n")
	fmt.Println()
	fmt.Println("This proves the system can handle sustained mining")
	fmt.Println("activity and block propagation across multiple peers!")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()
}

// Helper functions
func max3(a, b, c int) int {
	if a >= b && a >= c {
		return a
	}
	if b >= c {
		return b
	}
	return c
}

func min3(a, b, c int) int {
	if a <= b && a <= c {
		return a
	}
	if b <= c {
		return b
	}
	return c
}

