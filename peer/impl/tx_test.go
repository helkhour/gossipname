package impl

import (
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/require"
)

// Test the constructor of tx name_new, name_firstupdate, name_update
func Test_Basic_Tx_construct(t *testing.T) {

	//basic name_new setup
	// only sender-nameHash-fee should be completed
	// rest should be empty

	sender := "peer1"
	fee := uint64(2)
	domainName := ""
	value := "a"
	toOwner := ""
	nameHash := []byte("abc")
	var salt []byte

	signature := []byte("very strong signing")

	tx_expected := &Transaction{FromOwner: sender,
		Type:       TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    toOwner,
		Signature:  signature,
	}

	tx := NewNameNewTx(sender, nameHash, fee, signature)

	require.Equal(t, tx_expected, tx)

	domainName = "example.bit"
	value = "1.1.1.1"
	salt = []byte("mysalt")

	//computing nameHash
	//computed using linux CLI
	hash := []byte("a153c967a5c372bac20281612dddc6a0437750fa582ae978059988f5a2c19f56")
	//hash must be raw bytes, not hex-encoded
	hashHexDecooded, _ := hex.DecodeString(string(hash))

	tx_expected_firsupdate := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   hashHexDecooded,
		Fee:        fee,
		DomainName: domainName,
		Value:      value,
		Salt:       salt,
		ToOwner:    toOwner,
		Signature:  signature,
	}

	tx_fu := NewNameFirstUpdateTx(sender, domainName, salt, value, fee, signature)

	require.Equal(t, tx_expected_firsupdate, tx_fu)

}
func Test_Validation_stateless_name_new(t *testing.T) {

	sender := "peer1"
	fee := uint64(2)
	nameHash := []byte("abc")

	signature := []byte("very strong signing")

	tx := &Transaction{FromOwner: sender,
		Type:       TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}

	err := tx.validateBasicNameNewTx()

	require.NoError(t, err)

	txNoHash := &Transaction{FromOwner: sender,
		Type:       TxNameNew,
		NameHash:   nil,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoHash.validateBasicNameNewTx()

	require.Error(t, err)

	txWrongType := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}

	err = txWrongType.validateBasicNameNewTx()
	require.Error(t, err)

	txInsufficientFee := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        0,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	err = txInsufficientFee.validateBasicNameNewTx()
	require.Error(t, err)

	txNoSign := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoSign.validateBasicNameNewTx()
	require.Error(t, err)

	txRevealDomain := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "this should be hidden in name_new",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  nil,
	}
	err = txRevealDomain.validateBasicNameNewTx()
	require.Error(t, err)

	txRevealValue := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "",
		Value:      "asfdf",
		Salt:       []byte("fsaf"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txRevealValue.validateBasicNameNewTx()
	require.Error(t, err)

	txRevealSalt := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "",
		Value:      "",
		Salt:       []byte("fsaf"),
		ToOwner:    "",
		Signature:  signature,
	}

	err = txRevealSalt.validateBasicNameNewTx()
	require.Error(t, err)

}
func Test_Validation_stateless_name_first_update(t *testing.T) {

	sender := "peer1"
	fee := uint64(2)

	hash := []byte("a153c967a5c372bac20281612dddc6a0437750fa582ae978059988f5a2c19f56")
	//hash must be raw bytes, not hex-encoded
	nameHash, _ := hex.DecodeString(string(hash))

	signature := []byte("very strong signing")

	tx := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err := tx.validateBasicNameFirstUpdateTx()

	require.NoError(t, err)

	txWrongHash := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   []byte("wrong hash"),
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txWrongHash.validateBasicNameFirstUpdateTx()

	require.Error(t, err)

	txWrongType := &Transaction{FromOwner: sender,
		Type:       TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err = txWrongType.validateBasicNameFirstUpdateTx()
	require.Error(t, err)

	txInsufficientFee := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        0,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txInsufficientFee.validateBasicNameFirstUpdateTx()
	require.Error(t, err)

	txNoSign := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  nil,
	}
	err = txNoSign.validateBasicNameFirstUpdateTx()
	require.Error(t, err)

	txNoDomain := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoDomain.validateBasicNameFirstUpdateTx()
	require.Error(t, err)

	txNoValue := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "example.bit",
		Value:      "",
		Salt:       []byte("fsaf"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoValue.validateBasicNameFirstUpdateTx()
	require.Error(t, err)

}
func Test_Validation_stateless_name_update(t *testing.T) {

	sender := "peer1"
	fee := uint64(2)

	hash := []byte("a153c967a5c372bac20281612dddc6a0437750fa582ae978059988f5a2c19f56")
	//hash must be raw bytes, not hex-encoded
	nameHash, _ := hex.DecodeString(string(hash))

	signature := []byte("very strong signing")

	tx := &Transaction{FromOwner: sender,
		Type:       TxNameUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err := tx.validateBasicNameUpdateTx()

	require.NoError(t, err)

	txWrongType := &Transaction{FromOwner: sender,
		Type:       TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}

	err = txWrongType.validateBasicNameFirstUpdateTx()
	require.Error(t, err)

	txInsufficientFee := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        0,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txInsufficientFee.validateBasicNameUpdateTx()
	require.Error(t, err)

	txNoSign := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  nil,
	}
	err = txNoSign.validateBasicNameUpdateTx()
	require.Error(t, err)

	txNoDomain := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoDomain.validateBasicNameUpdateTx()
	require.Error(t, err)

	txNoValue := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        2,
		DomainName: "example.bit",
		Value:      "",
		Salt:       []byte("fsaf"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = txNoValue.validateBasicNameUpdateTx()
	require.Error(t, err)

}

func Test_Validation_stateful_name_new(t *testing.T) {

	ns := NameCoinState{commitments: make(map[string]*nameCommitEntry), domains: make(map[string]*domainEntry)}
	sender := "peer1"
	fee := uint64(2)
	nameHash := []byte("abc")

	signature := []byte("very strong signing")

	tx := &Transaction{FromOwner: sender,
		Type:       TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}

	err := ns.validateStateNameNewTx(tx)
	require.NoError(t, err)

	commit := &nameCommitEntry{FromOwner: tx.FromOwner,
		NameHash:     tx.NameHash,
		Fee:          tx.Fee,
		CommitHeight: 0,
		Signature:    signature}

	HashHex := hex.EncodeToString(tx.NameHash)
	ns.commitments[HashHex] = commit

	txAlreadyUsed := &Transaction{FromOwner: sender,
		Type:       TxNameNew,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "",
		Value:      "",
		Salt:       nil,
		ToOwner:    "",
		Signature:  signature,
	}
	err = ns.validateStateNameNewTx(txAlreadyUsed)
	require.Error(t, err)

}
func Test_Validation_stateful_name_firstupdate(t *testing.T) {

	ns := NameCoinState{commitments: make(map[string]*nameCommitEntry), domains: make(map[string]*domainEntry)}
	sender := "peer1"
	fee := uint64(2)
	hash := []byte("a153c967a5c372bac20281612dddc6a0437750fa582ae978059988f5a2c19f56")
	//hash must be raw bytes, not hex-encoded
	nameHash, _ := hex.DecodeString(string(hash))
	b := BlockChain{height: 20}

	signature := []byte("very strong signing")

	tx := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	//name first update should correspond to a commit
	err := ns.validateStateNameFirstUpdateTx(tx, b.getHeight())
	require.Error(t, err)

	commit := &nameCommitEntry{FromOwner: tx.FromOwner,
		NameHash:     tx.NameHash,
		Fee:          tx.Fee,
		CommitHeight: 0,
		Signature:    signature}

	HashHex := hex.EncodeToString(tx.NameHash)
	ns.commitments[HashHex] = commit

	// Valid transaction
	txValid := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = ns.validateStateNameFirstUpdateTx(txValid, b.height)
	require.NoError(t, err)

	b.height = 80
	txExpired := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	//expired commit
	err = ns.validateStateNameFirstUpdateTx(txExpired, b.height)
	require.Error(t, err)
}
func Test_Validation_stateful_name_update(t *testing.T) {

	ns := NameCoinState{commitments: make(map[string]*nameCommitEntry), domains: make(map[string]*domainEntry)}
	sender := "peer1"
	fee := uint64(2)
	nameHash := []byte("abc")
	b := &BlockChain{height: 3}

	signature := []byte("very strong signing")
	// No domain update
	tx := &Transaction{FromOwner: sender,
		Type:       TxNameUpdate,
		NameHash:   nil,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "Newdata",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err := ns.validateStateNameUpdateTx(tx, b.height)
	require.Error(t, err)

	domain := &domainEntry{Domain: tx.DomainName,
		Owner:            sender,
		Value:            "Newdata",
		NameHash:         tx.NameHash,
		RegisteredHeight: 2,
		ExpireHeight:     4,
	}

	ns.domains["example.bit"] = domain

	txValid := &Transaction{FromOwner: sender,
		Type:       TxNameUpdate,
		NameHash:   nil,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "Newdata",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = ns.validateStateNameUpdateTx(txValid, b.height)
	require.NoError(t, err)

	b.height = 5
	// Expired Block
	txExpired := &Transaction{FromOwner: sender,
		Type:       TxNameFirstUpdate,
		NameHash:   nameHash,
		Fee:        fee,
		DomainName: "example.bit",
		Value:      "data",
		Salt:       []byte("mysalt"),
		ToOwner:    "",
		Signature:  signature,
	}
	err = ns.validateStateNameFirstUpdateTx(txExpired, b.height)
	require.Error(t, err)
}
