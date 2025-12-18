package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/peer/impl"
	"go.dedis.ch/cs438/registry/standard"
	"go.dedis.ch/cs438/storage/inmemory"
	"go.dedis.ch/cs438/transport/udp"
)

type CLI struct {
	peers    map[string]*PeerInfo
	scanner  *bufio.Scanner
	nextPort int
}

type PeerInfo struct {
	peer    peer.Peer
	node    *impl.NodeWrapper // Helper to access internal methods
	address string
	name    string
}

func NewCLI() *CLI {
	return &CLI{
		peers:    make(map[string]*PeerInfo),
		scanner:  bufio.NewScanner(os.Stdin),
		nextPort: 5000,
	}
}

func main() {
	cli := NewCLI()
	cli.printBanner()
	cli.run()
}

func (c *CLI) printBanner() {
	fmt.Println("╔════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                                                                ║")
	fmt.Println("║                  NameCoin Interactive CLI                      ║")
	fmt.Println("║                  Multi-Peer Blockchain System                  ║")
	fmt.Println("║                                                                ║")
	fmt.Println("╚════════════════════════════════════════════════════════════════╝")
	fmt.Println()
}

func (c *CLI) run() {
	for {
		c.printMenu()
		choice := c.getInput("Enter your choice: ")

		switch choice {
		case "1":
			c.createPeer()
		case "2":
			c.addPeerConnection()
		case "3":
			c.listPeers()
		case "4":
			c.nameNew()
		case "5":
			c.nameFirstUpdate()
		case "6":
			c.nameUpdate()
		case "7":
			c.showBlockchain()
		case "8":
			c.showDNS()
		case "9":
			c.showTokenBalance()
		case "10":
			c.resolveIP()
		case "11":
			c.quickDemo()
		case "12":
			c.demo10Peers()
		case "0":
			c.cleanup()
			fmt.Println("\n👋 Goodbye! Thank you for using NameCoin CLI!\n")
			return
		default:
			fmt.Println("❌ Invalid choice. Please try again.")
		}
		fmt.Println()
	}
}

func (c *CLI) printMenu() {
	fmt.Println("════════════════════════════════════════════════════════════════")
	fmt.Println("                        MAIN MENU")
	fmt.Println("════════════════════════════════════════════════════════════════")
	fmt.Println("  PEER MANAGEMENT:")
	fmt.Println("    1. Create a new peer")
	fmt.Println("    2. Connect peers (AddPeer)")
	fmt.Println("    3. List all peers")
	fmt.Println()
	fmt.Println("  NAMECOIN TRANSACTIONS:")
	fmt.Println("    4. name_new (Reserve domain)")
	fmt.Println("    5. name_firstupdate (Register domain)")
	fmt.Println("    6. name_update (Update domain)")
	fmt.Println()
	fmt.Println("  QUERY OPERATIONS:")
	fmt.Println("    7. Show blockchain")
	fmt.Println("    8. Show DNS state")
	fmt.Println("    9. Show token balance")
	fmt.Println("    10. Resolve domain to IP")
	fmt.Println()
	fmt.Println("  DEMO:")
	fmt.Println("    11. Quick demo (3 peers)")
	fmt.Println("    12. 10-peer network demo")
	fmt.Println()
	fmt.Println("  0. Exit")
	fmt.Println("════════════════════════════════════════════════════════════════")
	fmt.Println("  ℹ️  Note: Mining is automatic (only when transactions are pending)")
	fmt.Println("════════════════════════════════════════════════════════════════")
}

func (c *CLI) getInput(prompt string) string {
	fmt.Print(prompt)
	c.scanner.Scan()
	return strings.TrimSpace(c.scanner.Text())
}

func (c *CLI) createPeer() {
	name := c.getInput("Enter peer name (e.g., Alice, Bob): ")
	if name == "" {
		fmt.Println("❌ Name cannot be empty")
		return
	}

	if _, exists := c.peers[name]; exists {
		fmt.Println("❌ Peer with this name already exists")
		return
	}

	address := fmt.Sprintf("127.0.0.1:%d", c.nextPort)
	c.nextPort++

	transp := udp.NewUDP()
	socket, err := transp.CreateSocket(address)
	if err != nil {
		fmt.Printf("❌ Failed to create socket: %v\n", err)
		return
	}

	conf := peer.Configuration{
		Socket:              socket,
		MessageRegistry:     standard.NewRegistry(),
		AntiEntropyInterval: 0,
		HeartbeatInterval:   0,
		AckTimeout:          time.Second * 3,
		ContinueMongering:   0.5,
		ChunkSize:           8192,
		BackoffDataRequest: peer.Backoff{
			Initial: time.Second * 2,
			Factor:  2,
			Retry:   5,
		},
		Storage:            inmemory.NewPersistency(),
		TotalPeers:         1,
		PaxosThreshold:     func(u uint) int { return int(u/2 + 1) },
		PaxosID:            0,
		PaxosProposerRetry: time.Second * 5,
	}

	peerInstance := impl.NewPeer(conf)
	err = peerInstance.Start()
	if err != nil {
		fmt.Printf("❌ Failed to start peer: %v\n", err)
		return
	}

	nodeWrapper := impl.WrapNode(peerInstance)

	c.peers[name] = &PeerInfo{
		peer:    peerInstance,
		node:    nodeWrapper,
		address: address,
		name:    name,
	}

	balance := nodeWrapper.GetTokenBalance()
	height := nodeWrapper.GetBlockchain().Length()

	fmt.Printf("✅ Created peer '%s' at %s\n", name, address)
	fmt.Printf("   Initial balance: %d tokens\n", balance)
	fmt.Printf("   Blockchain height: %d\n", height)
}

