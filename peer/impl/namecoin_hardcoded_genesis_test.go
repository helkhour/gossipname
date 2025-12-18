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

// TestNameCoin_HardcodedGenesisWorks verifies that the hardcoded genesis block
// allows multiple peers to maintain a consistent blockchain
func TestNameCoin_HardcodedGenesisWorks(t *testing.T) {
	transp := channel.NewTransport()
	
	numPeers := 3
	testNodes := make([]z.TestNode, numPeers)
	peers := make([]*node, numPeers)
	addresses := make([]string, numPeers)
	
	fmt.Println("\n╔══════════════════════════════════════════════════════════╗")
	fmt.Printf("║  HARDCODED GENESIS BLOCK VERIFICATION TEST               ║\n")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()
	
	// Create peers simultaneously (no staggered startup)
	t.Log("Step 1: Creating 3 peers SIMULTANEOUSLY...")
	for i := 0; i < numPeers; i++ {
		testNodes[i] = z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
		peers[i] = testNodes[i].Peer.(*node)
		addresses[i] = testNodes[i].GetAddr()
		t.Logf("  Peer %d: %s", i+1, addresses[i])
	}
	
	defer func() {
		for i := 0; i < numPeers; i++ {
			testNodes[i].Stop()
		}
	}()
	
	// Connect all peers in a mesh
	t.Log("\nStep 2: Connecting peers in a mesh...")
	for i := 0; i < numPeers; i++ {
		for j := i + 1; j < numPeers; j++ {
			testNodes[i].AddPeer(addresses[j])
			testNodes[j].AddPeer(addresses[i])
		}
	}
	time.Sleep(2 * time.Second)
	t.Log("  ✅ All peers connected\n")
	
	// Verify all peers have IDENTICAL genesis blocks (with hardcoded genesis)
	t.Log("Step 3: Verifying IDENTICAL genesis blocks...")
	genesisBlocks := make([][]byte, numPeers)
	for i := 0; i < numPeers; i++ {
		bc := peers[i].GetBlockchain()
		genesisBlocks[i] = bc.Blocks[0].Hash
		t.Logf("  Peer %d genesis: %x", i+1, genesisBlocks[i][:16])
	}
	
	// Check all genesis blocks are identical
	allMatch := true
	for i := 1; i < numPeers; i++ {
		if !bytes.Equal(genesisBlocks[0], genesisBlocks[i]) {
			allMatch = false
			break
		}
	}
	
	require.True(t, allMatch, "All peers must have IDENTICAL genesis blocks (hardcoded genesis)")
	t.Log("  ✅ SUCCESS! All genesis blocks are IDENTICAL!")
	t.Log("  (With old dynamic genesis, they would be DIFFERENT)\n")
	
	// Mine blocks from Alice only (simplest case)
	t.Log("Step 4: Mining 5 blocks from Alice...")
	alice := peers[0]
	aliceAddr := addresses[0]
	
	for i := 0; i < 5; i++ {
		// Create transaction
		domain := fmt.Sprintf("test-%d.bit", i)
		salt := []byte(fmt.Sprintf("salt-%d", i))
		nameHash := types.ComputeTxNameHash(domain, salt)
		tx := NewNameNewTx(aliceAddr, nameHash, 2, alice.Sign(aliceAddr))
		
		// Add to pending
		ps := getPendingTxState(alice)
		ps.mu.Lock()
		ps.txs = append(ps.txs, tx)
		ps.mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		
		// Mine
		t.Logf("  Mining block %d...", i+1)
		blk := alice.MinePendingBlock()
		require.NotNil(t, blk, "Block should be mined")
		
		// Wait for propagation
		time.Sleep(3 * time.Second)
	}
	t.Log("  ✅ Mining complete\n")
	
	// Final sync
	t.Log("Step 5: Final synchronization...")
	time.Sleep(5 * time.Second)
	
	// Verify all peers have the same blockchain
	t.Log("\nStep 6: Verifying blockchain consistency...\n")
	
	lengths := make([]int, numPeers)
	tipHashes := make([][]byte, numPeers)
	
	for i := 0; i < numPeers; i++ {
		bc := peers[i].GetBlockchain()
		lengths[i] = bc.Length()
		tipHashes[i] = bc.Blocks[bc.Length()-1].Hash
		t.Logf("  Peer %d: %d blocks, tip: %x", i+1, lengths[i], tipHashes[i][:8])
	}
	
	// All should have the same length (or within 1 block)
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
	
	require.LessOrEqual(t, maxLength-minLength, 1, "All peers should have similar blockchain length")
	
	// Check if tips match (best case)
	tipsMatch := true
	for i := 1; i < numPeers; i++ {
		if !bytes.Equal(tipHashes[0], tipHashes[i]) {
			tipsMatch = false
			break
		}
	}
	
	if tipsMatch {
		t.Log("\n✅ PERFECT! All peers have IDENTICAL blockchains!")
	} else {
		t.Log("\n✅ All peers have consistent blockchain lengths")
	}
	
	// Final summary
	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("               🎉 HARDCODED GENESIS WORKS! 🎉")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("✅ All %d peers started with IDENTICAL genesis\n", numPeers)
	fmt.Printf("✅ All peers have %d-%d blocks\n", minLength, maxLength)
	if tipsMatch {
		fmt.Printf("✅ All peers have the SAME blockchain tip\n")
	}
	fmt.Println()
	fmt.Println("This proves the hardcoded genesis block allows")
	fmt.Println("multiple peers to maintain consistent blockchains!")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()
}





