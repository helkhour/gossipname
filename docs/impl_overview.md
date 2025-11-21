# Implementation Overview  
This document summarizes the architecture and internal design of the peer implementation developed in the individual part of the project. 
---

# Concise Overview

This section gives a compact description of the implemented functionality.

---

## 1. Node Lifecycle & Concurrency Model
A peer is encapsulated in a private `node` structure embedding its configuration. Startup validates parameters, installs a self-route, registers message callbacks exactly once, and launches:

- a packet receive & forwarding loop  
- an anti-entropy loop  
- a heartbeat loop  

Shutdown flips a shared run-state, closes the stop channel, and waits for goroutines to exit deterministically.

State (routing, sequences, rumor store, catalog, waiters, consensus state, TLC counters) is stored in per-node registries accessed through `getXState` helpers.  
Cited file: state.go 

---

## 2. Messaging & Gossip
`Unicast` uses next-hop forwarding determined by the routing table.  
`Broadcast` implements rumor mongering:

- increments sequence numbers  
- stores rumors  
- sends rumors to random neighbors  
- installs ACK waiters  
- retries on timeout  
- processes messages locally  

Cited file: messaging.go :contentReference[oaicite:1]{index=1}

---

## 3. Rumor Handling, ACKs & Anti-Entropy
Rumor processing:

- rejects out-of-order rumors  
- refreshes routing entries  
- stores embedded messages  
- forwards rumors to random neighbors  
- responds with ACKs containing status  

Status reconciliation (push/pull anti-entropy) repairs divergence and supports probabilistic continuation.  
Cited file: handlers_helper.go :contentReference[oaicite:2]{index=2}

---

## 4. Routing
Routing is learned opportunistically from gossip: for each rumor, the sender becomes the next-hop to the rumor origin.  
Used for unicast only.  
Cited file: routing.go :contentReference[oaicite:3]{index=3}

---

## 5. Periodic Maintenance
- Anti-entropy: periodic direct `StatusMessage` to a random neighbor  
- Heartbeats: empty message rumors ensure liveness  
Cited file: periodic.go :contentReference[oaicite:4]{index=4}

---

## 6. Data Upload & Download
Upload:

1. Chunk data  
2. Hash chunks (SHA-256)  
3. Store chunks  
4. Build metafile  
5. Hash metafile and return metahash  

Download:

1. Retrieve metafile (local or remote)  
2. Validate integrity  
3. Fetch chunks, pruning misbehaving peers  
4. Reassemble file  

Cited files: datasharing_upload.go, datasharing_download.go  
:contentReference[oaicite:5]{index=5}

---

## 7. Catalog
The catalog maps content-hashes to peers who store them. Updated by:

- search replies  
- successful downloads  
- removing peers when they return bad data  

Cited file: catalog.go :contentReference[oaicite:6]{index=6}

---

## 8. Search
A node:

- responds immediately with local results  
- deduplicates repeated requests  
- decrements budget  
- splits remaining budget across neighbors  
- forwards requests  

`SearchAll` collects all results.  
`SearchFirst` performs expanding-ring search until a full match is found.  
Cited file: datasharing_search.go :contentReference[oaicite:7]{index=7}

---

## 9. Naming, Paxos, TLC & Blockchain
`Tag(name, metahash)`:

- Local write if only one node  
- Else full Paxos round:
  - Prepare  
  - Promise aggregation  
  - Propose  
  - Accept  
  - TLC broadcast  

TLC ensures total order, drives blockchain updates, and updates the naming store.

Cited files:  
- datasharing_naming.go :contentReference[oaicite:8]{index=8}  
- consensus_utils.go :contentReference[oaicite:9]{index=9}

---

## 10. Extensibility
When extending:

- Add message types  
- Register callbacks  
- Create new state registries via `state.go`  
- Use helper files for heavy logic  
- Use waiters for async/multi-response protocols  

---

# Full Architecture & Detailed Implementation

This section provides an in-depth, comprehensive description suitable for a technical report or academic deliverable.

---

# 1. Overview
The system integrates:

- Gossip communication  
- Reliable rumor dissemination (ACK + retry)  
- Anti-entropy and routing  
- Data sharing & content-addressable storage  
- Distributed search (random-walk + expanding ring)  
- Catalog for locating chunks  
- Paxos consensus for naming  
- TLC for total-order broadcast  
- Blockchain for persistent, globally consistent updates  

All subsystems are modular yet tightly coupled through shared state registries.

---

# 2. Node Lifecycle & Concurrency

## 2.1 Structure
A peer is represented by the `node` struct which holds:

- Configuration (socket, message registry, storage, timing parameters)  
- Access to global state registries (routing, sequences, rumor store, etc.)  
- Helper methods for each subsystem  

## 2.2 Startup
`Start()` performs:

1. Configuration validation  
2. Self-route installation  
3. One-time callback installation  
4. Goroutine launch:
   - receive loop  
   - anti-entropy  
   - heartbeat  

The receive loop routes packets:

- If destination matches local address → handler  
- Else routed hop-by-hop via routing table  

## 2.3 Shutdown
- Flip run-state  
- Close stop channel  
- Wait for goroutines  
- Clean global registries  

This ensures deterministic teardown — critical for tests.

Cited file: state.go 

---

# 3. Gossip Messaging Layer

