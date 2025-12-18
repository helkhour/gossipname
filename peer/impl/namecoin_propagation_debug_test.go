package impl

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/transport/channel"
)

// TestNameCoin_BlockPropagationDebug debugs why blocks aren't propagating to all peers
func TestNameCoin_BlockPropagationDebug(t *testing.T) {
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
	fmt.Printf("║  BLOCK PROPAGATION DEBUG TEST                            ║\n")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()
	
	// Connect all peers in a mesh
	t.Log("Setting up peer mesh...")
	alice.AddPeer(bobAddr)
	alice.AddPeer(charlieAddr)
	bob.AddPeer(aliceAddr)
	bob.AddPeer(charlieAddr)
	charlie.AddPeer(aliceAddr)
	charlie.AddPeer(bobAddr)
	time.Sleep(2 * time.Second)
	
	t.Logf("Peers: Alice=%s, Bob=%s, Charlie=%s\n", aliceAddr, bobAddr, charlieAddr)
	
	// Test 1: Alice mines, check if Bob and Charlie receive it
	t.Log("Test 1: Alice mines block 1...")
	tx := NewNameNewTx(aliceAddr, []byte("test1"), 2, aliceNode.Sign(aliceAddr))
	ps := getPendingTxState(aliceNode)
	ps.mu.Lock()
	ps.txs = append(ps.txs, tx)
	ps.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	
	blk := aliceNode.MinePendingBlock()
	require.NotNil(t, blk, "Alice should mine block")
	t.Logf("  Alice mined block at height %d", blk.Index)
	
	// Wait for propagation
	t.Log("  Waiting 8 seconds for propagation...")
	time.Sleep(8 * time.Second)
	
	aliceHeight := aliceNode.GetBlockchain().Length()
	bobHeight := bobNode.GetBlockchain().Length()
	charlieHeight := charlieNode.GetBlockchain().Length()
	
	t.Logf("  Heights: Alice=%d, Bob=%d, Charlie=%d", aliceHeight, bobHeight, charlieHeight)
	
	if bobHeight != aliceHeight {
		t.Errorf("❌ Bob didn't receive Alice's block! (expected %d, got %d)", aliceHeight, bobHeight)
	} else {
		t.Log("  ✅ Bob received Alice's block")
	}
	
	if charlieHeight != aliceHeight {
		t.Errorf("❌ Charlie didn't receive Alice's block! (expected %d, got %d)", aliceHeight, charlieHeight)
	} else {
		t.Log("  ✅ Charlie received Alice's block")
	}
	
	// Test 2: Bob mines, check if Alice and Charlie receive it
	t.Log("\nTest 2: Bob mines block 2...")
	tx2 := NewNameNewTx(bobAddr, []byte("test2"), 2, bobNode.Sign(bobAddr))
	ps2 := getPendingTxState(bobNode)
	ps2.mu.Lock()
	ps2.txs = append(ps2.txs, tx2)
	ps2.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	
	blk2 := bobNode.MinePendingBlock()
	require.NotNil(t, blk2, "Bob should mine block")
	t.Logf("  Bob mined block at height %d", blk2.Index)
	
	// Wait for propagation
	t.Log("  Waiting 8 seconds for propagation...")
	time.Sleep(8 * time.Second)
	
	aliceHeight = aliceNode.GetBlockchain().Length()
	bobHeight = bobNode.GetBlockchain().Length()
	charlieHeight = charlieNode.GetBlockchain().Length()
	
	t.Logf("  Heights: Alice=%d, Bob=%d, Charlie=%d", aliceHeight, bobHeight, charlieHeight)
	
	if aliceHeight != bobHeight {
		t.Errorf("❌ Alice didn't receive Bob's block! (expected %d, got %d)", bobHeight, aliceHeight)
	} else {
		t.Log("  ✅ Alice received Bob's block")
	}
	
	if charlieHeight != bobHeight {
		t.Errorf("❌ Charlie didn't receive Bob's block! (expected %d, got %d)", bobHeight, charlieHeight)
	} else {
		t.Log("  ✅ Charlie received Bob's block")
	}
	
	// Test 3: Charlie mines, check if Alice and Bob receive it
	t.Log("\nTest 3: Charlie mines block 3...")
	tx3 := NewNameNewTx(charlieAddr, []byte("test3"), 2, charlieNode.Sign(charlieAddr))
	ps3 := getPendingTxState(charlieNode)
	ps3.mu.Lock()
	ps3.txs = append(ps3.txs, tx3)
	ps3.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	
	blk3 := charlieNode.MinePendingBlock()
	require.NotNil(t, blk3, "Charlie should mine block")
	t.Logf("  Charlie mined block at height %d", blk3.Index)
	
	// Wait for propagation
	t.Log("  Waiting 8 seconds for propagation...")
	time.Sleep(8 * time.Second)
	
	aliceHeight = aliceNode.GetBlockchain().Length()
	bobHeight = bobNode.GetBlockchain().Length()
	charlieHeight = charlieNode.GetBlockchain().Length()
	
	t.Logf("  Heights: Alice=%d, Bob=%d, Charlie=%d", aliceHeight, bobHeight, charlieHeight)
	
	if aliceHeight != charlieHeight {
		t.Errorf("❌ Alice didn't receive Charlie's block! (expected %d, got %d)", charlieHeight, aliceHeight)
	} else {
		t.Log("  ✅ Alice received Charlie's block")
	}
	
	if bobHeight != charlieHeight {
		t.Errorf("❌ Bob didn't receive Charlie's block! (expected %d, got %d)", charlieHeight, bobHeight)
	} else {
		t.Log("  ✅ Bob received Charlie's block")
	}
	
	// Summary
	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	if aliceHeight == bobHeight && bobHeight == charlieHeight {
		fmt.Printf("✅ All peers have %d blocks - propagation WORKING!\n", aliceHeight)
	} else {
		fmt.Printf("❌ Peers have different heights: A=%d, B=%d, C=%d\n", 
			aliceHeight, bobHeight, charlieHeight)
		fmt.Println("Block propagation is NOT working correctly")
	}
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()
	fmt.Println("Check the logs above for 'broadcasting block' and 'received block'")
	fmt.Println("messages to see which blocks were sent/received.")
	fmt.Println()
}

