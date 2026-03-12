package transactions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"go.dedis.ch/cs438/peer/impl/blockchain"
	"go.dedis.ch/cs438/registry"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/types"
	"golang.org/x/xerrors"
)

// Config bundles the external dependencies the transaction manager needs.
type Config struct {
	Registry   registry.Registry
	Broadcast  func(transport.Message) error
	Address    func() string
	Blockchain func() *blockchain.Blockchain
	Logger     zerolog.Logger
}

// Manager owns transaction-specific state (pending txs and NameCoin state) and
// provides helpers used by the peer implementation.
type Manager struct {
	cfg       Config
	pending   *PendingTxState
	nameState *NameCoinState
}

func NewManager(cfg Config) *Manager {
	m := &Manager{
		cfg:       cfg,
		pending:   &PendingTxState{},
		nameState: newNameCoinState(),
	}

	// Ensure required dependencies have safe defaults
	if m.cfg.Broadcast == nil {
		m.cfg.Broadcast = func(transport.Message) error { return nil }
	}
	if m.cfg.Address == nil {
		m.cfg.Address = func() string { return "" }
	}
	if m.cfg.Blockchain == nil {
		m.cfg.Blockchain = func() *blockchain.Blockchain { return nil }
	}
	return m
}

// PendingTxState stores transactions waiting to be mined.
type PendingTxState struct {
	mu  sync.Mutex
	txs []*types.Transaction
}

// Add appends a transaction to the pending queue.
func (ps *PendingTxState) Add(tx *types.Transaction) {
	ps.add(tx)
}

