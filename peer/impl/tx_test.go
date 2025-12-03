package impl

import (
	"encoding/hex"
	"testing"

	z "go.dedis.ch/cs438/internal/testing"
	"go.dedis.ch/cs438/transport"
	"go.dedis.ch/cs438/transport/channel"

	"github.com/stretchr/testify/require"
	"go.dedis.ch/cs438/peer"
)

var peerFac peer.Factory = NewPeer

var channelFac transport.Factory = channel.NewTransport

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

	txExpected := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    toOwner,
		Signature:  signature,
	}

	tx := NewNameNewTx(sender, nameHash, fee, signature)

	require.Equal(t, txExpected, tx)

	domainName = "example.bit"
	value := "1.1.1.1"
	salt = []byte("mysalt")

	//computing nameHash
	//computed using linux CLI
	hash := []byte("a153c967a5c372bac20281612dddc6a0437750fa582ae978059988f5a2c19f56")
	//hash must be raw bytes, not hex-encoded
	hashHexDecooded, _ := hex.DecodeString(string(hash))

	txExpectedFirsupdate := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
		NameHash:   hashHexDecooded,
		Fee:        fee,
		DomainName: domainName,
		Value:      value,
		Salt:       salt,
		ToOwner:    toOwner,
		Signature:  signature,
	}

	txFu := NewNameFirstUpdateTx(sender, domainName, salt, value, fee, signature)

	require.Equal(t, txExpectedFirsupdate, txFu)

}
func Test_Validation_stateless_name_new(t *testing.T) {

	sender := "peer1"
	fee := uint64(2)
	nameHash := []byte("abc")

	signature := []byte("very strong signing")

	tx := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameNew,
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

	txNoHash := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameNew,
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

	txWrongType := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txInsufficientFee := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txNoSign := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txRevealDomain := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txRevealValue := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txRevealSalt := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	tx := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txWrongHash := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txWrongType := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameNew,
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

	txInsufficientFee := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txNoSign := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txNoDomain := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txNoValue := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	tx := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameUpdate,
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

	txWrongType := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameNew,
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

	txInsufficientFee := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txNoSign := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txNoDomain := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	txNoValue := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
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

	tx := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameNew,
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

	txAlreadyUsed := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	err = testNode.ValidateStateTx(txAlreadyUsed, b.height)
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
	b := BlockChain{height: 20}

	signature := []byte("very strong signing")

	tx := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	//name first update should correspond to a commit
	err := testNode.ValidateStateTx(tx, b.getHeight())
	require.Error(t, err)

	txCommit := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err = testNode.ProcessNameNewEntry(txCommit, 0)
	require.NoError(t, err)
	// Valid peer.Transaction
	txValid := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = testNode.ValidateStateTx(txValid, b.height)
	require.NoError(t, err)

	b.height = 80
	txExpired := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	//expired commit
	err = testNode.ValidateStateTx(txExpired, b.height)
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
	b := &BlockChain{height: 3}

	signature := []byte("very strong signing")
	// No domain update
	tx := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameUpdate,
		NameHash:   nil,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "Newdata",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err := testNode.ValidateStateTx(tx, b.height)
	require.Error(t, err)

	txNameNew := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	// Register a new name_new transaction
	err = testNode.ProcessNameNewEntry(txNameNew, b.getHeight())
	require.NoError(t, err)

	txFirstUpdate := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
		NameHash:   nil,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	// Reveal the domain name and update transactions state state
	err = testNode.ProcessNameFirstUpdatate(txFirstUpdate, 2)
	require.NoError(t, err)

	txUpdate := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameUpdate,
		NameHash:   nil,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "Newdata",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	// Validate the update (conform to the state of the blockchain)
	err = testNode.ValidateStateTx(txUpdate, b.height)
	require.NoError(t, err)

	b.height = 3655
	// Expired Block
	txExpired := &peer.Transaction{FromOwner: sender,
		Type:       peer.TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	// Expired domain should not be updated after expiration
	err = testNode.ValidateStateTx(txExpired, b.height)
	require.Error(t, err)
}
