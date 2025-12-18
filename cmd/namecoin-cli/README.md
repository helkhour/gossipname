# NameCoin Interactive CLI

An interactive command-line interface for demonstrating the NameCoin blockchain system with multiple peers.

## Features

- **Peer Management**: Create multiple peers and connect them
- **Blockchain Operations**: Mine blocks individually or in batches
- **NameCoin Transactions**: Execute name_new, name_firstupdate, and name_update
- **Query Operations**: View blockchain, DNS state, and token balances
- **Quick Demo**: Automated demonstration with 3 peers

## Installation

```bash
cd /home/vboxuser/Desktop/2025-proj-yallaaa-group3
go build -o namecoin-cli ./cmd/namecoin-cli
```

## Usage

```bash
./namecoin-cli
```

## Main Menu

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

## Quick Start Example

### Manual Workflow

1. **Create peers**:
   - Choose option `1` and create "Alice"
   - Choose option `1` again and create "Bob"
   - Choose option `1` again and create "Charlie"

2. **Connect peers**:
   - Choose option `2` and connect Alice -> Bob
   - Choose option `2` and connect Bob -> Charlie
   - Choose option `2` and connect Charlie -> Alice

3. **Mine initial blocks** (for token balance):
   - Choose option `11` (mine multiple blocks)
   - Select "Alice" and mine 12 blocks

4. **Reserve a domain**:
   - Choose option `5` (name_new)
   - Peer: Alice
   - Domain: example.nc
   - Salt: mysecret123

5. **Mine commitment delay**:
   - Choose option `11` and mine 10 blocks with any peer

6. **Register the domain**:
   - Choose option `6` (name_firstupdate)
   - Peer: Alice
   - Domain: example.nc
   - Salt: mysecret123
   - IP: 192.168.1.100
   - Data: My website

7. **Mine to propagate**:
   - Choose option `4` and mine 1 block with any peer

8. **Check DNS on all peers**:
   - Choose option `9` and check Alice's DNS
   - Choose option `9` and check Bob's DNS
   - Choose option `9` and check Charlie's DNS
   - All should show the same domain!

9. **Update the domain** (optional):
   - Choose option `7` (name_update)
   - Peer: Alice
   - Domain: example.nc
   - New IP: 192.168.1.200

### Automated Demo

Simply choose option `13` for a fully automated demonstration that:
- Creates 3 peers (Alice, Bob, Charlie)
- Connects them in a network
- Demonstrates name_new, name_firstupdate, and name_update
- Shows DNS synchronization across all peers

## Important Notes

### Commitment Delay
- After `name_new`, you **must wait 10 blocks** before calling `name_firstupdate`
- Mine at least 10 blocks between these operations
- Otherwise you'll get "Too early reveal" error

### Token Economy
- Each peer starts with 0 tokens
- Mining a block rewards 20 tokens
- name_new costs 10 tokens
- name_firstupdate costs 10 tokens
- name_update costs 5 tokens

### Network Synchronization
- After mining or executing transactions, blocks propagate automatically
- Small delays (0.5-1 second) are added for network propagation
- All connected peers will eventually have identical blockchains

### Genesis Block
- All peers start with the same hardcoded genesis block
- This ensures blockchain consistency across the network

## Example Session Output

```
✅ Created peer 'Alice' at 127.0.0.1:5000
   Initial balance: 0 tokens
   Blockchain height: 1

✅ Connected Alice -> Bob
   Peers can now exchange blocks and transactions!

⛏️  Mining block (this may take a few seconds)...
✅ Block mined successfully!
   Time: 2.34 seconds
   Height: 1 -> 2
   Balance: 0 -> 20 tokens (+20 reward)

✅ name_new successful!
   Domain 'example.nc' reserved with salt 'mysecret123'
   Balance: 20 -> 10 tokens (-10 fee)
```

## Troubleshooting

### "Too early reveal" error
- You tried name_firstupdate before mining 10 blocks after name_new
- Solution: Mine more blocks

### "Insufficient balance" error
- You don't have enough tokens for the transaction
- Solution: Mine more blocks to earn mining rewards (20 tokens per block)

### Peers have different blockchains
- Peers might not be connected properly
- Solution: Use option `2` to connect peers, then mine a few blocks to synchronize

### Domain not found
- The domain hasn't been registered yet, or
- The registration transaction hasn't been mined into a block yet
- Solution: Mine a block to include pending transactions

## Technical Details

- **Transport**: UDP
- **Default ports**: 5000, 5001, 5002, ...
- **Mining difficulty**: 2 (configurable)
- **Block reward**: 20 tokens
- **Domain expiration**: 50 blocks (configurable)

## For Demonstration

This CLI is perfect for demonstrating:
1. ✅ Multi-peer blockchain synchronization
2. ✅ Domain name registration and updates
3. ✅ DNS state consistency across peers
4. ✅ Token economy and transaction fees
5. ✅ Proof-of-Work mining
6. ✅ Network propagation

Enjoy your NameCoin blockchain demonstration! 🚀