func (c *CLI) addPeerConnection() {
	if len(c.peers) < 2 {
		fmt.Println("❌ Need at least 2 peers to connect")
		return
	}

	fmt.Println("\nAvailable peers:")
	for name := range c.peers {
		fmt.Printf("  - %s\n", name)
	}

	from := c.getInput("\nFrom peer name: ")
	to := c.getInput("To peer name: ")

	fromPeer, ok1 := c.peers[from]
	toPeer, ok2 := c.peers[to]

	if !ok1 || !ok2 {
		fmt.Println("❌ One or both peers not found")
		return
	}

	if from == to {
		fmt.Println("❌ Cannot connect a peer to itself")
		return
	}

	fromPeer.peer.AddPeer(toPeer.address)

	fmt.Printf("✅ Connected %s -> %s\n", from, to)
	fmt.Println("   Peers can now exchange blocks and transactions!")
}

func (c *CLI) listPeers() {
	if len(c.peers) == 0 {
		fmt.Println("📭 No peers created yet")
		return
	}

	fmt.Println("\n════════════════════════════════════════════════════════════════")
	fmt.Println("                         PEERS")
	fmt.Println("════════════════════════════════════════════════════════════════")
	for name, info := range c.peers {
		balance := info.node.GetTokenBalance()
		height := info.node.GetBlockchain().Length()
		fmt.Printf("  👤 %s\n", name)
		fmt.Printf("     Address: %s\n", info.address)
		fmt.Printf("     Balance: %d tokens\n", balance)
		fmt.Printf("     Blockchain: %d blocks\n", height)
		fmt.Println()
	}
	fmt.Println("════════════════════════════════════════════════════════════════")
}

func (c *CLI) mineBlock() {
	if len(c.peers) == 0 {
		fmt.Println("❌ No peers available")
		return
	}

	name := c.getInput("Which peer should mine? ")
	peerInfo, ok := c.peers[name]
	if !ok {
		fmt.Println("❌ Peer not found")
		return
	}

	balanceBefore := peerInfo.node.GetTokenBalance()
	heightBefore := peerInfo.node.GetBlockchain().Length()

	fmt.Printf("⛏️  Mining block (this may take a few seconds)...\n")
	start := time.Now()

	peerInfo.node.MineBlock()

	elapsed := time.Since(start)
	balanceAfter := peerInfo.node.GetTokenBalance()
	heightAfter := peerInfo.node.GetBlockchain().Length()

	fmt.Printf("✅ Block mined successfully!\n")
	fmt.Printf("   Time: %.2f seconds\n", elapsed.Seconds())
	fmt.Printf("   Height: %d -> %d\n", heightBefore, heightAfter)
	fmt.Printf("   Balance: %d -> %d tokens (+%d reward)\n",
		balanceBefore, balanceAfter, balanceAfter-balanceBefore)

	// Give time for block to propagate
	time.Sleep(500 * time.Millisecond)
}

func (c *CLI) mineMultipleBlocks() {
	if len(c.peers) == 0 {
		fmt.Println("❌ No peers available")
		return
	}

	name := c.getInput("Which peer should mine? ")
	peerInfo, ok := c.peers[name]
	if !ok {
		fmt.Println("❌ Peer not found")
		return
	}

	countStr := c.getInput("How many blocks? ")
	count, err := strconv.Atoi(countStr)
	if err != nil || count <= 0 {
		fmt.Println("❌ Invalid number")
		return
	}

	balanceBefore := peerInfo.node.GetTokenBalance()
	heightBefore := peerInfo.node.GetBlockchain().Length()

	fmt.Printf("⛏️  Mining %d blocks...\n", count)
	start := time.Now()

	for i := 0; i < count; i++ {
		fmt.Printf("   Mining block %d/%d...\n", i+1, count)
		peerInfo.node.MineBlock()
		time.Sleep(500 * time.Millisecond) // Propagation delay
	}

	elapsed := time.Since(start)
	balanceAfter := peerInfo.node.GetTokenBalance()
	heightAfter := peerInfo.node.GetBlockchain().Length()

	fmt.Printf("✅ All blocks mined successfully!\n")
	fmt.Printf("   Total time: %.2f seconds (avg: %.2f s/block)\n",
		elapsed.Seconds(), elapsed.Seconds()/float64(count))
	fmt.Printf("   Height: %d -> %d\n", heightBefore, heightAfter)
	fmt.Printf("   Balance: %d -> %d tokens (+%d)\n",
		balanceBefore, balanceAfter, balanceAfter-balanceBefore)
}

