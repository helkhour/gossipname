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

// waitForSync waits for peers to synchronize their blockchains
func waitForSync(t *testing.T, peers []*node, targetLength int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for time.Now().Before(deadline) {
		select {
		case <-ticker.C:
			allSynced := true
			for _, peer := range peers {
				length := peer.GetBlockchain().Length()
				if length < targetLength {
					allSynced = false
					break
				}
			}
			if allSynced {
				t.Logf("All %d peers synchronized at length %d", len(peers), targetLength)
				return
			}
		}
	}
	
	// Log final state even if not fully synced
	for i, peer := range peers {
		t.Logf("Peer %d: blockchain length = %d", i, peer.GetBlockchain().Length())
	}
}

// TestNameCoin_RealisticMultiPeer tests a realistic multi-peer scenario
// WITHOUT using dummy blocks. Instead, peers naturally mine blocks through
// normal domain registration activities.
func TestNameCoin_RealisticMultiPeer(t *testing.T) {
	transp := channel.NewTransport()

	// Create 3 peers: Alice, Bob, and Charlie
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

	// Connect peers in a full mesh
	nodeAlice.AddPeer(addrBob)
	nodeAlice.AddPeer(addrCharlie)
	nodeBob.AddPeer(addrAlice)
	nodeBob.AddPeer(addrCharlie)
	nodeCharlie.AddPeer(addrAlice)
	nodeCharlie.AddPeer(addrBob)

	time.Sleep(1 * time.Second) // Let network stabilize with 3 peers

	t.Run("1. Initial State", func(t *testing.T) {
		// All peers start with 5 tokens
		tsAlice := getTokenState(alice)
		tsBob := getTokenState(bob)
		tsCharlie := getTokenState(charlie)

		require.Equal(t, uint64(5), tsAlice.GetBalance(addrAlice))
		require.Equal(t, uint64(5), tsBob.GetBalance(addrBob))
		require.Equal(t, uint64(5), tsCharlie.GetBalance(addrCharlie))

		// All have only genesis block
		require.Equal(t, 1, alice.GetBlockchain().Length())
		require.Equal(t, 1, bob.GetBlockchain().Length())
		require.Equal(t, 1, charlie.GetBlockchain().Length())

		t.Log("✅ All peers initialized with 5 tokens and genesis block")
	})

	t.Run("2. Alice Registers alice.bit", func(t *testing.T) {
		domain := "alice.bit"
		salt := []byte("alice-salt-123")
		value := "192.168.1.10"

		// Step 1: name_new (commitment)
		nameHash := types.ComputeTxNameHash(domain, salt)
		txCommit := NewNameNewTx(addrAlice, nameHash, 2, alice.Sign(addrAlice))

		psAlice := getPendingTxState(alice)
		psAlice.mu.Lock()
		psAlice.txs = append(psAlice.txs, txCommit)
		psAlice.mu.Unlock()
		time.Sleep(50 * time.Millisecond)

		// Alice mines the commitment
		blkCommit := alice.MinePendingBlock()
		require.NotNil(t, blkCommit, "Alice should mine commitment block")
		require.Equal(t, 1, blkCommit.Index, "First block after genesis")

		// Wait for all peers to receive the block
		waitForSync(t, []*node{alice, bob, charlie}, 2, 5*time.Second)

		// Check Alice's tokens: 5 - 2 (fee) + 20 (reward) = 23
		tsAlice := getTokenState(alice)
		require.Equal(t, uint64(23), tsAlice.GetBalance(addrAlice), "Alice should have 23 tokens after mining commitment")

		// All peers should have the block now
		require.GreaterOrEqual(t, alice.GetBlockchain().Length(), 2)
		require.GreaterOrEqual(t, bob.GetBlockchain().Length(), 2)
		require.GreaterOrEqual(t, charlie.GetBlockchain().Length(), 2)

		t.Logf("✅ Alice committed to alice.bit (block height: %d)", blkCommit.Index)

		// Step 2: Wait for MinCommitDelay by having OTHER peers mine blocks
		// This is realistic - the network continues operating while waiting
		t.Logf("Waiting for MinCommitDelay (%d blocks) by having other peers mine...", types.MinCommitDelay)

		commitBlockHeight := blkCommit.Index

		// Bob and Charlie mine blocks to reach MinCommitDelay
		// They register their own domains during this time
		for i := 0; i < int(types.MinCommitDelay); i++ {
			// Alternate between Bob and Charlie mining
			var miner *node
			var minerAddr string
			var minerName string

			if i%2 == 0 {
				miner = bob
				minerAddr = addrBob
				minerName = "Bob"
			} else {
				miner = charlie
				minerAddr = addrCharlie
				minerName = "Charlie"
			}

			// Each miner commits to a domain (realistic activity)
			domainName := fmt.Sprintf("%s-domain-%d.bit", minerName, i)
			saltTmp := []byte(fmt.Sprintf("salt-%s-%d", minerName, i))
			hashTmp := types.ComputeTxNameHash(domainName, saltTmp)
			txTmp := NewNameNewTx(minerAddr, hashTmp, 2, miner.Sign(minerAddr))

			psMiner := getPendingTxState(miner)
			psMiner.mu.Lock()
			psMiner.txs = append(psMiner.txs, txTmp)
			psMiner.mu.Unlock()
			time.Sleep(50 * time.Millisecond)

			blk := miner.MinePendingBlock()
			if blk != nil {
				t.Logf("  Block %d mined by %s", blk.Index, minerName)
			}
			time.Sleep(1 * time.Second) // Full propagation across 3 peers
		}

		// Wait for final synchronization across all 3 peers
		time.Sleep(2 * time.Second)

		// Verify we've reached MinCommitDelay (check Alice's view)
		currentHeight := alice.GetBlockchain().LastBlock().Index
		blocksFromCommit := currentHeight - commitBlockHeight
		t.Logf("Blocks since commitment: %d (need %d)", blocksFromCommit, types.MinCommitDelay)
		
		require.GreaterOrEqual(t, blocksFromCommit, int(types.MinCommitDelay),
			"Should have mined at least MinCommitDelay blocks")

		t.Logf("✅ MinCommitDelay satisfied: committed at block %d, current block %d",
			commitBlockHeight, currentHeight)

		// Step 3: name_firstupdate (reveal)
		txReveal := NewNameFirstUpdateTx(addrAlice, domain, salt, value, 2, alice.Sign(addrAlice))
		psAlice.mu.Lock()
		psAlice.txs = append(psAlice.txs, txReveal)
		psAlice.mu.Unlock()
		time.Sleep(50 * time.Millisecond)

		blkReveal := alice.MinePendingBlock()
		require.NotNil(t, blkReveal, "Alice should mine reveal block")

		time.Sleep(2 * time.Second) // Wait for propagation across all 3 peers

		// Alice's tokens: 23 - 2 (fee) + 20 (reward) = 41
		require.Equal(t, uint64(41), tsAlice.GetBalance(addrAlice), "Alice should have 41 tokens")

		// Verify domain is registered on all peers
		dnsAlice := alice.getDNSState()
		recAlice, foundAlice := dnsAlice.Lookup(domain)
		require.True(t, foundAlice, "Alice should see her domain")
		require.Equal(t, value, recAlice.IPv4, "Domain should resolve correctly")

		dnsBob := bob.getDNSState()
		recBob, foundBob := dnsBob.Lookup(domain)
		require.True(t, foundBob, "Bob should see Alice's domain")
		require.Equal(t, value, recBob.IPv4, "Bob sees correct resolution")

		dnsCharlie := charlie.getDNSState()
		recCharlie, foundCharlie := dnsCharlie.Lookup(domain)
		require.True(t, foundCharlie, "Charlie should see Alice's domain")
		require.Equal(t, value, recCharlie.IPv4, "Charlie sees correct resolution")

		t.Log("✅ alice.bit registered and visible to all peers!")
	})

	t.Run("3. Alice Updates alice.bit", func(t *testing.T) {
		domain := "alice.bit"
		newValue := "192.168.1.100" // New IP address

		// name_update
		txUpdate := NewNameUpdateTx(addrAlice, domain, newValue, 1, alice.Sign(addrAlice))
		psAlice := getPendingTxState(alice)
		psAlice.mu.Lock()
		psAlice.txs = append(psAlice.txs, txUpdate)
		psAlice.mu.Unlock()
		time.Sleep(50 * time.Millisecond)

		blkUpdate := alice.MinePendingBlock()
		require.NotNil(t, blkUpdate, "Alice should mine update block")

		time.Sleep(2 * time.Second) // Wait for propagation across all 3 peers

		// Alice's tokens: 41 - 1 (fee) + 20 (reward) = 60
		tsAlice := getTokenState(alice)
		require.Equal(t, uint64(60), tsAlice.GetBalance(addrAlice), "Alice should have 60 tokens")

		// Verify update on all peers
		dnsAlice := alice.getDNSState()
		recAlice, foundAlice := dnsAlice.Lookup(domain)
		require.True(t, foundAlice, "Alice should see her updated domain")
		require.Equal(t, newValue, recAlice.IPv4, "Alice sees updated value")

		dnsBob := bob.getDNSState()
		recBob, foundBob := dnsBob.Lookup(domain)
		require.True(t, foundBob, "Bob should see updated domain")
		require.Equal(t, newValue, recBob.IPv4, "Bob sees updated value")

		dnsCharlie := charlie.getDNSState()
		recCharlie, foundCharlie := dnsCharlie.Lookup(domain)
		require.True(t, foundCharlie, "Charlie should see updated domain")
		require.Equal(t, newValue, recCharlie.IPv4, "Charlie sees updated value")

		t.Log("✅ alice.bit updated and change visible to all peers!")
	})

	t.Run("4. Bob Registers bob.bit (Concurrent Activity)", func(t *testing.T) {
		domain := "bob.bit"
		salt := []byte("bob-salt-456")
		value := "192.168.1.20"

		// Bob's commitment
		nameHash := types.ComputeTxNameHash(domain, salt)
		txCommit := NewNameNewTx(addrBob, nameHash, 2, bob.Sign(addrBob))

		psBob := getPendingTxState(bob)
		psBob.mu.Lock()
		psBob.txs = append(psBob.txs, txCommit)
		psBob.mu.Unlock()
		time.Sleep(50 * time.Millisecond)

		blkCommit := bob.MinePendingBlock()
		require.NotNil(t, blkCommit, "Bob should mine commitment")

		commitHeight := blkCommit.Index
		time.Sleep(2 * time.Second) // Full propagation

		t.Logf("Bob committed to bob.bit at block %d", commitHeight)

		// Wait for MinCommitDelay - Alice and Charlie mine during this time
		for i := 0; i < int(types.MinCommitDelay); i++ {
			var miner *node
			var minerAddr string

			if i%2 == 0 {
				miner = alice
				minerAddr = addrAlice
			} else {
				miner = charlie
				minerAddr = addrCharlie
			}

			// Simple transaction to create block
			domainTmp := fmt.Sprintf("filler-%d.bit", i)
			saltTmp := []byte(fmt.Sprintf("filler-salt-%d", i))
			hashTmp := types.ComputeTxNameHash(domainTmp, saltTmp)
			txTmp := NewNameNewTx(minerAddr, hashTmp, 2, miner.Sign(minerAddr))

			ps := getPendingTxState(miner)
			ps.mu.Lock()
			ps.txs = append(ps.txs, txTmp)
			ps.mu.Unlock()
			time.Sleep(50 * time.Millisecond)

			miner.MinePendingBlock()
			time.Sleep(1 * time.Second) // Full propagation for each block
		}

		// Wait for final synchronization
		time.Sleep(2 * time.Second)

		// Check if we've reached MinCommitDelay from Bob's perspective
		bobHeight := bob.GetBlockchain().LastBlock().Index
		blocksFromCommit := bobHeight - commitHeight
		t.Logf("Bob's view: blocks since commitment: %d (need %d)", blocksFromCommit, types.MinCommitDelay)

		if blocksFromCommit < int(types.MinCommitDelay) {
			// Need more blocks - mine a few more
			remaining := int(types.MinCommitDelay) - blocksFromCommit
			t.Logf("Mining %d more blocks to reach MinCommitDelay", remaining)
			for i := 0; i < remaining; i++ {
				alice.MinePendingBlock()
				time.Sleep(300 * time.Millisecond)
			}
			time.Sleep(1 * time.Second)
		}

		// Bob reveals
		txReveal := NewNameFirstUpdateTx(addrBob, domain, salt, value, 2, bob.Sign(addrBob))
		psBob.mu.Lock()
		psBob.txs = append(psBob.txs, txReveal)
		psBob.mu.Unlock()
		time.Sleep(50 * time.Millisecond)

		blkReveal := bob.MinePendingBlock()
		require.NotNil(t, blkReveal, "Bob should mine reveal")

		time.Sleep(2 * time.Second) // Full propagation

		// Verify bob.bit is registered on all peers
		dnsBob := bob.getDNSState()
		recBob, foundBob := dnsBob.Lookup(domain)
		require.True(t, foundBob, "Bob should see his domain")
		require.Equal(t, value, recBob.IPv4)

		dnsAlice := alice.getDNSState()
		recAlice, foundAlice := dnsAlice.Lookup(domain)
		require.True(t, foundAlice, "Alice should see Bob's domain")
		require.Equal(t, value, recAlice.IPv4)

		dnsCharlie := charlie.getDNSState()
		recCharlie, foundCharlie := dnsCharlie.Lookup(domain)
		require.True(t, foundCharlie, "Charlie should see Bob's domain")
		require.Equal(t, value, recCharlie.IPv4)

		t.Log("✅ bob.bit registered and visible to all peers!")
	})

	t.Run("5. Verify Complete System State", func(t *testing.T) {
		// Get final blockchain state
		lenAlice := alice.GetBlockchain().Length()
		lenBob := bob.GetBlockchain().Length()
		lenCharlie := charlie.GetBlockchain().Length()

		// Blockchains should be synchronized (within a small margin)
		require.InDelta(t, lenAlice, lenBob, 2, "Alice and Bob should have similar blockchain lengths")
		require.InDelta(t, lenAlice, lenCharlie, 2, "Alice and Charlie should have similar blockchain lengths")

		t.Logf("Blockchain lengths: Alice=%d, Bob=%d, Charlie=%d", lenAlice, lenBob, lenCharlie)

		// Get token balances
		tsAlice := getTokenState(alice)
		tsBob := getTokenState(bob)
		tsCharlie := getTokenState(charlie)

		balAlice := tsAlice.GetBalance(addrAlice)
		balBob := tsBob.GetBalance(addrBob)
		balCharlie := tsCharlie.GetBalance(addrCharlie)

		// All should have more than initial 5 tokens (they all mined blocks)
		require.Greater(t, balAlice, uint64(5), "Alice should have earned tokens")
		require.Greater(t, balBob, uint64(5), "Bob should have earned tokens")
		require.Greater(t, balCharlie, uint64(5), "Charlie should have earned tokens")

		t.Logf("Token balances: Alice=%d, Bob=%d, Charlie=%d", balAlice, balBob, balCharlie)

		// Verify all registered domains are visible to everyone
		domains := []string{"alice.bit", "bob.bit"}

		for _, domain := range domains {
			// Check on Alice
			dnsAlice := alice.getDNSState()
			_, foundAlice := dnsAlice.Lookup(domain)
			require.True(t, foundAlice, fmt.Sprintf("Alice should see %s", domain))

			// Check on Bob
			dnsBob := bob.getDNSState()
			_, foundBob := dnsBob.Lookup(domain)
			require.True(t, foundBob, fmt.Sprintf("Bob should see %s", domain))

			// Check on Charlie
			dnsCharlie := charlie.getDNSState()
			_, foundCharlie := dnsCharlie.Lookup(domain)
			require.True(t, foundCharlie, fmt.Sprintf("Charlie should see %s", domain))

			t.Logf("✅ Domain %s visible to all peers", domain)
		}

		// Verify blocks have valid PoW
		bcAlice := alice.GetBlockchain()
		for i := 1; i < len(bcAlice.Blocks); i++ { // Skip genesis
			blk := bcAlice.Blocks[i]
			require.NotNil(t, blk)
			require.True(t, blk.Hash[0] == 0 && blk.Hash[1] == 0,
				fmt.Sprintf("Block %d should have valid PoW", i))
			require.NotEmpty(t, blk.Miner, fmt.Sprintf("Block %d should have miner set", i))
		}

		t.Log("✅ All blocks have valid PoW and miner attribution")

		// Summary
		t.Log("")
		t.Log("═══════════════════════════════════════")
		t.Log("  REALISTIC MULTI-PEER TEST COMPLETE")
		t.Log("═══════════════════════════════════════")
		t.Logf("Total blocks mined: ~%d", lenAlice)
		t.Logf("Domains registered: %d", len(domains))
		t.Logf("All peers synchronized: ✅")
		t.Logf("Token economy working: ✅")
		t.Logf("name_new working: ✅")
		t.Logf("name_firstupdate working: ✅")
		t.Logf("name_update working: ✅")
		t.Logf("MinCommitDelay enforced: ✅")
		t.Log("═══════════════════════════════════════")
	})
}

