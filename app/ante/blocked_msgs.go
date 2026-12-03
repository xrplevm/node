package ante

import (
	errorsmod "cosmossdk.io/errors"
	evidencetypes "cosmossdk.io/x/evidence/types"

	sdk "github.com/cosmos/cosmos-sdk/types"
	errortypes "github.com/cosmos/cosmos-sdk/types/errors"
	distrtypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	govv1beta1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1beta1"
	clienttypes "github.com/cosmos/ibc-go/v10/modules/core/02-client/types"
	clientv2types "github.com/cosmos/ibc-go/v10/modules/core/02-client/v2/types"
	channeltypes "github.com/cosmos/ibc-go/v10/modules/core/04-channel/types"
	channelv2types "github.com/cosmos/ibc-go/v10/modules/core/04-channel/v2/types"
)

// blockedUserMsgs returns the msgs that a user tx must not carry. This chain
// does not use them, and each group below gives its own reason. The modules
// keep their routes, so gov proposals and modules that call the msg router
// still reach them. The staking msgs that x/poa blocks are in x/poa/ante. Both
// app/ante/blocked_msgs.go and x/poa/ante/poa.go are deny lists; on every
// dependency bump, classify each new Msg method as blocked or allowed for
// users.
func blockedUserMsgs() []sdk.Msg {
	return []sdk.Msg{
		// Users do not add funds to the community pool. Gov can still spend the
		// pool with MsgCommunityPoolSpend.
		&distrtypes.MsgFundCommunityPool{},

		// External deposits into the reward pool of one validator are not part of
		// this chain's reward flow.
		&distrtypes.MsgDepositValidatorRewardsPool{},

		// No evidence router is set. CometBFT misbehavior is handled in the
		// x/evidence BeginBlocker.
		&evidencetypes.MsgSubmitEvidence{},

		// gov v1beta1. Clients send gov v1.
		&govv1beta1.MsgSubmitProposal{},
		&govv1beta1.MsgVote{},
		&govv1beta1.MsgVoteWeighted{},
		&govv1beta1.MsgDeposit{},

		// A weighted vote splits one voter's power between options, for a voter
		// that represents several stakeholders. Each x/poa validator votes only
		// with its own self-delegation, so a single-option MsgVote is enough.
		&govv1.MsgVoteWeighted{},

		// ICS20 rejects user-initiated channel closing.
		&channeltypes.MsgChannelCloseInit{},

		// IBC v2 has no app router (SetRouterV2 is never called).
		&channelv2types.MsgSendPacket{},
		&channelv2types.MsgRecvPacket{},
		&channelv2types.MsgAcknowledgement{},
		&channelv2types.MsgTimeout{},

		// A client counterparty only prepares IBC v2 packet flow, which the app
		// does not support. Only the client creator can sign it, so gov cannot
		// send it either: enabling IBC v2 needs a binary upgrade that removes it.
		&clientv2types.MsgRegisterCounterparty{},

		// IBC v1 MsgUpdateClient checks the client v2 AllowedRelayers config.
		// Relaying on this chain is permissionless, and no mainnet or testnet
		// client sets AllowedRelayers. Blocking this for users stops a client
		// creator from locking out other relayers. Gov keeps it if an allowlist
		// is ever needed.
		&clientv2types.MsgUpdateClientConfig{},

		// Client creator rights only govern RegisterCounterparty and
		// UpdateClientConfig. With both blocked in user txs, deleting a client
		// creator has no effect for users. Gov keeps it.
		&clienttypes.MsgDeleteClientCreator{},
	}
}

func msgTypeURLs(msgs ...sdk.Msg) map[string]struct{} {
	typeURLs := make(map[string]struct{}, len(msgs))
	for _, msg := range msgs {
		typeURLs[sdk.MsgTypeURL(msg)] = struct{}{}
	}
	return typeURLs
}

// BlockedMsgsDecorator rejects a tx that carries any of its configured msgs.
// It checks only the top-level msgs of the tx. A msg nested in a gov proposal
// passes, because gov is trusted to execute it.
type BlockedMsgsDecorator struct {
	blocked map[string]struct{}
}

// NewBlockedMsgsDecorator creates a BlockedMsgsDecorator that rejects txs
// carrying any of msgs.
//
// newCosmosAnteHandler calls this per Cosmos tx (EVM txs skip it). Rebuilding
// the lookup map adds a few allocations (under 1% of a Cosmos tx), which keeps
// the list static and non-global without modifying NewAnteHandler in ante.go
// (which mirrors upstream cosmos/evm).
func NewBlockedMsgsDecorator(msgs ...sdk.Msg) BlockedMsgsDecorator {
	return BlockedMsgsDecorator{blocked: msgTypeURLs(msgs...)}
}

func (d BlockedMsgsDecorator) AnteHandle(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler) (sdk.Context, error) {
	for _, msg := range tx.GetMsgs() {
		typeURL := sdk.MsgTypeURL(msg)
		if _, blocked := d.blocked[typeURL]; blocked {
			return ctx, errorsmod.Wrapf(errortypes.ErrUnauthorized, "msg %s is not allowed in a tx", typeURL)
		}
	}
	return next(ctx, tx, simulate)
}