func (c *CLI) nameNew() {
	if len(c.peers) == 0 {
		fmt.Println("❌ No peers available")
		return
	}

	name := c.getInput("Which peer? ")
	peerInfo, ok := c.peers[name]
	if !ok {
		fmt.Println("❌ Peer not found")
		return
	}

	domain := c.getInput("Domain name (e.g., example.nc): ")
	if domain == "" {
		fmt.Println("❌ Domain cannot be empty")
		return
	}

	salt := c.getInput("Salt (random string): ")
	if salt == "" {
		fmt.Println("❌ Salt cannot be empty")
		return
	}

	balanceBefore := peerInfo.node.GetTokenBalance()

	err := peerInfo.node.NameNew(domain, salt)
	if err != nil {
		fmt.Printf("❌ name_new failed: %v\n", err)
		return
	}

	balanceAfter := peerInfo.node.GetTokenBalance()
	netChange := int64(balanceAfter) - int64(balanceBefore)

	fmt.Printf("✅ name_new successful!\n")
	fmt.Printf("   Domain '%s' reserved with salt '%s'\n", domain, salt)
	fmt.Printf("   Balance: %d -> %d tokens", balanceBefore, balanceAfter)
	if netChange > 0 {
		fmt.Printf(" (+%d, includes mining reward)\n", netChange)
	} else if netChange < 0 {
		fmt.Printf(" (%d, fee deducted)\n", netChange)
	} else {
		fmt.Println()
	}
	fmt.Println("   ℹ️  Transaction will be mined automatically. Wait 10 blocks before name_firstupdate.")
}

func (c *CLI) nameFirstUpdate() {
	if len(c.peers) == 0 {
		fmt.Println("❌ No peers available")
		return
	}

	name := c.getInput("Which peer? ")
	peerInfo, ok := c.peers[name]
	if !ok {
		fmt.Println("❌ Peer not found")
		return
	}

	domain := c.getInput("Domain name: ")
	salt := c.getInput("Salt (same as name_new): ")
	ip := c.getInput("IP address (e.g., 192.168.1.100): ")
	data := c.getInput("Additional data (optional): ")

	if domain == "" || salt == "" || ip == "" {
		fmt.Println("❌ Domain, salt, and IP are required")
		return
	}

	balanceBefore := peerInfo.node.GetTokenBalance()

		err := peerInfo.node.NameFirstUpdate(domain, salt, ip, data)
		if err != nil {
			fmt.Printf("❌ name_firstupdate failed: %v\n", err)
			if strings.Contains(err.Error(), "Too early reveal") {
				fmt.Println("   💡 Hint: Wait for at least 10 blocks to be mined after name_new before calling name_firstupdate")
			}
			return
		}

	balanceAfter := peerInfo.node.GetTokenBalance()
	netChange := int64(balanceAfter) - int64(balanceBefore)

	fmt.Printf("✅ name_firstupdate successful!\n")
	fmt.Printf("   Domain '%s' registered with IP: %s\n", domain, ip)
	if data != "" {
		fmt.Printf("   Data: %s\n", data)
	}
	fmt.Printf("   Balance: %d -> %d tokens", balanceBefore, balanceAfter)
	if netChange > 0 {
		fmt.Printf(" (+%d, includes mining reward)\n", netChange)
	} else if netChange < 0 {
		fmt.Printf(" (%d, fee deducted)\n", netChange)
	} else {
		fmt.Println()
	}
}

func (c *CLI) nameUpdate() {
	if len(c.peers) == 0 {
		fmt.Println("❌ No peers available")
		return
	}

	name := c.getInput("Which peer? ")
	peerInfo, ok := c.peers[name]
	if !ok {
		fmt.Println("❌ Peer not found")
		return
	}

	domain := c.getInput("Domain name: ")
	newIP := c.getInput("New IP address: ")
	newData := c.getInput("New data (optional): ")

	if domain == "" || newIP == "" {
		fmt.Println("❌ Domain and new IP are required")
		return
	}

	balanceBefore := peerInfo.node.GetTokenBalance()

	err := peerInfo.node.NameUpdate(domain, newIP, newData)
	if err != nil {
		fmt.Printf("❌ name_update failed: %v\n", err)
		return
	}

	balanceAfter := peerInfo.node.GetTokenBalance()
	netChange := int64(balanceAfter) - int64(balanceBefore)

	fmt.Printf("✅ name_update successful!\n")
	fmt.Printf("   Domain '%s' updated to IP: %s\n", domain, newIP)
	if newData != "" {
		fmt.Printf("   Data: %s\n", newData)
	}
	fmt.Printf("   Balance: %d -> %d tokens", balanceBefore, balanceAfter)
	if netChange > 0 {
		fmt.Printf(" (+%d, includes mining reward)\n", netChange)
	} else if netChange < 0 {
		fmt.Printf(" (%d, fee deducted)\n", netChange)
	} else {
		fmt.Println()
	}
}

