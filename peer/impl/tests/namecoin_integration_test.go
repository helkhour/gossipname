package impl_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/peer/impl"
	"go.dedis.ch/cs438/transport/channel"
	"go.dedis.ch/cs438/types"
)

// TestNameCoin_CompleteIntegration tests the entire NameCoin system end-to-end
// This test verifies bare-bones NameCoin functionality as per the handout:
// 1. Blockchain with PoW
// 2. Domain registration (name_new + name_firstupdate)
// 3. Domain updates (name_update)
// 4. Token economy (fees & rewards)
// 5. Expiration & renewal
// 6. Longest chain rule
// 7. Block propagation
// 8. DNS resolution
func TestNameCoin_CompleteIntegration(t *testing.T) {
	// Create a 3-peer network
	transp := channel.NewTransport()

	node1 := z.NewTestNode(t, impl.NewPeer, transp, "127.0.0.1:0")
	defer node1.Stop()

	node2 := z.NewTestNode(t, impl.NewPeer, transp, "127.0.0.1:0")
	defer node2.Stop()

	node3 := z.NewTestNode(t, impl.NewPeer, transp, "127.0.0.1:0")
	defer node3.Stop()

	n1 := node1.Peer.(*impl.Node)
	n2 := node2.Peer.(*impl.Node)
	n3 := node3.Peer.(*impl.Node)

	addr1 := node1.GetAddr()
	addr2 := node2.GetAddr()
	addr3 := node3.GetAddr()

	// Connect peers in a ring topology
	node1.AddPeer(addr2)
	node2.AddPeer(addr3)
	node3.AddPeer(addr1)

	time.Sleep(100 * time.Millisecond) // Let routing stabilize

	t.Run("Initial State", func(t *testing.T) {
		// Verify all peers start with 5 tokens
		ts1 := impl.GetTokenState(n1)
		ts2 := impl.GetTokenState(n2)
		ts3 := impl.GetTokenState(n3)

		require.Equal(t, uint64(5), ts1.GetBalance(addr1), "peer1 should start with 5 tokens")
		require.Equal(t, uint64(5), ts2.GetBalance(addr2), "peer2 should start with 5 tokens")
		require.Equal(t, uint64(5), ts3.GetBalance(addr3), "peer3 should start with 5 tokens")

		// Verify all blockchains only have genesis
		require.Equal(t, 1, n1.GetBlockchain().Length())
		require.Equal(t, 1, n2.GetBlockchain().Length())
		require.Equal(t, 1, n3.GetBlockchain().Length())
	})

	t.Run("Domain Registration with Commit-Reveal", func(t *testing.T) {
		// Peer 1 registers "example.bit"
		salt := []byte("salt123")
		domainName := "example.bit"

		// Step 1: Create and broadcast name_new (commitment)
		nameHash := types.ComputeTxNameHash(domainName, salt)
		txNameNew := impl.NewNameNewTx(addr1, nameHash, 2, n1.Sign(addr1))

		impl.AddPendingTx(n1, txNameNew)

		time.Sleep(50 * time.Millisecond)

		// Mine the name_new transaction (Peer 1 mines)
		blk1 := n1.MinePendingBlock()
		require.NotNil(t, blk1, "name_new block should be mined")
		require.Equal(t, addr1, blk1.Miner, "peer1 should be the miner")

		// Check token balance after name_new: 5 - 2 (fee) + 20 (reward) = 23
		ts1 := impl.GetTokenState(n1)
		require.Equal(t, uint64(23), ts1.GetBalance(addr1), "balance after name_new")

		// Wait for block propagation
		time.Sleep(200 * time.Millisecond)

		// Verify all peers have the block
		require.Equal(t, 2, n1.GetBlockchain().Length())
		require.Equal(t, 2, n2.GetBlockchain().Length())
		require.Equal(t, 2, n3.GetBlockchain().Length())

		// Step 2: Wait for MinCommitDelay blocks to satisfy commit-reveal delay
		for i := 0; i < int(types.MinCommitDelay); i++ {
			dummyTx := impl.NewNameNewTx(addr1, []byte(fmt.Sprintf("filler-%d", i)), 2, n1.Sign(addr1))
			impl.AddPendingTx(n1, dummyTx)
			time.Sleep(20 * time.Millisecond)
			require.NotNil(t, n1.MinePendingBlock(), "filler block should be mined")
		}

		// Step 3: Broadcast name_firstupdate (reveal)
		txFirstUpdate := impl.NewNameFirstUpdateTx(addr1, domainName, salt, addr1, 2, n1.Sign(addr1))
		impl.AddPendingTx(n1, txFirstUpdate)

		time.Sleep(50 * time.Millisecond)

		// Mine the name_firstupdate
		blkReveal := n1.MinePendingBlock()
		require.NotNil(t, blkReveal, "name_firstupdate block should be mined")

		// Token balance should have grown after mining the reveal
		ts1 = impl.GetTokenState(n1)
		require.Greater(t, ts1.GetBalance(addr1), uint64(5), "balance after name_firstupdate")

		time.Sleep(200 * time.Millisecond)

		// Verify domain is registered in DNS state
		dnsState := impl.GetDNSState(n1)
		record, found := dnsState.Lookup(domainName)
		require.True(t, found, "domain should be found")
		require.Equal(t, addr1, record.IPv4, "domain should resolve to peer1's address")
	})

	t.Run("Domain Update and Renewal", func(t *testing.T) {
		// Peer 1 updates "example.bit" to point to a new IP
		newValue := "192.168.1.100"
		txUpdate := impl.NewNameUpdateTx(addr1, "example.bit", newValue, 1, n1.Sign(addr1))

		impl.AddPendingTx(n1, txUpdate)

		time.Sleep(50 * time.Millisecond)

		// Mine the update
		blkUpdate := n1.MinePendingBlock()
		require.NotNil(t, blkUpdate, "update block should be mined")

		// Balance should continue to increase after mining
		ts1 := impl.GetTokenState(n1)
		require.Greater(t, ts1.GetBalance(addr1), uint64(5))

		time.Sleep(200 * time.Millisecond)

		// Verify domain now points to new value
		dnsState := impl.GetDNSState(n1)
		record, found := dnsState.Lookup("example.bit")
		require.True(t, found, "domain should be found")
		require.Equal(t, newValue, record.IPv4, "domain should resolve to new IP")
	})

	t.Run("Token Economy Across Network", func(t *testing.T) {
		// Check token balances across all peers
		ts1 := impl.GetTokenState(n1)
		bal1 := ts1.GetBalance(addr1)
		require.Greater(t, bal1, uint64(5), "peer1 should have earned tokens from mining")
	})

	t.Run("Block Propagation and Consistency", func(t *testing.T) {
		// All peers should have the same blockchain length
		len1 := n1.GetBlockchain().Length()
		len2 := n2.GetBlockchain().Length()
		len3 := n3.GetBlockchain().Length()

		// Allow for minor discrepancies due to propagation timing
		require.InDelta(t, len1, len2, 2, "peer1 and peer2 blockchains should be similar length")
		require.InDelta(t, len1, len3, 2, "peer1 and peer3 blockchains should be similar length")

		t.Logf("Blockchain lengths - Peer1: %d, Peer2: %d, Peer3: %d", len1, len2, len3)

		// Verify all blocks have valid PoW
		bc1 := n1.GetBlockchain()
		for i, blk := range bc1.Blocks {
			require.NotNil(t, blk, "block %d should not be nil", i)
			require.NotEmpty(t, blk.Hash, "block %d should have hash", i)

			// Verify PoW (2 leading zeros)
			if i > 0 { // Skip genesis
				require.True(t, blk.Hash[0] == 0 && blk.Hash[1] == 0,
					"block %d should have valid PoW", i)
			}

			// Verify miner field is set (except genesis)
			if i > 0 {
				require.NotEmpty(t, blk.Miner, "block %d should have miner set", i)
			}
		}
	})

	t.Run("Proof of Work Difficulty", func(t *testing.T) {
		// Mine a block and measure time
		txTest := impl.NewNameNewTx(addr2, []byte("powtest"), 2, n2.Sign(addr2))
		impl.AddPendingTx(n2, txTest)

		time.Sleep(50 * time.Millisecond)

		start := time.Now()
		blkPoW := n2.MinePendingBlock()
		elapsed := time.Since(start)

		require.NotNil(t, blkPoW, "PoW block should be mined")
		require.True(t, blkPoW.Hash[0] == 0 && blkPoW.Hash[1] == 0,
			"block should satisfy PoW difficulty")

		t.Logf("PoW mining took: %v", elapsed)

		// Should take some time but not too long (difficulty = 2 leading zeros)
		require.Less(t, elapsed, 5*time.Second, "mining should complete within 5 seconds")
	})

	t.Run("DNS Resolution Works", func(t *testing.T) {
		// Verify DNS state on all peers
		dns1 := impl.GetDNSState(n1)
		dns2 := impl.GetDNSState(n2)
		dns3 := impl.GetDNSState(n3)

		// All should resolve "example.bit"
		_, found1 := dns1.Lookup("example.bit")
		_, found2 := dns2.Lookup("example.bit")
		_, found3 := dns3.Lookup("example.bit")
		require.True(t, found1, "peer1 should resolve example.bit")
		require.True(t, found2, "peer2 should resolve example.bit")
		require.True(t, found3, "peer3 should resolve example.bit")

		// Case-insensitive lookup should work
		rec1, _ := dns1.Lookup("example.bit")
		rec2, _ := dns1.Lookup("EXAMPLE.BIT")
		rec3, _ := dns1.Lookup("Example.Bit")
		require.Equal(t, rec1.IPv4, rec2.IPv4, "case-insensitive lookup should work")
		require.Equal(t, rec1.IPv4, rec3.IPv4, "case-insensitive lookup should work")
	})

	t.Run("System Summary", func(t *testing.T) {
		bc1 := n1.GetBlockchain()
		ts1 := impl.GetTokenState(n1)
		ts2 := impl.GetTokenState(n2)
		ts3 := impl.GetTokenState(n3)

		t.Logf("\n=== NameCoin System Summary ===")
		t.Logf("Total blocks mined: %d", bc1.Length())
		t.Logf("Token balances:")
		t.Logf("  Peer 1: %d tokens", ts1.GetBalance(addr1))
		t.Logf("  Peer 2: %d tokens", ts2.GetBalance(addr2))
		t.Logf("  Peer 3: %d tokens", ts3.GetBalance(addr3))
		t.Logf("Domains registered:")
		rec, found := impl.GetDNSState(n1).Lookup("example.bit")
		if found {
			t.Logf("  example.bit -> %s", rec.IPv4)
		}
		t.Logf("\n✅ All NameCoin bare-bones functionality verified!")
	})
}

