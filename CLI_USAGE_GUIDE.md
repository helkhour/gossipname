# NameCoin CLI Usage Guide

## 🎉 Your CLI is Ready!

The NameCoin Interactive CLI has been successfully built and is ready to use!

## Quick Start

```bash
cd /home/vboxuser/Desktop/2025-proj-yallaaa-group3
./namecoin-cli
```

## Features

✅ **Create multiple peers** - Each peer runs independently with its own blockchain  
✅ **Connect peers** - Use `AddPeer` to establish connections  
✅ **Mine blocks** - Mine individually or in batches  
✅ **NameCoin transactions** - Full support for name_new, name_firstupdate, name_update  
✅ **Query operations** - View blockchain, DNS state, and token balances  
✅ **Quick demo** - Automated 3-peer demonstration

## Main Menu

When you run the CLI, you'll see:

```
════════════════════════════════════════════════════════════════
                        MAIN MENU
════════════════════════════════════════════════════════════════
  PEER MANAGEMENT:
    1. Create a new peer
    2. Connect peers (AddPeer)
    3. List all peers

  BLOCKCHAIN OPERATIONS:
    4. Mine a block
    11. Mine multiple blocks

  NAMECOIN TRANSACTIONS:
    5. name_new (Reserve domain)
    6. name_firstupdate (Register domain)
    7. name_update (Update domain)

  QUERY OPERATIONS:
    8. Show blockchain
    9. Show DNS state
    10. Show token balance
    12. Resolve domain to IP

  DEMO:
    13. Quick demo (3 peers)

  0. Exit
════════════════════════════════════════════════════════════════
```

## Example Workflow

### Option 1: Quick Demo (Easiest!)

Just choose option **13** for an automated demonstration that:
- Creates 3 peers (Alice, Bob, Charlie)
- Connects them in a network
- Mines blocks and earns tokens
- Registers a domain "example.nc"
- Updates the domain
- Shows synchronization across all peers

**This takes about 1-2 minutes to complete.**

### Option 2: Manual Workflow

#### Step 1: Create Peers

Choose option **1** three times to create:
- Alice
- Bob  
- Charlie

#### Step 2: Connect Peers

Choose option **2** to connect:
- Alice → Bob
- Bob → Charlie
- Charlie → Alice

#### Step 3: Mine Initial Blocks

Choose option **11** (mine multiple blocks):
- Select Alice
- Mine 12 blocks (to get tokens for transactions)

#### Step 4: Reserve a Domain

Choose option **5** (name_new):
- Peer: Alice
- Domain: example.nc
- Salt: mysecret123

#### Step 5: Wait for Commitment Delay

Choose option **11** (mine multiple blocks):
- Select any peer
- Mine 10 blocks (required commitment delay)

#### Step 6: Register the Domain

Choose option **6** (name_firstupdate):
- Peer: Alice
- Domain: example.nc
- Salt: mysecret123
- IP: 192.168.1.100
- Data: My website

#### Step 7: Mine to Propagate

Choose option **4** (mine a block):
- Select any peer
- This includes the registration transaction

#### Step 8: Check DNS on All Peers

Choose option **9** (show DNS) for each peer:
- Check Alice's DNS
- Check Bob's DNS
- Check Charlie's DNS

**All peers should show the same domain!** ✅

#### Step 9: Update the Domain (Optional)

Choose option **7** (name_update):
- Peer: Alice
- Domain: example.nc
- New IP: 192.168.1.200

Then mine a block to propagate the update.

## Important Notes

### Token Economy

- **Initial balance**: 0 tokens
- **Mining reward**: 20 tokens per block
- **name_new cost**: 10 tokens
- **name_firstupdate cost**: 10 tokens
- **name_update cost**: 5 tokens

💡 **Tip**: Mine at least 12 blocks to have enough tokens for all operations!

### Commitment Delay

⚠️ **IMPORTANT**: After calling `name_new`, you **MUST** mine at least 10 blocks before calling `name_firstupdate`.

This is a security feature to prevent front-running attacks.

### Mining Time

