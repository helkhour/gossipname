package peer

import "go.dedis.ch/cs438/types"

type NameCoinTX interface {

	//Transaction validation
	ValidateFormatTx(tx *types.Transaction) error               // Validate that a transaction is well formed (e.g correct field present for a name_new tx)
	ValidateStateTx(tx *types.Transaction, height uint64) error // Validate that the transaction is valid regarding the blockchain state

	//Processing of the transactions
	ProcessNameNewEntry(tx *types.Transaction) error                               // for now in API for testing purposes
	ProcessNameFirstUpdatate(tx *types.Transaction, registeredHeight uint64) error // for now in API for testing purposes
	ProcessNameUpdate(tx *types.Transaction) error                                 // for now in API for testing purposes
	ApplyTx(tx *types.Transaction) error                                           // Apply the transaction to namecoin state

	//Transaction action
	RegisterDomain(name string, fee uint64) error
	Transfer(name string, from string, to string, fee uint64) error
	Renew(name string, fee uint64) error
	Sign(addr string) []byte // Cryptographically signs a transaction with privat keys of node
}
