package impl

import "go.dedis.ch/cs438/types"

// one place to register all message handlers
func (n *node) registerCallbacks() {
	n.conf.MessageRegistry.RegisterMessageCallback(types.ChatMessage{}, n.execChatMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.RumorsMessage{}, n.execRumorsMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.StatusMessage{}, n.execStatusMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.AckMessage{}, n.execAckMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.EmptyMessage{}, n.execEmptyMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.PrivateMessage{}, n.execPrivateMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.DataReplyMessage{}, n.execDataReplyMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.DataRequestMessage{}, n.execDataRequestMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.SearchReplyMessage{}, n.execSearchReplyMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.SearchRequestMessage{}, n.execSearchRequestMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.PaxosPrepareMessage{}, n.execPaxosPrepareMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.PaxosPromiseMessage{}, n.execPaxosPromiseMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.PaxosProposeMessage{}, n.execPaxosProposeMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.PaxosAcceptMessage{}, n.execPaxosAcceptMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.TLCMessage{}, n.execTLCMessage)
	n.conf.MessageRegistry.RegisterMessageCallback(types.TxMsg{}, n.execTxMsg)
	n.conf.MessageRegistry.RegisterMessageCallback(types.BlockMsg{}, n.execBlockMsg)
	n.conf.MessageRegistry.RegisterMessageCallback(types.ChainRequestMsg{}, n.execChainRequestMsg)
	n.conf.MessageRegistry.RegisterMessageCallback(types.ChainResponseMsg{}, n.execChainResponseMsg)
	n.conf.MessageRegistry.RegisterMessageCallback(types.TxMsg{}, n.execTxMsg)

}
