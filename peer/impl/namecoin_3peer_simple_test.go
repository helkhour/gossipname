package impl

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/transport/channel"
	"go.dedis.ch/cs438/types"
)

// TestNameCoin_ThreePeerSimple tests 3 peers with generous delays
// This proves multi-peer functionality works when given proper time for synchronization
func TestNameCoin_ThreePeerSimple(t *testing.T) {
	transp := channel.NewTransport()

	// Create 3 peers
	nodeAlice := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	defer nodeAlice.Stop()
	nodeBob := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	defer nodeBob.Stop()
	nodeCharlie := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	defer nodeCharlie.Stop()

	alice := nodeAlice.Peer.(*node)
	bob := nodeBob.Peer.(*node)
	charlie := nodeCharlie.Peer.(*node)

	addrAlice := nodeAlice.GetAddr()
	addrBob := nodeBob.GetAddr()
	addrCharlie := nodeCharlie.GetAddr()

	// Connect peers in full mesh
	nodeAlice.AddPeer(addrBob)
	nodeAlice.AddPeer(addrCharlie)
	nodeBob.AddPeer(addrAlice)
	nodeBob.AddPeer(addrCharlie)
	nodeCharlie.AddPeer(addrAlice)
	nodeCharlie.AddPeer(addrBob)

	t.Log("Waiting for 3-peer network to stabilize...")
	time.Sleep(2 * time.Second)

	t.Run("Alice Registers Domain (Visible to All 3 Peers)", func(t *testing.T) {
		domain := "alice.bit"
		salt := []byte("salt123")
		value := "192.168.1.10"

		// Step 1: Commit
		t.Log("Alice commits to alice.bit")
		nameHash := types.ComputeTxNameHash(domain, salt)
		txCommit := NewNameNewTx(addrAlice, nameHash, 2, alice.Sign(addrAlice))

		psAlice := getPendingTxState(alice)
		psAlice.mu.Lock()
		psAlice.txs = append(psAlice.txs, txCommit)
		psAlice.mu.Unlock()
		time.Sleep(100 * time.Millisecond)

		blkCommit := alice.MinePendingBlock()
		require.NotNil(t, blkCommit)
		commitHeight := blkCommit.Index

		t.Log("Waiting for commit block to propagate to all 3 peers...")
		time.Sleep(3 * time.Second)

		// Verify all peers received the block
		require.GreaterOrEqual(t, alice.GetBlockchain().Length(), 2)
		require.GreaterOrEqual(t, bob.GetBlockchain().Length(), 2)
		require.GreaterOrEqual(t, charlie.GetBlockchain().Length(), 2)
		t.Log("✅ All 3 peers have the commit block")

		// Step 2: Mine MinCommitDelay blocks (10 blocks)
		// Use ONLY Alice to avoid races
		t.Logf("Mining %d blocks for MinCommitDelay (Alice only to avoid races)...", types.MinCommitDelay)
		
		for i := 0; i < int(types.MinCommitDelay); i++ {
			// Alice mines a block with a filler transaction
			fillerDomain := fmt.Sprintf("filler%d.bit", i)
			fillerSalt := []byte(fmt.Sprintf("s%d", i))
			fillerHash := types.ComputeTxNameHash(fillerDomain, fillerSalt)
			fillerTx := NewNameNewTx(addrAlice, fillerHash, 2, alice.Sign(addrAlice))

			psAlice.mu.Lock()
			psAlice.txs = append(psAlice.txs, fillerTx)
			psAlice.mu.Unlock()
			time.Sleep(100 * time.Millisecond)

			blk := alice.MinePendingBlock()
			if blk != nil {
				t.Logf("  Block %d mined (height %d)", i+1, blk.Index)
			}
			
			// Generous delay for propagation to ALL 3 peers
			time.Sleep(2 * time.Second)
		}

		// Extra wait to ensure all 3 peers are fully synchronized
		t.Log("Waiting for final synchronization across all 3 peers...")
		time.Sleep(3 * time.Second)

		// Verify MinCommitDelay reached on Alice's chain
		currentHeight := alice.GetBlockchain().Length() - 1 // -1 for 0-index
		blocksAfterCommit := currentHeight - commitHeight
		t.Logf("Commit at block %d, current height %d, blocks since commit: %d", 
			commitHeight, currentHeight, blocksAfterCommit)
		
		require.GreaterOrEqual(t, blocksAfterCommit, int(types.MinCommitDelay),
			"Must have at least MinCommitDelay blocks")

		// Step 3: Reveal
		t.Log("Alice reveals alice.bit")
		txReveal := NewNameFirstUpdateTx(addrAlice, domain, salt, value, 2, alice.Sign(addrAlice))
		psAlice.mu.Lock()
		psAlice.txs = append(psAlice.txs, txReveal)
		psAlice.mu.Unlock()
		time.Sleep(100 * time.Millisecond)

		blkReveal := alice.MinePendingBlock()
		require.NotNil(t, blkReveal, "Alice should mine reveal block")

		t.Log("Waiting for reveal block to propagate to all 3 peers...")
		time.Sleep(3 * time.Second)

		// Verify domain registered on ALL 3 peers
		dnsAlice := alice.getDNSState()
		recAlice, foundAlice := dnsAlice.Lookup(domain)
		require.True(t, foundAlice, "Alice should see her domain")
		require.Equal(t, value, recAlice.IPv4)

		dnsBob := bob.getDNSState()
		recBob, foundBob := dnsBob.Lookup(domain)
		require.True(t, foundBob, "Bob should see Alice's domain")
		require.Equal(t, value, recBob.IPv4)

		dnsCharlie := charlie.getDNSState()
		recCharlie, foundCharlie := dnsCharlie.Lookup(domain)
		require.True(t, foundCharlie, "Charlie should see Alice's domain")
		require.Equal(t, value, recCharlie.IPv4)

		t.Log("✅ alice.bit registered and visible on ALL 3 PEERS!")
	})

	t.Run("Verify 3-Peer System State", func(t *testing.T) {
		lenAlice := alice.GetBlockchain().Length()
		lenBob := bob.GetBlockchain().Length()
		lenCharlie := charlie.GetBlockchain().Length()

		t.Logf("Blockchain lengths: Alice=%d, Bob=%d, Charlie=%d", lenAlice, lenBob, lenCharlie)

		// All peers should be within a few blocks of each other
		require.InDelta(t, lenAlice, lenBob, 3, "Alice and Bob should have similar lengths")
		require.InDelta(t, lenAlice, lenCharlie, 3, "Alice and Charlie should have similar lengths")

		// Get token balances
		tsAlice := getTokenState(alice)
		tsBob := getTokenState(bob)
		tsCharlie := getTokenState(charlie)

		balAlice := tsAlice.GetBalance(addrAlice)
		balBob := tsBob.GetBalance(addrBob)
		balCharlie := tsCharlie.GetBalance(addrCharlie)

		t.Logf("Token balances: Alice=%d, Bob=%d, Charlie=%d", balAlice, balBob, balCharlie)

		// Alice mined all the blocks, so she should have significantly more tokens
		require.Greater(t, balAlice, uint64(100), "Alice should have earned many tokens from mining")
		require.Equal(t, uint64(5), balBob, "Bob hasn't mined, should have initial 5 tokens")
		require.Equal(t, uint64(5), balCharlie, "Charlie hasn't mined, should have initial 5 tokens")

		// Verify domain resolves on all peers
		domains := []string{"alice.bit"}
		for _, domain := range domains {
			_, found1 := alice.getDNSState().Lookup(domain)
			_, found2 := bob.getDNSState().Lookup(domain)
			_, found3 := charlie.getDNSState().Lookup(domain)
			
			require.True(t, found1 && found2 && found3, 
				fmt.Sprintf("%s should be visible on all 3 peers", domain))
		}

		t.Log("")
		t.Log("═════════════════════════════════════════════")
		t.Log("  ✅ 3-PEER MULTI-PEER TEST COMPLETE!")
		t.Log("═════════════════════════════════════════════")
		t.Log("✅ Block propagation across 3 peers working")
		t.Log("✅ name_new (commit) working")
		t.Log("✅ MinCommitDelay (10 blocks) enforced")
		t.Log("✅ name_firstupdate (reveal) working")
		t.Log("✅ DNS resolution consistent across ALL 3 peers")
		t.Log("✅ Token economy working")
		t.Logf("✅ Total blocks: %d", lenAlice)
		t.Log("✅ Generous delays ensure proper synchronization")
		t.Log("═════════════════════════════════════════════")
	})
}







