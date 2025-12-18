# Manual Testing Guide: 10-Peer NameCoin Network

This guide provides step-by-step commands to test domain registration with 10 peers.

## Step 1: Start the CLI

```bash
./namecoin-cli
```

## Step 2: Create 10 Peers

In the CLI, select option `1` (Create a new peer) and create peers with these names and addresses:

```
Peer 1: Name="Peer1", Address="127.0.0.1:5000"
Peer 2: Name="Peer2", Address="127.0.0.1:5001"
Peer 3: Name="Peer3", Address="127.0.0.1:5002"
Peer 4: Name="Peer4", Address="127.0.0.1:5003"
Peer 5: Name="Peer5", Address="127.0.0.1:5004"
Peer 6: Name="Peer6", Address="127.0.0.1:5005"
Peer 7: Name="Peer7", Address="127.0.0.1:5006"
Peer 8: Name="Peer8", Address="127.0.0.1:5007"
Peer 9: Name="Peer9", Address="127.0.0.1:5008"
Peer 10: Name="Peer10", Address="127.0.0.1:5009"
```

**Commands:**
- Select `1` (Create a new peer)
- Enter name: `Peer1`
- Enter address: `127.0.0.1:5000`
- Repeat for all 10 peers

## Step 3: Connect Peers in Ring Topology

Select option `2` (Connect peers) and connect each peer to the next one:

**Commands:**
- Select `2` (Connect peers)
- Select peer: `Peer1`
- Enter peer address to connect: `127.0.0.1:5001`
- Select `2` (Connect peers)
- Select peer: `Peer2`
- Enter peer address to connect: `127.0.0.1:5002`
- Continue for all peers...
- For Peer10, connect to: `127.0.0.1:5000` (back to Peer1 to complete the ring)

**Full ring connections:**
- Peer1 → Peer2
- Peer2 → Peer3
- Peer3 → Peer4
- Peer4 → Peer5
- Peer5 → Peer6
- Peer6 → Peer7
- Peer7 → Peer8
- Peer8 → Peer9
- Peer9 → Peer10
- Peer10 → Peer1

## Step 4: Mine Initial Blocks for Balances

Each peer needs tokens to pay transaction fees. Mine some blocks to give them balances.

**Option A: Manual Mining (if you have mining commands)**
- Select mining option for each peer
- Mine 2-3 blocks per peer to get enough tokens

**Option B: Wait for Automatic Mining**
- The automatic mining loop will mine blocks when transactions are pending
- Wait a few minutes for blocks to be mined

**Check balances:**
- Select `9` (Show token balance)
- Verify each peer has at least 10-20 tokens

## Step 5: Register Domain (name_new)

Select a peer (e.g., Peer1) to register a domain:

**Commands:**
- Select `4` (name_new - Reserve domain)
- Select peer: `Peer1`
- Enter domain: `mydomain.nc`
- Enter salt: `mysecret123`
- Wait for transaction to be broadcast and mined (automatic mining will pick it up)

**Verify:**
- Select `7` (Show blockchain) to see the transaction in a block
- Select `9` (Show token balance) to verify fee was charged

## Step 6: Wait for Commitment Delay

The commitment delay is 10 blocks. Wait for 10 blocks to be mined after the `name_new` transaction.

**Check blockchain:**
- Select `7` (Show blockchain)
- Count blocks after the one containing `name_new`
- Wait until at least 10 more blocks have been mined

**Note:** With automatic mining, this may take some time. The mining loop runs every 5 seconds and only mines when there are pending transactions.

## Step 7: Complete Registration (name_firstupdate)

After 10 blocks have passed since `name_new`:

**Commands:**
- Select `5` (name_firstupdate - Register domain)
- Select peer: `Peer1`
- Enter domain: `mydomain.nc`
- Enter salt: `mysecret123` (same as in name_new)
- Enter IP: `192.168.1.100`
- Enter data: `My website`
- Wait for transaction to be mined

**Verify:**
- Select `8` (Show DNS state) for Peer1
- You should see `mydomain.nc` with IP `192.168.1.100`
- Select `10` (Resolve domain to IP) to test resolution

## Step 8: Update Domain (name_update)

Update the domain to a new IP:

**Commands:**
- Select `6` (name_update - Update domain)
- Select peer: `Peer1`
- Enter domain: `mydomain.nc`
- Enter new IP: `192.168.1.200`
- Enter new data: `Updated website`
- Wait for transaction to be mined

**Verify:**
- Select `8` (Show DNS state) for Peer1
- The IP should now be `192.168.1.200`
- Select `10` (Resolve domain to IP) to verify the update

## Step 9: Verify Across All Peers

Check that all peers see the domain:

**Commands:**
- For each peer (Peer1 through Peer10):
  - Select `8` (Show DNS state)
  - Select the peer
  - Verify `mydomain.nc` appears with the correct IP
  - Select `10` (Resolve domain to IP)
  - Enter domain: `mydomain.nc`
  - Verify it resolves correctly

## Troubleshooting

### "Insufficient balance" error
- Mine more blocks to get tokens
- Check balance with option `9`

### "Too early reveal" error
- Wait for more blocks to be mined
- The commitment delay requires 10 blocks after `name_new`

### "Domain does not exist" error
- Make sure `name_firstupdate` was successful
- Wait for the transaction to be mined
- Check blockchain with option `7`

### Domain not visible on other peers
- Wait for blocks to propagate
- Automatic mining may take time
- Check that peers are connected (option `3`)

## Tips

1. **Use option `3` (List all peers)** to verify all peers are created and connected
2. **Use option `7` (Show blockchain)** frequently to track block mining progress
3. **Use option `9` (Show token balance)** to ensure peers have enough tokens
4. **Be patient** - automatic mining runs every 5 seconds and only when transactions are pending
5. **Check DNS state** on multiple peers to verify propagation