func (ps *PendingTxState) add(tx *types.Transaction) {
	if tx == nil {
		return
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()

	copyTx := *tx
	ps.txs = append(ps.txs, &copyTx)
}

func (ps *PendingTxState) drain() []*types.Transaction {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	if len(ps.txs) == 0 {
		return nil
	}
	txs := make([]*types.Transaction, len(ps.txs))
	copy(txs, ps.txs)
	ps.txs = nil
	return txs
}

// Namecoin state -------------------------------------------------------------

type nameCommitEntry struct {
	FromOwner    string
	NameHash     []byte
	Fee          uint64
	CommitHeight uint64
	Signature    []byte
}

type domainEntry struct {
	Domain           string
	Owner            string
	Value            string
	NameHash         []byte
	RegisteredHeight uint64
	ExpireHeight     uint64
}

type NameCoinState struct {
	mu sync.RWMutex

	commitments map[string]*nameCommitEntry
	domains     map[string]*domainEntry
}

func newNameCoinState() *NameCoinState {
	return &NameCoinState{
		commitments: make(map[string]*nameCommitEntry),
		domains:     make(map[string]*domainEntry),
	}
}

// Reset clears all NameCoin state (used when rebuilding from the blockchain).
func (ns *NameCoinState) Reset() {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	ns.commitments = make(map[string]*nameCommitEntry)
	ns.domains = make(map[string]*domainEntry)
}

// Accessors for the peer layer ------------------------------------------------

func (m *Manager) PendingTxState() *PendingTxState {
	return m.pending
}

func (m *Manager) NameCoinState() *NameCoinState {
	return m.nameState
}

func (m *Manager) ResetNameCoinState() {
	m.nameState.Reset()
}

// Stateless transaction constructors -----------------------------------------

func NewNameNewTx(from string, nameHash []byte, fee uint64, signature []byte) *types.Transaction {
	return &types.Transaction{
		Type:      types.TxNameNew,
		FromOwner: from,
		NameHash:  nameHash,
		Fee:       fee,
		Signature: signature,
	}
}

func NewNameFirstUpdateTx(from string, domain string, salt []byte, value string, fee uint64, sign []byte) *types.Transaction {
	nameHash := types.ComputeTxNameHash(domain, salt)
	return &types.Transaction{
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		FromOwner:  from,
		DomainName: domain,
		Salt:       salt,
		Value:      value,
		Fee:        fee,
		Signature:  sign,
	}
}

func NewNameUpdateTx(from string, domain string, value string, fee uint64, signature []byte) *types.Transaction {
	return &types.Transaction{
		Type:       types.TxNameUpdate,
		FromOwner:  from,
		DomainName: domain,
		Value:      value,
		Fee:        fee,
		Signature:  signature,
	}
}

// Core transaction helpers ---------------------------------------------------

func (m *Manager) GetTxType(tx *types.Transaction) types.TxType {
	if tx == nil {
		return types.TxType(255)
	}
	return tx.Type
}

func (m *Manager) GetTxOwner(tx *types.Transaction) string {
	if tx == nil {
		return ""
	}
	return tx.FromOwner
}

func (m *Manager) String(tx *types.Transaction) string {
	if tx == nil {
		return "nil-tx"
	}
	switch tx.Type {
	case types.TxNameNew:
		return "name_new"
	case types.TxNameFirstUpdate:
		return "name_firstupdate"
	case types.TxNameUpdate:
		return "name_update"
	default:
		return fmt.Sprintf("UnknownTxType(%d)", tx.Type)
	}
}

func (m *Manager) ValidateStateTx(tx *types.Transaction, currHeight uint64) error {
	if tx == nil {
		return xerrors.Errorf("nil transaction")
	}

	switch tx.Type {
	case types.TxNameNew:
		return m.validateStateNameNewTx(tx)
	case types.TxNameFirstUpdate:
		return m.validateStateNameFirstUpdateTx(tx, currHeight)
	case types.TxNameUpdate:
		return m.validateStateNameUpdateTx(tx, currHeight)
	default:
		return xerrors.Errorf("unknown transaction type %d", tx.Type)
	}
}

func (m *Manager) ProcessNameNewEntry(tx *types.Transaction, commitHeight uint64) error {
	if tx == nil {
		return xerrors.Errorf("nil transaction")
	}

	if err := tx.ValidateFormatTx(); err != nil {
		return xerrors.Errorf("tx format error: %w", err)
	}
	if err := m.ValidateStateTx(tx, commitHeight); err != nil {
		return xerrors.Errorf("tx state error: %w", err)
	}

	return m.setNameNewEntry(tx, commitHeight)
}

func (m *Manager) ProcessNameFirstUpdatate(tx *types.Transaction, registerHeight uint64) error {
	if tx == nil {
		return xerrors.Errorf("nil transaction")
	}

	if err := tx.ValidateFormatTx(); err != nil {
		return xerrors.Errorf("tx format error: %w", err)
	}

	if err := m.ValidateStateTx(tx, registerHeight); err != nil {
		return xerrors.Errorf("tx state error: %w", err)
	}

	if err := m.setNameFirstUpdateEntry(tx, registerHeight); err != nil {
		return xerrors.Errorf("Error updating domain: %w", err)
	}

	m.deleteCommitEntry(tx.NameHash)
	return nil
}

func (m *Manager) ProcessNameUpdate(tx *types.Transaction) error {
	if tx == nil {
		return xerrors.Errorf("nil transaction")
	}

	if err := tx.ValidateFormatTx(); err != nil {
		return xerrors.Errorf("tx format error:")
	}

	if err := m.ValidateStateTx(tx, m.currentHeight()); err != nil {
		return xerrors.Errorf("tx state error: %w", err)
	}

	m.updateDomain(tx.DomainName, tx.Value, m.currentHeight())
	return nil
}

func (m *Manager) ApplyTx(tx *types.Transaction) error {
	if tx == nil {
		return xerrors.Errorf("nil transaction")
	}

	switch tx.Type {
	case types.TxNameNew:
		if err := m.ProcessNameNewEntry(tx, m.currentHeight()); err != nil {
			return xerrors.Errorf("error processing tx name_new: %w", err)
		}
	case types.TxNameFirstUpdate:
		if err := m.ProcessNameFirstUpdatate(tx, m.currentHeight()); err != nil {
			return xerrors.Errorf("error processing tx name_firstupdate: %w", err)
		}
	case types.TxNameUpdate:
		if err := m.ProcessNameUpdate(tx); err != nil {
			return xerrors.Errorf("error process tx name_update: %w", err)
		}
	default:
		return xerrors.Errorf("Unknown type: %w", tx.Type)
	}
	return nil
}

// User-facing helpers --------------------------------------------------------

func (m *Manager) RegisterDomain(name string, fee uint64) error {
	addr := m.cfg.Address()

	salt := make([]byte, 10)
	for i := range 10 {
		salt[i] = byte(rand.IntN(100))
	}

	nameHash := types.ComputeTxNameHash(name, salt)
	signature := m.Sign(addr)

	txNameNew := NewNameNewTx(addr, nameHash, fee, signature)
	if err := txNameNew.ValidateFormatTx(); err != nil {
		return xerrors.Errorf("tx format error: %w", err)
	}

	txMsg := &types.TxMsg{Tx: *txNameNew}
	transportMsg, err := m.cfg.Registry.MarshalMessage(txMsg)
	if err != nil {
		return xerrors.Errorf("Error marshalling tx msg: %w", err)
	}
	m.cfg.Broadcast(transportMsg)

	m.waitBlocks()

	txFirstUpdate := NewNameFirstUpdateTx(addr, name, salt, addr, fee, signature)
	txFiUpMsg := &types.TxMsg{Tx: *txFirstUpdate}
	transportMsgFU, err := m.cfg.Registry.MarshalMessage(txFiUpMsg)
	if err != nil {
		return xerrors.Errorf("error marshalling name_firstupdate tx : %w", err)
	}

	m.cfg.Broadcast(transportMsgFU)
	return nil
}

func (m *Manager) Transfer(name string, from string, to string, fee uint64) error {
	addr := m.cfg.Address()
	txNameUpdate := NewNameUpdateTx(from, name, to, fee, m.Sign(addr))

	if err := txNameUpdate.ValidateFormatTx(); err != nil {
		return xerrors.Errorf("error formating tx: %w", err)
	}
	if err := m.ValidateStateTx(txNameUpdate, m.currentHeight()); err != nil {
		return xerrors.Errorf("error tx state: %w", err)
	}

	txMsg := &types.TxMsg{Tx: *txNameUpdate}
	transportMsg, err := m.cfg.Registry.MarshalMessage(txMsg)
	if err != nil {
		return xerrors.Errorf("error marshalling name_update: %w", err)
	}

	m.cfg.Broadcast(transportMsg)
	return nil
}

func (m *Manager) Renew(name string, fee uint64) error {
	addr := m.cfg.Address()
	txNameUpdate := NewNameUpdateTx(addr, name, addr, fee, m.Sign(addr))

	txMsg := &types.TxMsg{Tx: *txNameUpdate}
	transportMsg, err := m.cfg.Registry.MarshalMessage(txMsg)
	if err != nil {
		return xerrors.Errorf("error marshalling tx msg: %w", err)
	}

	m.cfg.Broadcast(transportMsg)
	return nil
}

// Encoding helpers -----------------------------------------------------------

func EncodeNamecoinTxToBlockTx(tx *types.Transaction) *blockchain.Transaction {
	if tx == nil {
		return nil
	}

	data, err := json.Marshal(tx)
	if err != nil {
		return nil
	}
	return blockchain.NewTransaction(data)
}

// State operations -----------------------------------------------------------

func (m *Manager) AddPendingTx(tx *types.Transaction) {
	m.pending.add(tx)
}

func (m *Manager) DrainPendingTxs() []*types.Transaction {
	return m.pending.drain()
}

func (m *Manager) ApplyBlockToState(blockHeight uint64, acceptedTxs []*types.Transaction) {
	if len(acceptedTxs) == 0 {
		return
	}

	for _, tx := range acceptedTxs {
		if tx == nil {
			continue
		}

		switch tx.Type {
		case types.TxNameNew:
			if err := m.setNameNewEntry(tx, blockHeight); err != nil {
				m.cfg.Logger.Warn().Err(err).Msg("failed to apply name_new to state after mining")
			}
		case types.TxNameFirstUpdate:
			if err := m.setNameFirstUpdateEntry(tx, blockHeight); err != nil {
				m.cfg.Logger.Warn().Err(err).Msg("failed to apply name_firstupdate to state after mining")
			} else {
				m.deleteCommitEntry(tx.NameHash)
			}
		case types.TxNameUpdate:
			m.updateDomain(tx.DomainName, tx.Value, blockHeight)
		default:
		}
	}
}

// Internal helpers -----------------------------------------------------------

func (m *Manager) validateStateNameNewTx(tx *types.Transaction) error {
	key := hex.EncodeToString(tx.NameHash)

	ns := m.nameState
	ns.mu.RLock()
	defer ns.mu.RUnlock()

	if _, ok := ns.commitments[key]; ok {
		return fmt.Errorf("commitment already exists")
	}
	if tx.Fee < types.NameNewFee {
		return xerrors.Errorf("insufficient fee for name_new")
	}
	return nil
}

func (m *Manager) validateStateNameFirstUpdateTx(tx *types.Transaction, height uint64) error {
	nameHash := types.ComputeTxNameHash(tx.DomainName, tx.Salt)
	nameHashHex := hex.EncodeToString(nameHash)

	ns := m.nameState
	ns.mu.RLock()
	defer ns.mu.RUnlock()

	commit, ok := ns.commitments[nameHashHex]
	if !ok {
		return xerrors.Errorf("commitment does not exists")
	}
	if m.GetTxOwner(tx) != commit.FromOwner {
		return xerrors.Errorf("name_new: sender is not owner")
	}
	if height < commit.CommitHeight+types.MinCommitDelay {
		return xerrors.Errorf("Too early reveal")
	}
	if height > commit.CommitHeight+types.MaxCommitDelay {
		return xerrors.Errorf("Commit expired")
	}

	if tx.Fee < uint64(types.NameFirstUpdateFee) {
		return xerrors.Errorf("insufficient Fee for name_firstupdate")
	}
	d, ok := ns.domains[tx.DomainName]
	if ok {
		if isDomainExpired(d, height) {
			return nil
		}
		return xerrors.Errorf("domain %s already in use", tx.DomainName)
	}
	return nil
}

func (m *Manager) validateStateNameUpdateTx(tx *types.Transaction, height uint64) error {
	ns := m.nameState
	ns.mu.RLock()
	defer ns.mu.RUnlock()

	d, ok := ns.domains[tx.DomainName]
	if !ok {
		return xerrors.Errorf("Domain does not exists")
	}
	if tx.FromOwner != d.Owner {
		return xerrors.Errorf("name_update: sender is not owner")
	}
	if height > d.ExpireHeight {
		return xerrors.Errorf("name_update: domain expired")
	}
	return nil
}

func (m *Manager) setNameNewEntry(tx *types.Transaction, commitHeight uint64) error {
	if tx.Type != types.TxNameNew {
		return xerrors.Errorf("not a name_new transaction")
	}

	ns := m.nameState
	ns.mu.Lock()
	defer ns.mu.Unlock()

	nameHashHex := hex.EncodeToString(tx.NameHash)
	ns.commitments[nameHashHex] = &nameCommitEntry{
		FromOwner:    tx.FromOwner,
		NameHash:     tx.NameHash,
		Fee:          tx.Fee,
		CommitHeight: commitHeight,
		Signature:    tx.Signature,
	}
	return nil
}

func (m *Manager) setNameFirstUpdateEntry(tx *types.Transaction, registeredHeight uint64) error {
	if tx.Type != types.TxNameFirstUpdate {
		return xerrors.Errorf("not a name_firsupdate transaction")
	}

	ns := m.nameState
	ns.mu.Lock()
	defer ns.mu.Unlock()

	ns.domains[tx.DomainName] = &domainEntry{
		Domain:           tx.DomainName,
		Owner:            tx.FromOwner,
		Value:            tx.Value,
		NameHash:         tx.NameHash,
		RegisteredHeight: registeredHeight,
		ExpireHeight:     registeredHeight + types.ExpirationDelay,
	}
	return nil
}

func (m *Manager) deleteCommitEntry(nameHash []byte) {
	ns := m.nameState
	ns.mu.Lock()
	defer ns.mu.Unlock()

	nameHashHex := hex.EncodeToString(nameHash)
	delete(ns.commitments, nameHashHex)
}

func (m *Manager) updateDomain(name string, value string, currHeight uint64) {
	ns := m.nameState
	ns.mu.Lock()
	defer ns.mu.Unlock()

	domainEntry := ns.domains[name]
	if domainEntry == nil {
		return
	}

	domainEntry.Value = value
	domainEntry.ExpireHeight = currHeight + types.ExpirationDelay
}

func (m *Manager) waitBlocks() {
	bc := m.cfg.Blockchain()
	if bc == nil {
		return
	}

	registeredHeight := bc.LastBlock().Index
	targetHeight := registeredHeight + int(types.MinCommitDelay)

	timeout := time.After(30 * time.Second)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-timeout:
			return
		case <-ticker.C:
			currentHeight := bc.LastBlock().Index
			if currentHeight >= targetHeight {
				return
			}
		}
	}
}

func (m *Manager) currentHeight() uint64 {
	if bc := m.cfg.Blockchain(); bc != nil && bc.LastBlock() != nil {
		return uint64(bc.LastBlock().Index)
	}
	return 0
}

func isDomainExpired(d *domainEntry, height uint64) bool {
	return height >= d.ExpireHeight
}

// Sign is intentionally simple; replace with real crypto as needed.
func (m *Manager) Sign(addr string) []byte {
	h := sha256.New()
	h.Write([]byte(addr))
	h.Write([]byte("privateKey"))
	return h.Sum(nil)
}
