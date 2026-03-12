package impl_test

import (
	"encoding/hex"
	"testing"

	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/peer"
	"go.dedis.ch/cs438/peer/impl"
	"go.dedis.ch/cs438/transport/channel"
	"go.dedis.ch/cs438/types"

	"github.com/stretchr/testify/require"
)

var peerFac peer.Factory = impl.NewPeer

// Test the constructor of tx name_new, name_firstupdate, name_update
func Test_Basic_Tx_construct(t *testing.T) {

	//basic name_new setup
	// only sender-nameHash-fee should be completed
	// rest should be empty

	sender := "peer1"
	fee := uint64(2)
	domainName := ""
	toOwner := ""
	nameHash := []byte("abc")
	var salt []byte

	signature := []byte("very strong signing")

	txExpected := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    toOwner,
		Signature:  signature,
	}

	tx := impl.NewNameNewTx(sender, nameHash, fee, signature)

	require.Equal(t, txExpected, tx)

	domainName = "example.bit"
	value := "1.1.1.1"
	salt = []byte("mysalt")

	//computing nameHash
	//computed using linux CLI
	hash := []byte("a153c967a5c372bac20281612dddc6a0437750fa582ae978059988f5a2c19f56")
	//hash must be raw bytes, not hex-encoded
	hashHexDecooded, _ := hex.DecodeString(string(hash))

	txExpectedFirsupdate := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   hashHexDecooded,
		Fee:        fee,
		DomainName: domainName,
		Value:      value,
		Salt:       salt,
		ToOwner:    toOwner,
		Signature:  signature,
	}

	txFu := impl.NewNameFirstUpdateTx(sender, domainName, salt, value, fee, signature)

	require.Equal(t, txExpectedFirsupdate, txFu)

}
func Test_Validation_stateless_name_new(t *testing.T) {

	sender := "peer1"
	fee := uint64(2)
	nameHash := []byte("abc")

	signature := []byte("very strong signing")

	tx := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}

	err := tx.ValidateFormatTx()

	require.NoError(t, err)

	txNoHash := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameNew,
		NameHash:   nil,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoHash.ValidateFormatTx()

	require.Error(t, err)

	txWrongType := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}

	err = txWrongType.ValidateFormatTx()
	require.Error(t, err)

	txInsufficientFee := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        0,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	err = txInsufficientFee.ValidateFormatTx()
	require.Error(t, err)

	txNoSign := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoSign.ValidateFormatTx()
	require.Error(t, err)

	txRevealDomain := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "this should be hidden in name_new",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  nil,
	}
	err = txRevealDomain.ValidateFormatTx()
	require.Error(t, err)

	txRevealValue := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "",
		Value:      "asfdf",
		Salt:       []byte("fsaf"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txRevealValue.ValidateFormatTx()
	require.Error(t, err)

	txRevealSalt := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "",
		Value:      "",
		Salt:       []byte("fsaf"),
		ToOwner:    "",
		Signature:  signature,
	}

	err = txRevealSalt.ValidateFormatTx()
	require.Error(t, err)

}
func Test_Validation_stateless_name_first_update(t *testing.T) {

	sender := "peer1"
	fee := uint64(2)

	hash := []byte("a153c967a5c372bac20281612dddc6a0437750fa582ae978059988f5a2c19f56")
	//hash must be raw bytes, not hex-encoded
	nameHash, _ := hex.DecodeString(string(hash))

	signature := []byte("very strong signing")

	tx := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err := tx.ValidateFormatTx()

	require.NoError(t, err)

	txWrongHash := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   []byte("wrong hash"),
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txWrongHash.ValidateFormatTx()

	require.Error(t, err)

	txWrongType := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err = txWrongType.ValidateFormatTx()
	require.Error(t, err)

	txInsufficientFee := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        0,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txInsufficientFee.ValidateFormatTx()
	require.Error(t, err)

	txNoSign := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  nil,
	}
	err = txNoSign.ValidateFormatTx()
	require.Error(t, err)

	txNoDomain := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoDomain.ValidateFormatTx()
	require.Error(t, err)

	txNoValue := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "example.bit",
		Value:      "",
		Salt:       []byte("fsaf"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoValue.ValidateFormatTx()
	require.Error(t, err)

}
func Test_Validation_stateless_name_update(t *testing.T) {

	sender := "peer1"
	fee := uint64(2)

	hash := []byte("a153c967a5c372bac20281612dddc6a0437750fa582ae978059988f5a2c19f56")
	//hash must be raw bytes, not hex-encoded
	nameHash, _ := hex.DecodeString(string(hash))

	signature := []byte("very strong signing")

	tx := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err := tx.ValidateFormatTx()

	require.NoError(t, err)

	txWrongType := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err = txWrongType.ValidateFormatTx()
	require.Error(t, err)

	txInsufficientFee := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        0,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txInsufficientFee.ValidateFormatTx()
	require.Error(t, err)

	txNoSign := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  nil,
	}
	err = txNoSign.ValidateFormatTx()
	require.Error(t, err)

	txNoDomain := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoDomain.ValidateFormatTx()
	require.Error(t, err)

	txNoValue := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "example.bit",
		Value:      "",
		Salt:       []byte("fsaf"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoValue.ValidateFormatTx()
	require.Error(t, err)

}