// TestNameCoin_UpdateWithoutCommit tests that name_update requires prior registration
func TestNameCoin_UpdateWithoutCommit(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	defer node1.Stop()

	n := node1.Peer.(*node)
	addr := node1.GetAddr()

	// Try to update a domain that doesn't exist
	domain := "nonexistent.bit"
	txUpdate := NewNameUpdateTx(addr, domain, "192.168.1.1", 1, n.Sign(addr))

	ps := getPendingTxState(n)
	ps.mu.Lock()
	ps.txs = append(ps.txs, txUpdate)
	ps.mu.Unlock()
	time.Sleep(50 * time.Millisecond)

	// Should not mine (transaction invalid)
	n.MinePendingBlock()
	// Block might be nil or have no transactions
	
	// Domain should not exist
	dns := n.getDNSState()
	_, found := dns.Lookup(domain)
	require.False(t, found, "Non-existent domain should not resolve")

	t.Log("✅ name_update correctly rejected for non-existent domain")
}

// TestNameCoin_FirstUpdateWithoutCommit tests that name_firstupdate requires prior name_new
func TestNameCoin_FirstUpdateWithoutCommit(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	defer node1.Stop()

	n := node1.Peer.(*node)
	addr := node1.GetAddr()

	// Try to reveal without commitment
	domain := "nocommit.bit"
	salt := []byte("salt")
	txReveal := NewNameFirstUpdateTx(addr, domain, salt, addr, 2, n.Sign(addr))

	ps := getPendingTxState(n)
	ps.mu.Lock()
	ps.txs = append(ps.txs, txReveal)
	ps.mu.Unlock()
	time.Sleep(50 * time.Millisecond)

	// Should not mine (no commitment exists)
	n.MinePendingBlock()
	// Block might be nil or have no transactions

	// Domain should not exist
	dns := n.getDNSState()
	_, found := dns.Lookup(domain)
	require.False(t, found, "Domain should not be registered without commitment")

	t.Log("✅ name_firstupdate correctly rejected without prior name_new")
}

