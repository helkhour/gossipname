# `peer/impl` Architecture and Implementation Guide

This document explains how the reference peer implementation in [`peer/impl`](../peer/impl) is structured, how the main algorithms (rumor mongering, anti-entropy, data sharing, search, catalog maintenance, Paxos/TLC consensus) interact, and what to watch for when extending the system.

---

## 1. Node bootstrap, lifecycle, and concurrency model

* **Peer construction:** [`peer/impl/peer.go`](../peer/impl/peer.go) exposes `NewPeer`, which wraps a `peer.Configuration` inside a private `node` struct. The struct embeds the public `peer.Peer` interface so the rest of the code always operates through `*node` receivers.
* **Start-up path:** `(*node).Start` (see [`service.go`](../peer/impl/service.go)) is the sole entry point that validates the configuration, ensures a self-route is present, registers callbacks exactly once (`sync.Once`), and spawns the background goroutines:
  * `recvLoop` continuously receives packets and either processes them locally (if the destination matches the node address) or forwards them hop-by-hop using the routing table.
  * `antiEntropyLoop` periodically pushes a snapshot `StatusMessage` to a random neighbor when `AntiEntropyInterval > 0`.
  * `sendHeartbeatOnce` and `heartbeatLoop` seed and maintain periodic rumor broadcasts of `EmptyMessage` heartbeats when `HeartbeatInterval > 0`.
* **Shutdown path:** `(*node).Stop` flips the shared run-state, closes the stop channel to halt all goroutines, and waits on the per-peer `done` channel so that `recvLoop` can finish cleanly before deleting registry entries.
* **Concurrency primitives:** `state.go` keeps lazily initialized `sync.Map` registries (routing, sequence counters, rumor stores, waiter maps, consensus state, TLC state, etc.) keyed by `*node`. All shared state is hidden behind accessor helpers (`getRouteState`, `getSeqState`, `getStatusState`, …) that provide the correct locking discipline.

The lifecycle code is purposefully defensive: nothing proceeds until the configuration is valid, nil checks are pervasive, and goroutines exit when the stop channel closes. This structure is the backbone for all higher-level features.

---

## 2. Transport, message registry, and callback wiring

* `registerCallbacks` in [`callbacks.go`](../peer/impl/callbacks.go) is invoked exactly once per peer. It registers all protocol message types with the shared `MessageRegistry` so that incoming packets are dispatched to the correct handler.
* The `transport.Socket` supplied in the configuration handles physical sends/receives. All transport packets are created through helpers such as `transport.NewHeader` with `Source`, `RelayedBy`, and `Destination` filled per spec. The `recvLoop` always validates that both the header and payload are non-nil before further processing.
* Logging and timeouts live in [`logging.go`](../peer/impl/logging.go) and provide shared constants (`recvTimeout`, `sendTimeout`) plus a zero-cost logger when `GLOG=no` is present in the environment.

When introducing a new protocol message type you *must* register its handler in `registerCallbacks` before it can be decoded or sent via `MessageRegistry.MarshalMessage`.

---

## 3. Gossip messaging primitives (unicast, broadcast, rumor storage)

[`messaging.go`](../peer/impl/messaging.go) houses the APIs required by the `peer.Messaging` interface:

* **Unicast:** Validates local/destination addresses, consults the routing table for the next hop, and forwards a marshalled transport packet. Any missing route or socket results in an `xerrors.Errorf` for easy diagnostics.
* **Broadcast:** Implements rumor mongering. Each broadcast increments the per-origin sequence, updates the local status view, persists the `transport.Message` inside the rumor store, and wraps it in a `types.RumorsMessage`. The rumor is sent to one random neighbor, and a goroutine is spawned to manage ACK-driven retries.
* **Local delivery:** Every broadcast also replays the embedded message locally by fabricating a loopback packet (`Source == RelayedBy == Destination == my address`) so that higher-level handlers run even if the rumor never leaves the node.

The gossip machinery is tightly coupled with the ack/retry subsystem (see Section 4) and the status anti-entropy logic (Section 5) so that rumor dissemination remains reliable even under packet loss.

---

## 4. Rumor handlers, ACK management, and status reconciliation

[`handlers.go`](../peer/impl/handlers.go) receives typed messages, while the heavy lifting resides in [`handlers_helper.go`](../peer/impl/handlers_helper.go):