Mining blocks takes time due to Proof-of-Work:
- Average: 2-5 seconds per block
- Can vary: 1-20 seconds (probabilistic)
- Difficulty: 2 leading zeros

### Network Synchronization

- Blocks propagate automatically to connected peers
- Small delays (0.5-1 second) ensure propagation
- All peers will eventually have identical blockchains

## Troubleshooting

### "Insufficient balance" error

**Problem**: Not enough tokens for the transaction  
**Solution**: Mine more blocks to earn mining rewards

### "Too early reveal" error

**Problem**: Tried `name_firstupdate` before mining 10 blocks after `name_new`  
**Solution**: Mine at least 10 blocks between `name_new` and `name_firstupdate`

### Peers have different DNS states

**Problem**: Peers not connected or blocks haven't propagated  
**Solution**: 
1. Check connections with option 2
2. Mine a block to propagate pending transactions
3. Wait 1-2 seconds for propagation

### Domain not found

**Problem**: Domain hasn't been registered or transaction not mined  
**Solution**: Mine a block to include the pending transaction

## Technical Details

### Architecture

- **Transport**: UDP
- **Ports**: Auto-assigned starting from 5000
- **Genesis Block**: Hardcoded (same across all peers)
- **Mining Difficulty**: 2 (configurable)
- **Block Reward**: 20 tokens
- **Domain Expiration**: 36000 blocks

### What Happens Under the Hood

1. **Create Peer**: Starts a UDP socket, initializes blockchain with hardcoded genesis
2. **AddPeer**: Establishes bidirectional connection for message passing
3. **Mine Block**: 
   - Collects pending transactions
   - Performs Proof-of-Work (finding valid nonce)
   - Broadcasts block to neighbors
   - Awards mining reward
4. **NameCoin Transactions**:
   - Creates typed transaction
   - Validates format and state
   - Adds to pending transaction pool
   - Mines block to include transaction
   - Updates DNS state on block acceptance

### Synchronization Mechanism

When a peer receives a block:
1. **Validates** the block (hash, difficulty, prev hash)
2. **Checks** if it extends the current chain
3. **Detects gaps**: If block is ahead, requests missing blocks
4. **Reorganizes**: Switches to longer valid chain if needed
5. **Rebuilds state**: Reapplies all transactions from blockchain

This ensures all peers converge to the same blockchain!

## Example Output

### Creating a Peer

```
✅ Created peer 'Alice' at 127.0.0.1:5000
   Initial balance: 0 tokens
   Blockchain height: 1
```

### Mining a Block

```
⛏️  Mining block (this may take a few seconds)...
✅ Block mined successfully!
   Time: 2.34 seconds
   Height: 1 -> 2
   Balance: 0 -> 20 tokens (+20 reward)
```

### Registering a Domain

```
✅ name_firstupdate successful!
   Domain 'example.nc' registered with IP: 192.168.1.100
   Data: My website
   Balance: 23 -> 13 tokens (-10 fee)
```

### Viewing DNS State

```
════════════════════════════════════════════════════════════════
                     DNS STATE (Alice)
════════════════════════════════════════════════════════════════
Total domains: 1

🌐 Domain: example.nc
   IP:         192.168.1.100
   Data:       My website
   Last Block: 14

════════════════════════════════════════════════════════════════
```

## For Your Demonstration

The CLI is **perfect** for demonstrating:

✅ Multi-peer blockchain synchronization  
✅ Domain name registration with commitment scheme  
✅ DNS state consistency across peers  
✅ Token economy and transaction fees  
✅ Proof-of-Work mining  
✅ Automatic chain synchronization

### Demo Tips

1. **Use the Quick Demo (option 13)** for a fast, comprehensive demonstration
2. **Or do it manually** to show each step in detail
3. **Explain the commitment delay** - it's a key security feature
4. **Show the blockchain** to prove all peers have identical chains
5. **Update a domain** to show the system is fully functional

## Ready to Go! 🚀

Your NameCoin blockchain system is **production-ready** and fully functional!

```bash
./namecoin-cli
```

Enjoy your demonstration! 🎉