func Test_Validation_stateful_name_new(t *testing.T) {

	transp := channel.NewTransport()

	testNode := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0")

	sender := "peer1"
	fee := uint64(2)
	nameHash := []byte("abc")

	signature := []byte("very strong signing")

	tx := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}

	err := testNode.ValidateStateTx(tx, 0)
	require.NoError(t, err)

	testNode.ProcessNameNewEntry(tx, 0)

	txAlreadyUsed := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	err = testNode.ValidateStateTx(txAlreadyUsed, 0)
	require.Error(t, err)

}
func Test_Validation_stateful_name_firstupdate(t *testing.T) {

	transp := channel.NewTransport()

	testNode := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0", z.WithTotalPeers(1), z.WithPaxosID(1))
	sender := "peer1"
	fee := uint64(2)
	hash := []byte("a153c967a5c372bac20281612dddc6a0437750fa582ae978059988f5a2c19f56")
	//hash must be raw bytes, not hex-encoded
	nameHash, _ := hex.DecodeString(string(hash))
	bHeight := 20

	signature := []byte("very strong signing")

	tx := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	//name first update should correspond to a commit
	err := testNode.ValidateStateTx(tx, uint64(bHeight))
	require.Error(t, err)

	txCommit := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}

	err = testNode.ProcessNameNewEntry(txCommit, 0)
	require.NoError(t, err)
	// Valid peer.Transaction
	txValid := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = testNode.ValidateStateTx(txValid, uint64(bHeight))
	require.NoError(t, err)

	bHeight = 80
	txExpired := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	//expired commit
	err = testNode.ValidateStateTx(txExpired, uint64(bHeight))
	require.Error(t, err)
}
func Test_Validation_stateful_name_update(t *testing.T) {

	transp := channel.NewTransport()

	testNode := z.NewTestNode(t, peerFac, transp, "127.0.0.1:0", z.WithTotalPeers(1), z.WithPaxosID(1))

	sender := "peer1"
	fee := uint64(2)
	hash := []byte("a153c967a5c372bac20281612dddc6a0437750fa582ae978059988f5a2c19f56")
	//hash must be raw bytes, not hex-encoded
	nameHash, _ := hex.DecodeString(string(hash))
	bHeight := 3
	//:= &BlockChain{height: 3}

	signature := []byte("very strong signing")
	// No domain update
	tx := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameUpdate,
		NameHash:   nil,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "Newdata",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err := testNode.ValidateStateTx(tx, uint64(bHeight))
	require.Error(t, err)

	txNameNew := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	// Register a new name_new transaction
	err = testNode.ProcessNameNewEntry(txNameNew, uint64(bHeight))
	require.NoError(t, err)

	txFirstUpdate := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	// Reveal the domain name and update transactions state state
	err = testNode.ProcessNameFirstUpdatate(txFirstUpdate, uint64(uint64(bHeight)+types.MinCommitDelay))
	require.NoError(t, err)

	txUpdate := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameUpdate,
		NameHash:   nil,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "Newdata",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	// Validate the update (conform to the state of the blockchain)
	err = testNode.ValidateStateTx(txUpdate, uint64(bHeight))
	require.NoError(t, err)

	bHeight = 3655
	// Expired Block
	txExpired := &types.Transaction{FromOwner: sender,
		Type:       types.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	// Expired domain should not be updated after expiration
	err = testNode.ValidateStateTx(txExpired, uint64(bHeight))
	require.Error(t, err)
}