## 3.1 Unicast
- Check next-hop route  
- Create transport packet  
- Send directly  

Errors surface if routes are missing or sockets unavailable.

## 3.2 Broadcast
The core gossip pipeline:

1. Increment local sequence  
2. Store rumor  
3. Wrap in `RumorsMessage`  
4. Send to random neighbor  
5. Register ACK waiter  
6. Retry on timeout  
7. Deliver embedded message locally  

Cited file: messaging.go :contentReference[oaicite:11]{index=11}

---

# 4. Rumor Handling, ACK Subsystem & Anti-Entropy

## 4.1 Rumor Processing
- Only in-order rumors accepted  
- Routing table updated using relayed-by address  
- Embedded messages processed locally  
- Rumor stored for catch-up  

## 4.2 ACKs & Retries
ACK Waiter channels guarantee reliable delivery:

- ACK or timeout  
- Retry through different neighbor  
- Stop when ACK observed or neighbors exhausted  

## 4.3 Status Reconciliation
Status comparison classifies:

- "We ahead"  
- "They ahead"  
- "Both ahead"  
- "Equal"  

Each case triggers:

- Pushing missing rumors  
- Sending full status  
- Continuation mongering (probabilistic)  

## 4.4 Anti-Entropy Loop
Independent periodic push repair mechanism.  
Cited file: handlers_helper.go :contentReference[oaicite:12]{index=12}  
Cited file: periodic.go :contentReference[oaicite:13]{index=13}

---

# 5. Routing Subsystem

Routing is learned opportunistically:

- Every rumor reveals a next-hop for its origin  
- Direct neighbors map to themselves  
- Hop-by-hop routing used only for unicast  
- Anti-entropy, missing rumor recovery, and search use direct sends  

Cited file: routing.go :contentReference[oaicite:14]{index=14}

---

# 6. Periodic Tasks

## 6.1 Anti-Entropy
- Direct `StatusMessage`  
- Random neighbor  
- Repairs lost messages  

## 6.2 Heartbeats
- Empty-message rumors  
- Refresh routing and exercise gossip layer  

Cited file: periodic.go :contentReference[oaicite:15]{index=15}

---

# 7. Storage & Data Sharing

## 7.1 Chunking & Upload
Upload:

1. Read data  
2. Split into fixed chunks  
3. Hash each chunk  
4. Store chunk  
5. Build metafile (list of chunk hashes)  
6. Hash metafile  
7. Return metahash  

Cited file: datasharing_upload.go (original first batch)

## 7.2 Download & Integrity Checks
Download:

- Load metafile locally or via catalog  
- Validate hash integrity  
- Retrieve chunks with integrity checks  
- Remove peers from catalog on malformed replies  
- Reassemble original data  

Cited file: datasharing_download.go :contentReference[oaicite:16]{index=16}

---

# 8. Catalog Maintenance

Catalog structure:
key (hash) → {peer1, peer2, ...}

Updated when:

- Receiving valid search replies  
- Successful downloads  
- Removing misbehaving peers  

Used as peer selector in download.

Cited file: catalog.go :contentReference[oaicite:17]{index=17}

---

# 9. Distributed Search

## 9.1 Local Matching
A file is returned if:

- Name matches regex  
- Metafile exists locally  
- Chunk presence vector is built  

## 9.2 Budget-Based Forwarding
Search packet contains:

- Pattern  
- Budget  
- Request ID  

Processing:

1. Reply with local matches  
2. Deduplicate request  
3. Decrement budget  
4. Split budget fairly across neighbors  
5. Forward  

## 9.3 SearchAll
Collect all responses until timeout.

## 9.4 SearchFirst
Expanding-ring search:

- Start with small budget  
- Multiply by `Factor`  
- Stop when complete file is found  

Cited file: datasharing_search.go :contentReference[oaicite:18]{index=18}

---

# 10. Naming, Paxos Consensus & TLC Total Order

## 10.1 Tag
If single peer → local write.  
Else → full Paxos instance.

## 10.2 Paxos Implementation
- Prepare  
- Promise (possibly carrying accepted value)  
- Propose  
- Accept  
- Quorum detection  
- Trigger TLC  

All state tracked in `consensusState`.  
Cited file: datasharing_naming.go :contentReference[oaicite:19]{index=19}

## 10.3 TLC & Blockchain Finalization
After quorum of accepts:

1. Build block  
2. Broadcast TLC  
3. Count TLCs for step  
4. On quorum:
   - Store block  
   - Update naming store  
   - Advance clock  
   - Broadcast TLC if missing  
   - Reset acceptor state  

Cited file: consensus_utils.go :contentReference[oaicite:20]{index=20}

---

# 11. Global State Management

Every subsystem has its own registry:

- Routing table  
- Sequence counters  
- Rumor store  
- ACK/data/search waiters  
- Catalog  
- Dedup caches  
- Paxos state  
- TLC state  

All accessed through lazy getters and protected by mutexes.

---

# 12. Extensibility Guidelines

To add new protocol or functionality:

1. Add message type in `types`  
2. Register in `callbacks.go`  
3. Write handler in `handlers.go`  
4. Put logic into helper files  
5. Use new waiters for multi-response interactions  
6. Create state registry following `state.go` pattern  
7. Use MessageRegistry for all marshaling  
8. Use transport.Packet helpers consistently  

---

# End of Document