* **Rumor ingestion:** `execRumorsMessage` deserializes the outer rumor envelope, feeds it to `processRumors`, and sends ACKs back to the rumor source (containing the node's current `StatusMessage`). For each new rumor, the routing entry for the origin is refreshed, the embedded message is processed locally, and the rumor store is updated. If at least one rumor was in-order, the bundle is forwarded to a random neighbor (excluding the upstream sender) to continue mongering.
* **ACK waiters:** `state.go` maintains per-packet `ackWait` structures. `sendRumorPacket` registers a waiter before sending. `manageRumorAckAndRetries` waits either for an ACK or for a timeout, then randomly selects another neighbor to retry until an ACK is observed or no neighbors remain.
* **Status comparison:** `execStatusMessage` extracts a `types.StatusMessage` and hands it to `processStatusFrom`, which compares local vs remote sequence numbers to classify whether we are ahead, behind, or equal. Depending on the case it will send a full status snapshot, push missing rumors (by replaying stored messages from the rumor store), or trigger `maybeContinueMongering` with probability `ContinueMongering`.
* **Routing updates:** All handlers call `updateRoutingFromHeader` to learn new next hops whenever they see a message pass through, ensuring the routing table remains fresh without a dedicated control plane.

Together these functions implement the classic Scamp-style push-pull gossip with anti-entropy, while guaranteeing delivery through per-message ACKs and randomized retries.

---

## 5. Periodic maintenance loops

[`periodic.go`](../peer/impl/periodic.go) collects background tasks:

* `antiEntropyLoop` sends a `StatusMessage` snapshot to a random neighbor every `AntiEntropyInterval` to repair divergences caused by packet loss or restarts.
* `sendHeartbeatOnce` and `heartbeatLoop` craft empty rumors (wrapping `types.EmptyMessage`) and feed them through the broadcast pipeline. This keeps routing entries alive and exercises the rumor/ACK logic even when there is no user traffic.
* `buildStatusSnapshot` always returns a copy to avoid exposing internal maps to callers.
* `sendStatusTo` serializes and directly sends a `StatusMessage` to a specific neighbor without routing.

When adding a new periodic task, follow the same pattern: take a `stop <-chan struct{}` argument, build a ticker, check the stop channel on each iteration, and record the goroutine in `Start` so it stops cleanly.

---

## 6. State registries and helper structures

`state.go` is the central clearinghouse for all mutable peer state:

* **Routing table (`routeState`):** Stores origin → next-hop mappings with a `sync.RWMutex`. Helpers `AddPeer`, `SetRoutingEntry`, and `GetRoutingTable` (see [`routing.go`](../peer/impl/routing.go)) rely on these maps.
* **Sequence/state tracking:** Each origin has a `StatusMessage` entry (origin → highest sequence). `nextSequence` and `updateStatus` maintain this log to ensure only in-order rumors are processed.
* **Rumor store:** Keeps `transport.Message` copies per origin/sequence so missing rumors can be re-sent during status reconciliation.
* **Waiters:** `ackState`, `dataState`, and `searchState` hold cancellable waiters per packet/request ID, with helper functions to register, notify, or abort waits. All waiters use buffered channels so slow consumers do not block network IO.
* **Catalog and dedup sets:** `catalogState` maps content keys to peer sets. Separate dedup maps (`drqSeen`, `srqSeen`) prevent redundant forwarding of data/search requests.
* **Consensus/TLC:** `consensusState` tracks Paxos phase variables (current step, max promised ID, highest accepted value, promise bookkeeping, accept counts). `tlcState` counts how many `TLCMessage`s have been seen per step so the blockchain can advance.

When adding new shared state, mirror the existing pattern: create a `sync.Map` in the file scope, a typed struct with a mutex, and `getXState` helpers that lazily initialize per-node instances.

---

## 7. Data sharing primitives (upload, download, catalog, naming)

* **Upload pipeline (`datasharing_upload.go`):** Reads up to 2 MiB from an `io.Reader`, splits the data into fixed-size chunks (`conf.ChunkSize`), stores each chunk keyed by its SHA-256 hash in the blob store, builds a metafile that lists chunk hashes separated by `peer.MetafileSep`, stores that metafile under its own hash, and returns the metafile hash (`metahash`).
* **Download pipeline (`datasharing_download.go`):** Retrieves the metafile (local-first, else via `DataRequestMessage` to a peer selected from the catalog). It splits the metafile, loads each chunk with integrity verification, and concatenates the chunks into the full file. Catalog entries are pruned when a peer misbehaves (empty/tampered chunk).
* **Catalog maintenance (`catalog.go`):** Maintains a `peer.Catalog` mapping content keys to peer addresses. Peers are added when search replies arrive or when downloads succeed; peers can be randomly selected for future fetches.
* **Naming/tagging (`datasharing_naming.go`):** `Tag` stores a filename → metahash binding locally if the deployment is single-node, otherwise it runs a Paxos round via `runTagConsensus`. `Resolve` simply looks up names in the naming store. All consensus outcomes eventually materialize as blockchain blocks (Section 9), so the naming store converges as TLC finalizes steps.

Together these features implement a content-addressable data plane that is resilient to Byzantine peers (thanks to hash validation) and self-healing (catalog pruning + deduplicated request handling).

---

## 8. Search (random walks + expanding ring)

[`datasharing_search.go`](../peer/impl/datasharing_search.go) handles both `SearchAll` and `SearchFirst`:

* **SearchAll:** Generates a single `RequestID`, registers a waiter, and splits the provided budget across all direct neighbors. Each neighbor receives a `SearchRequestMessage` with the shared `RequestID`, and the node waits for `SearchReplyMessage`s until the timeout elapses. Local matches with available metafiles are merged into the final (deduplicated, sorted) result list.
* **SearchFirst:** Implements the expanding-ring algorithm defined by `peer.ExpandingRing`: starting from `Initial` budget, it performs up to `Retry` waves, each time multiplying the budget by `Factor` until either a full match is found (all chunks present at some responder) or retries are exhausted.
* **Forwarding logic:** Incoming search requests trigger local matching (`searchLocalMatches`) and immediate replies back to the origin. Remaining budget is decremented by one (the hop cost) and evenly redistributed across neighbors except the upstream node.
* **Stateful deduplication:** The dedup maps in `state.go` drop repeated search/data requests, preventing loops and storms.

When adding a new search strategy, reuse the helper functions to enumerate neighbors and to send marshalled requests through the message registry.

---

## 9. Paxos + TLC consensus and blockchain persistence

Files [`datasharing_naming.go`](../peer/impl/datasharing_naming.go), [`handlers.go`](../peer/impl/handlers.go), and [`consensus_utils.go`](../peer/impl/consensus_utils.go) collectively implement the consensus pipeline used by `Tag`:

1. **Proposer phase:** `runTagConsensus` picks an initial Paxos ID (equal to `conf.PaxosID`) and repeatedly calls `proposeTagValue`. `startPromiseRound` records the candidate value, then a `PaxosPrepareMessage` rumor is broadcast.
2. **Acceptor phase:** `execPaxosPrepareMessage` enforces the monotonic promise rule (`recordPrepare`), replying with `PaxosPromiseMessage`s carrying any previously accepted value.
3. **Phase 2:** Upon gathering a quorum of promises (`recordPromiseAndCheck`), the proposer broadcasts `PaxosProposeMessage`s. Acceptors run `recordPropose` to ensure the ID matches the highest promise and emit `PaxosAcceptMessage`s.
4. **TLC finalization:** Once the proposer observes a quorum of accepts (`execPaxosAcceptMessage`), `onConsensusForStep` constructs a blockchain block and broadcasts a `TLCMessage`. The TLC quorum ensures all peers store the block, update the naming store, and advance the logical clock exactly once per step, even if they missed the earlier phases.
5. **Catch-up:** `execTLCMessage` and `tryAdvanceClock` process TLC quorums to persist blocks, update the naming store, and broadcast any missing TLCs before incrementing the step counter.

The blockchain store is append-only and indexed by `storage.LastBlockKey`; blocks are identified by the SHA-256 hash of `(index, filename, metahash, prevHash)` to guard against tampering. Developers adding new consensus consumers should reuse `computeQuorum`, `buildBlock`, and `tryAdvanceClock` instead of duplicating logic.

---

## 10. Developer guide: extending `peer/impl`

Use the following checklist when introducing new behavior:

1. **Message types:**
   * Define the message struct under the project's `types` package (outside of this folder) and register its callback in `registerCallbacks`.
   * Implement the handler in `handlers.go` and keep it minimal; any complex protocol logic belongs in `handlers_helper.go` (or a new helper file) to keep handlers readable.
2. **Shared state:**
   * Add a new `sync.Map` at the top of `state.go` along with typed state structs and `getXState` helpers.
   * Expose helper functions that encapsulate locking to avoid copy/paste locking bugs.
3. **Background goroutines:**
   * Launch them inside `Start`, guard them with the shared stop channel, and use `peerStops/peerDones` to ensure deterministic shutdowns.
4. **Networking:**
   * Always marshal via `MessageRegistry` and wrap payloads in a `transport.Packet` constructed with `transport.NewHeader` so IDs and timestamps are set consistently.
   * For gossip-based dissemination, reuse `broadcastRumor`, `sendPrivate`, or `n.Unicast` instead of rolling bespoke logic.
5. **Storage interactions:**
   * Prefer the `Storage` abstraction to keep the implementation testable. For naming/data blobs/blockchain stores, favor read-modify-write helpers such as `persistSearchResults`, `storeBlock`, and `ensureNamingStoreReady`.
6. **Testing hooks:**
   * If you add new waiters, give them buffered channels and explicit cancellation helpers; tests rely on deterministic cleanup triggered by `Stop`.
   * Reuse the dedup patterns (`markDRQIfNew`, `markSRQIfNew`) when creating new flooding protocols to prevent message storms.

Following these conventions keeps the implementation coherent: handlers stay lightweight, helpers encapsulate protocol invariants, and global state remains easy to audit.