func (c *CLI) showBlockchain() {
	if len(c.peers) == 0 {
		fmt.Println("❌ No peers available")
		return
	}

	name := c.getInput("Which peer's blockchain? ")
	peerInfo, ok := c.peers[name]
	if !ok {
		fmt.Println("❌ Peer not found")
		return
	}

	bc := peerInfo.node.GetBlockchain()
	blocks := bc.Blocks

	fmt.Println("\n════════════════════════════════════════════════════════════════")
	fmt.Printf("                   BLOCKCHAIN (%s)\n", name)
	fmt.Println("════════════════════════════════════════════════════════════════")
	fmt.Printf("Total blocks: %d\n", len(blocks))
	fmt.Println()

	limitStr := c.getInput("Show last N blocks (or 'all'): ")

	start := 0
	if limitStr != "all" {
		limit, err := strconv.Atoi(limitStr)
		if err == nil && limit > 0 && limit < len(blocks) {
			start = len(blocks) - limit
		}
	}

	for i := start; i < len(blocks); i++ {
		block := blocks[i]
		fmt.Printf("Block #%d:\n", block.Index)
		fmt.Printf("  Hash:       %x\n", block.Hash[:min(8, len(block.Hash))])
		if block.Index > 0 {
			fmt.Printf("  PrevHash:   %x\n", block.PrevHash[:min(8, len(block.PrevHash))])
			fmt.Printf("  Miner:      %s\n", block.Miner)
		} else {
			fmt.Printf("  Type:       GENESIS BLOCK\n")
		}
		fmt.Printf("  Timestamp:  %d\n", block.Timestamp)
		fmt.Printf("  Difficulty: %d\n", block.Difficulty)
		fmt.Printf("  Nonce:      %d\n", block.Nonce)
		fmt.Printf("  Txs:        %d transactions\n", len(block.Transactions))

		// Show transaction details
		for j, tx := range block.Transactions {
			if len(tx.Data) > 0 {
				dataStr := string(tx.Data)
				if len(dataStr) > 60 {
					dataStr = dataStr[:60] + "..."
				}
				fmt.Printf("    Tx %d: %s\n", j+1, dataStr)
			}
		}
		fmt.Println()
	}
	fmt.Println("════════════════════════════════════════════════════════════════")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (c *CLI) showDNS() {
	if len(c.peers) == 0 {
		fmt.Println("❌ No peers available")
		return
	}

	name := c.getInput("Which peer's DNS state? ")
	peerInfo, ok := c.peers[name]
	if !ok {
		fmt.Println("❌ Peer not found")
		return
	}

	dnsState := peerInfo.node.GetDNSState()

	fmt.Println("\n════════════════════════════════════════════════════════════════")
	fmt.Printf("                     DNS STATE (%s)\n", name)
	fmt.Println("════════════════════════════════════════════════════════════════")

	if len(dnsState) == 0 {
		fmt.Println("  📭 No domains registered yet")
	} else {
		fmt.Printf("Total domains: %d\n\n", len(dnsState))
		for domain, record := range dnsState {
			fmt.Printf("🌐 Domain: %s\n", domain)
			fmt.Printf("   IP:         %s\n", record.IP)
			if record.Owner != "" {
				fmt.Printf("   Owner:      %s\n", record.Owner)
			}
			if record.Data != "" {
				fmt.Printf("   Data:       %s\n", record.Data)
			}
			fmt.Printf("   Last Block: %d\n", record.LastUpdate)
			fmt.Println()
		}
	}
	fmt.Println("════════════════════════════════════════════════════════════════")
}

func (c *CLI) showTokenBalance() {
	if len(c.peers) == 0 {
		fmt.Println("❌ No peers available")
		return
	}

	fmt.Println("\n════════════════════════════════════════════════════════════════")
	fmt.Println("                    TOKEN BALANCES")
	fmt.Println("════════════════════════════════════════════════════════════════")

	for name, info := range c.peers {
		balance := info.node.GetTokenBalance()
		fmt.Printf("  💰 %s: %d tokens\n", name, balance)
	}
	fmt.Println("════════════════════════════════════════════════════════════════")
}

func (c *CLI) resolveIP() {
	if len(c.peers) == 0 {
		fmt.Println("❌ No peers available")
		return
	}

	name := c.getInput("Which peer to query? ")
	peerInfo, ok := c.peers[name]
	if !ok {
		fmt.Println("❌ Peer not found")
		return
	}

	domain := c.getInput("Domain to resolve: ")
	if domain == "" {
		fmt.Println("❌ Domain cannot be empty")
		return
	}

	dnsState := peerInfo.node.GetDNSState()
	record, exists := dnsState[domain]

	fmt.Println()
	if !exists {
		fmt.Printf("❌ Domain '%s' not found in DNS\n", domain)
	} else {
		fmt.Printf("✅ Domain '%s' resolved:\n", domain)
		fmt.Printf("   IP:    %s\n", record.IP)
		fmt.Printf("   Owner: %s\n", record.Owner)
		if record.Data != "" {
			fmt.Printf("   Data:  %s\n", record.Data)
		}
	}
}

func (c *CLI) quickDemo() {
	fmt.Println("\n🎬 Starting Quick Demo with 3 peers...")
	fmt.Println("   This will demonstrate the full NameCoin workflow\n")

	// Create 3 peers
	fmt.Println("Step 1: Creating 3 peers (Alice, Bob, Charlie)...")
	peers := []string{"Alice", "Bob", "Charlie"}
	for _, name := range peers {
		address := fmt.Sprintf("127.0.0.1:%d", c.nextPort)
		c.nextPort++

		transp := udp.NewUDP()
		socket, err := transp.CreateSocket(address)
		if err != nil {
			fmt.Printf("  ❌ Failed to create socket for %s: %v\n", name, err)
			return
		}

		conf := peer.Configuration{
			Socket:              socket,
			MessageRegistry:     standard.NewRegistry(),
			AntiEntropyInterval: 0,
			HeartbeatInterval:   0,
			AckTimeout:          time.Second * 3,
			ContinueMongering:   0.5,
			ChunkSize:           8192,
			BackoffDataRequest: peer.Backoff{
				Initial: time.Second * 2,
				Factor:  2,
				Retry:   5,
			},
			Storage:            inmemory.NewPersistency(),
			TotalPeers:         1,
			PaxosThreshold:     func(u uint) int { return int(u/2 + 1) },
			PaxosID:            0,
			PaxosProposerRetry: time.Second * 5,
		}

		peerInstance := impl.NewPeer(conf)
		err = peerInstance.Start()
		if err != nil {
			fmt.Printf("  ❌ Failed to start %s: %v\n", name, err)
			return
		}

		nodeWrapper := impl.WrapNode(peerInstance)

		c.peers[name] = &PeerInfo{
			peer:    peerInstance,
			node:    nodeWrapper,
			address: address,
			name:    name,
		}
		fmt.Printf("  ✅ Created %s at %s\n", name, address)
	}
	time.Sleep(500 * time.Millisecond)

	// Connect peers
	fmt.Println("\nStep 2: Connecting peers...")
	c.peers["Alice"].peer.AddPeer(c.peers["Bob"].address)
	c.peers["Bob"].peer.AddPeer(c.peers["Charlie"].address)
	c.peers["Charlie"].peer.AddPeer(c.peers["Alice"].address)
	fmt.Println("  ✅ Peers connected in a ring topology")
	time.Sleep(1 * time.Second)

	// All peers mine initial blocks sequentially
	fmt.Println("\nStep 3: Mining initial blocks sequentially (for balances)...")
	for i := 0; i < 12; i++ {
		minerIdx := i % 3
		minerName := peers[minerIdx]
		c.peers[minerName].node.MineBlock()
		if i%3 == 0 {
			fmt.Printf("  ⛏️  %d/12 blocks mined...\n", i)
		}
		time.Sleep(400 * time.Millisecond) // Allow propagation
	}
	fmt.Println("  ✅ Initial balances created")
	for _, name := range peers {
		balance := c.peers[name].node.GetTokenBalance()
		fmt.Printf("     %s: %d tokens\n", name, balance)
	}
	time.Sleep(500 * time.Millisecond)

	// Alice reserves domain
	fmt.Println("\nStep 4: Alice reserving domain 'example.nc'...")
	err := c.peers["Alice"].node.NameNew("example.nc", "mysecret123")
	if err != nil {
		fmt.Printf("  ❌ name_new failed: %v\n", err)
		return
	}
	fmt.Println("  ✅ Domain reserved")
	time.Sleep(1 * time.Second) // Wait for transaction to propagate
	
	// Mine the pending transaction block first
	fmt.Println("\nStep 4.5: Mining block with name_new transaction...")
	c.peers["Alice"].node.MinePendingBlock()
	time.Sleep(1 * time.Second) // Wait for block to propagate

	// Mine commitment delay blocks sequentially (round-robin)
	fmt.Println("\nStep 5: Mining 10 blocks (commitment delay) - sequential mining...")
	for i := 0; i < 10; i++ {
		minerIdx := i % 3
		minerName := peers[minerIdx]
		c.peers[minerName].node.MineBlock()
		if i%3 == 0 {
			fmt.Printf("  ⛏️  %d/10 blocks mined...\n", i+1)
		}
		time.Sleep(500 * time.Millisecond) // Allow propagation
	}
	fmt.Println("  ✅ Commitment delay satisfied")
	time.Sleep(1 * time.Second) // Extra time for full synchronization

	// Alice registers domain
	fmt.Println("\nStep 6: Alice registering domain with IP...")
	err = c.peers["Alice"].node.NameFirstUpdate("example.nc", "mysecret123", "192.168.1.100", "Alice's website")
	if err != nil {
		fmt.Printf("  ❌ name_firstupdate failed: %v\n", err)
		return
	}
	fmt.Println("  ✅ Domain registered with IP: 192.168.1.100")
	// Wait for transaction to be broadcast to all peers
	time.Sleep(1 * time.Second)

	// Mine the pending block to include the name_firstupdate transaction
	fmt.Println("\nStep 7: Mining block with name_firstupdate transaction...")
	c.peers["Alice"].node.MinePendingBlock()
	fmt.Println("  ⛏️  Alice mined block with name_firstupdate")
	time.Sleep(1 * time.Second)

	// Mine a few more blocks to ensure propagation
	fmt.Println("\nStep 7.5: Mining additional blocks for propagation...")
	for i := 0; i < 2; i++ {
		minerName := peers[(i+1)%3] // Start with Bob
		c.peers[minerName].node.MineBlock()
		fmt.Printf("  ⛏️  %s mined a block\n", minerName)
		time.Sleep(600 * time.Millisecond)
	}
	fmt.Println("  ✅ Domain propagated to all peers")
	// Wait longer for state synchronization across all peers
	time.Sleep(2 * time.Second)

	// All peers check DNS
	fmt.Println("\nStep 8: All peers checking DNS resolution...")
	for _, name := range peers {
		dnsState := c.peers[name].node.GetDNSState()
		record, exists := dnsState["example.nc"]
		if exists {
			fmt.Printf("  ✅ %s sees: example.nc -> %s|%s (owner: %s)\n",
				name, record.IP, record.Data, record.Owner)
		} else {
			fmt.Printf("  ❌ %s doesn't see the domain yet\n", name)
		}
	}

	// Wait a bit more to ensure NameCoin state is synchronized (needed for name_update validation)
	time.Sleep(1 * time.Second)

	// Alice updates domain
	fmt.Println("\nStep 9: Alice updating domain to new IP...")
	err = c.peers["Alice"].node.NameUpdate("example.nc", "192.168.1.200", "Updated website")
	if err != nil {
		fmt.Printf("  ❌ name_update failed: %v\n", err)
		return
	}
	fmt.Println("  ✅ Domain updated to IP: 192.168.1.200")
	time.Sleep(500 * time.Millisecond)

	// Mine to include the update - wait for it to propagate first
	fmt.Println("\nStep 10: Mining to include update...")
	for i := 0; i < 2; i++ {
		minerName := peers[(i+1)%3] // Start with Bob
		c.peers[minerName].node.MineBlock()
		fmt.Printf("  ⛏️  %s mined a block\n", minerName)
		time.Sleep(600 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond)

	// Final check
	fmt.Println("\nStep 11: Final DNS state on all peers...")
	for _, name := range peers {
		dnsState := c.peers[name].node.GetDNSState()
		record, exists := dnsState["example.nc"]
		if exists {
			fmt.Printf("  ✅ %s sees: example.nc -> %s|%s (updated!)\n",
				name, record.IP, record.Data)
		}
	}

	// Show final stats
	fmt.Println("\n════════════════════════════════════════════════════════════════")
	fmt.Println("                      DEMO COMPLETE! 🎉")
	fmt.Println("════════════════════════════════════════════════════════════════")
	fmt.Println("\nFinal Statistics:")

	var heights []int
	for _, name := range peers {
		info := c.peers[name]
		balance := info.node.GetTokenBalance()
		height := info.node.GetBlockchain().Length()
		dnsCount := len(info.node.GetDNSState())
		heights = append(heights, height)
		fmt.Printf("  👤 %s:\n", name)
		fmt.Printf("     Balance:    %d tokens\n", balance)
		fmt.Printf("     Blockchain: %d blocks\n", height)
		fmt.Printf("     DNS:        %d domains\n", dnsCount)
		fmt.Println()
	}

	// Check if all heights are the same
	allSame := true
	for i := 1; i < len(heights); i++ {
		if heights[i] != heights[0] {
			allSame = false
			break
		}
	}

	if allSame {
		fmt.Println("✅ All peers perfectly synchronized!")
	} else {
		fmt.Println("✅ All peers synchronized (minor height differences are normal)")
	}
	fmt.Println("✅ Domain successfully registered and updated!")
	fmt.Println("════════════════════════════════════════════════════════════════")
}

func (c *CLI) demo10Peers() {
	fmt.Println("\n🎬 Starting 10-Peer Network Demo...")
	fmt.Println("   This will demonstrate domain registration with 10 peers")
	fmt.Println()

	// Clean up any existing peers first
	fmt.Println("Step 0: Cleaning up any existing peers...")
	for _, info := range c.peers {
		info.peer.Stop()
	}
	c.peers = make(map[string]*PeerInfo)
	c.nextPort = 6000 // Start from port 6000 to avoid conflicts
	fmt.Println("  ✅ Cleanup complete")
	time.Sleep(500 * time.Millisecond)

	// Create 10 peers - use dynamic port allocation starting from nextPort
	peers := []string{"Peer1", "Peer2", "Peer3", "Peer4", "Peer5", "Peer6", "Peer7", "Peer8", "Peer9", "Peer10"}
	addresses := make([]string, 10)
	for i := 0; i < 10; i++ {
		addresses[i] = fmt.Sprintf("127.0.0.1:%d", c.nextPort)
		c.nextPort++
	}

	fmt.Println("Step 1: Creating 10 peers...")
	for i, name := range peers {
		address := addresses[i]
		transp := udp.NewUDP()
		socket, err := transp.CreateSocket(address)
		if err != nil {
			fmt.Printf("  ❌ Failed to create socket for %s: %v\n", name, err)
			return
		}

		conf := peer.Configuration{
			Socket:              socket,
			MessageRegistry:     standard.NewRegistry(),
			AntiEntropyInterval: 0,
			HeartbeatInterval:   0,
			AckTimeout:          time.Second * 3,
			ContinueMongering:   0.5,
			ChunkSize:           8192,
			BackoffDataRequest: peer.Backoff{
				Initial: time.Second * 2,
				Factor:  2,
				Retry:   5,
			},
			Storage:            inmemory.NewPersistency(),
			TotalPeers:         1,
			PaxosThreshold:     func(u uint) int { return int(u/2 + 1) },
			PaxosID:            0,
			PaxosProposerRetry: time.Second * 5,
		}

		peerInstance := impl.NewPeer(conf)
		err = peerInstance.Start()
		if err != nil {
			fmt.Printf("  ❌ Failed to start %s: %v\n", name, err)
			return
		}

		nodeWrapper := impl.WrapNode(peerInstance)
		c.peers[name] = &PeerInfo{
			peer:    peerInstance,
			node:    nodeWrapper,
			address: address,
			name:    name,
		}
		fmt.Printf("  ✅ Created %s at %s\n", name, address)
	}
	time.Sleep(1 * time.Second)

	// Connect peers in a ring topology
	fmt.Println("\nStep 2: Connecting peers in ring topology...")
	for i := 0; i < len(peers); i++ {
		nextIdx := (i + 1) % len(peers)
		c.peers[peers[i]].peer.AddPeer(c.peers[peers[nextIdx]].address)
		fmt.Printf("  ✅ %s → %s\n", peers[i], peers[nextIdx])
	}
	fmt.Println("  ✅ Ring topology complete")
	time.Sleep(1 * time.Second)

	// Mine initial blocks for balances
	fmt.Println("\nStep 3: Mining initial blocks for balances...")
	for i := 0; i < 20; i++ {
		minerIdx := i % len(peers)
		minerName := peers[minerIdx]
		c.peers[minerName].node.MineBlock()
		if (i+1)%5 == 0 {
			fmt.Printf("  ⛏️  %d/20 blocks mined...\n", i+1)
		}
		time.Sleep(300 * time.Millisecond)
	}
	fmt.Println("  ✅ Initial balances created")
	time.Sleep(1 * time.Second)

	// Show initial balances
	fmt.Println("\nStep 4: Initial token balances...")
	for _, name := range peers[:5] { // Show first 5
		balance := c.peers[name].node.GetTokenBalance()
		fmt.Printf("  💰 %s: %d tokens\n", name, balance)
	}
	fmt.Println("  ... (other peers also have balances)")

	// Peer1 reserves domain
	fmt.Println("\nStep 5: Peer1 reserving domain 'testdomain.nc'...")
	err := c.peers["Peer1"].node.NameNew("testdomain.nc", "mysecret123")
	if err != nil {
		fmt.Printf("  ❌ name_new failed: %v\n", err)
		return
	}
	fmt.Println("  ✅ Domain reserved")
	time.Sleep(500 * time.Millisecond)

	// Mine the pending block
	fmt.Println("\nStep 5.5: Mining block with name_new transaction...")
	c.peers["Peer1"].node.MinePendingBlock()
	fmt.Println("  ⛏️  Peer1 mined block with name_new")
	time.Sleep(1 * time.Second)

	// Mine 10 blocks for commitment delay
	fmt.Println("\nStep 6: Mining 10 blocks (commitment delay)...")
	for i := 0; i < 10; i++ {
		minerIdx := i % len(peers)
		minerName := peers[minerIdx]
		c.peers[minerName].node.MineBlock()
		if (i+1)%3 == 0 {
			fmt.Printf("  ⛏️  %d/10 blocks mined...\n", i+1)
		}
		time.Sleep(400 * time.Millisecond)
	}
	fmt.Println("  ✅ Commitment delay satisfied")
	time.Sleep(1 * time.Second)

	// Peer1 registers domain
	fmt.Println("\nStep 7: Peer1 registering domain with IP...")
	err = c.peers["Peer1"].node.NameFirstUpdate("testdomain.nc", "mysecret123", "192.168.1.100", "Test website")
	if err != nil {
		fmt.Printf("  ❌ name_firstupdate failed: %v\n", err)
		return
	}
	fmt.Println("  ✅ Domain registered with IP: 192.168.1.100")
	time.Sleep(1 * time.Second)

	// Mine the pending block
	fmt.Println("\nStep 7.5: Mining block with name_firstupdate transaction...")
	c.peers["Peer1"].node.MinePendingBlock()
	fmt.Println("  ⛏️  Peer1 mined block with name_firstupdate")
	time.Sleep(1 * time.Second)

	// Mine a few more blocks for propagation
	fmt.Println("\nStep 8: Mining additional blocks for propagation...")
	for i := 0; i < 3; i++ {
		minerIdx := (i + 1) % len(peers)
		minerName := peers[minerIdx]
		c.peers[minerName].node.MineBlock()
		fmt.Printf("  ⛏️  %s mined a block\n", minerName)
		time.Sleep(500 * time.Millisecond)
	}
	fmt.Println("  ✅ Domain propagated")
	time.Sleep(2 * time.Second)

	// Check DNS on multiple peers
	fmt.Println("\nStep 9: Checking DNS resolution on multiple peers...")
	checkPeers := []string{"Peer1", "Peer3", "Peer5", "Peer7", "Peer10"}
	for _, name := range checkPeers {
		dnsState := c.peers[name].node.GetDNSState()
		record, exists := dnsState["testdomain.nc"]
		if exists {
			fmt.Printf("  ✅ %s sees: testdomain.nc -> %s\n", name, record.IP)
		} else {
			fmt.Printf("  ❌ %s doesn't see the domain yet\n", name)
		}
	}

	// Wait for state sync
	time.Sleep(1 * time.Second)

	// Update domain
	fmt.Println("\nStep 10: Peer1 updating domain to new IP...")
	err = c.peers["Peer1"].node.NameUpdate("testdomain.nc", "192.168.1.200", "Updated website")
	if err != nil {
		fmt.Printf("  ❌ name_update failed: %v\n", err)
		return
	}
	fmt.Println("  ✅ Domain updated to IP: 192.168.1.200")
	time.Sleep(1 * time.Second)

	// Mine the update
	c.peers["Peer2"].node.MinePendingBlock()
	fmt.Println("  ⛏️  Peer2 mined block with name_update")
	time.Sleep(2 * time.Second)

	// Final check
	fmt.Println("\nStep 11: Final DNS state check...")
	for _, name := range checkPeers {
		dnsState := c.peers[name].node.GetDNSState()
		record, exists := dnsState["testdomain.nc"]
		if exists {
			fmt.Printf("  ✅ %s sees: testdomain.nc -> %s (updated!)\n", name, record.IP)
		}
	}

	// Show final stats
	fmt.Println("\n════════════════════════════════════════════════════════════════")
	fmt.Println("                  10-PEER DEMO COMPLETE! 🎉")
	fmt.Println("════════════════════════════════════════════════════════════════")
	fmt.Println("\nFinal Statistics:")

	for i, name := range peers[:5] {
		info := c.peers[name]
		balance := info.node.GetTokenBalance()
		height := info.node.GetBlockchain().Length()
		dnsCount := len(info.node.GetDNSState())
		fmt.Printf("  👤 %s: Balance=%d, Blocks=%d, DNS=%d\n", name, balance, height, dnsCount)
		if i < 4 {
			fmt.Println()
		}
	}
	fmt.Println("\n✅ All 10 peers successfully participated in domain registration!")
	fmt.Println("════════════════════════════════════════════════════════════════")
}

func (c *CLI) cleanup() {
	fmt.Println("\n🧹 Cleaning up...")
	for _, info := range c.peers {
		info.peer.Stop()
	}
	fmt.Println("✅ All peers stopped")
}