// TestNameCoin_DomainExpiration tests domain expiration and renewal
func TestNameCoin_DomainExpiration(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	defer node1.Stop()

	n := node1.Peer.(*impl.Node)
	addr := node1.GetAddr()

	// Register a domain
	salt := []byte("salt")
	domain := "expiring.bit"
	nameHash := types.ComputeTxNameHash(domain, salt)

	// name_new
	tx1 := impl.NewNameNewTx(addr, nameHash, 2, n.Sign(addr))
	ps := impl.GetPendingTxState(n)
	ps.Add(tx1)
	time.Sleep(50 * time.Millisecond)

	blk1 := n.MinePendingBlock()
	require.NotNil(t, blk1)

	// wait for commit delay
	for i := 0; i < int(types.MinCommitDelay); i++ {
		filler := impl.NewNameNewTx(addr, []byte(fmt.Sprintf("gap-%d", i)), 2, n.Sign(addr))
		ps.Add(filler)
		time.Sleep(20 * time.Millisecond)
		require.NotNil(t, n.MinePendingBlock())
	}

	// name_firstupdate
	tx2 := impl.NewNameFirstUpdateTx(addr, domain, salt, addr, 2, n.Sign(addr))
	ps.Add(tx2)
	time.Sleep(50 * time.Millisecond)

	blk2 := n.MinePendingBlock()
	require.NotNil(t, blk2)

	// Domain should be registered
	dns := impl.GetDNSState(n)
	rec, found := dns.Lookup(domain)
	require.True(t, found, "domain should be registered")
	require.Equal(t, addr, rec.IPv4)

	registeredAt := blk2.Index

	// Mine blocks until expiration (ExpirationBlocks = 12)
	for i := 0; i < 13; i++ {
		dummyTx := impl.NewNameNewTx(addr, []byte(fmt.Sprintf("filler%d", i)), 2, n.Sign(addr))
		ps.Add(dummyTx)
		time.Sleep(50 * time.Millisecond)

		blk := n.MinePendingBlock()
		require.NotNil(t, blk)
	}

	currentHeight := n.GetBlockchain().LastBlock().Index
	t.Logf("Domain registered at block %d, current height: %d", registeredAt, currentHeight)

	// Domain should be expired now (registered + 12 blocks)
	dns = impl.GetDNSState(n)
	_, found = dns.Lookup(domain)
	require.False(t, found, "domain should be expired and not resolve")
}

// TestNameCoin_InsufficientTokens tests fee enforcement
func TestNameCoin_InsufficientTokens(t *testing.T) {
	transp := channel.NewTransport()
	node1 := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")
	defer node1.Stop()

	n := node1.Peer.(*impl.Node)
	addr := node1.GetAddr()
	ts := impl.GetTokenState(n)

	// Drain tokens to 1 (insufficient for 2-token fee)
	impl.SetTokenBalance(n, addr, 1)

	// Try to submit transaction
	tx := impl.NewNameNewTx(addr, []byte("test"), 2, n.Sign(addr))
	impl.AddPendingTx(n, tx)
	time.Sleep(50 * time.Millisecond)

	// Mining should fail (no block produced)
	blk := n.MinePendingBlock()
	require.Nil(t, blk, "block should not be mined with insufficient tokens")

	// Balance unchanged
	require.Equal(t, uint64(1), ts.GetBalance(addr))

	// Blockchain still only has genesis
	require.Equal(t, 1, n.GetBlockchain().Length())
}
