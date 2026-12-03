package app_test

import (
	"errors"
	"slices"
	"testing"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	errortypes "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"
	poaante "github.com/xrplevm/node/v12/x/poa/ante"
	protov2 "google.golang.org/protobuf/proto"
)

// singleMsgTx holds one msg and omits sdk.GasTx. In Cosmos ante, it runs
// RejectMessagesDecorator and BlockedMsgsDecorator, then fails with
// ErrTxDecode in SetUpContextDecorator.
type singleMsgTx struct {
	msg sdk.Msg
}

func (tx singleMsgTx) GetMsgs() []sdk.Msg {
	return []sdk.Msg{tx.msg}
}

func (tx singleMsgTx) GetMsgsV2() ([]protov2.Message, error) {
	return nil, nil
}

// app/ante/blocked_msgs.go and x/poa/ante/poa.go are deny lists. Every routed
// Msg on the app must be either blocked by one of them, rejected by Cosmos
// ante as MsgEthereumTx, or explicitly listed below so that any new Msg added
// by a dependency bump fails this test until it is classified.
func TestNew_RoutedMsgsClassified(t *testing.T) {
	exrpApp := sharedTestApp()
	registry := exrpApp.InterfaceRegistry()
	router := exrpApp.MsgServiceRouter()
	anteHandler := exrpApp.AnteHandler()
	poaDecorator := poaante.NewPoaDecorator()
	noopNext := func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
		return ctx, nil
	}

	// Non-zero height because PoaDecorator allows genutil gentxs at height 0.
	ctx := exrpApp.NewUncachedContext(false, cmtproto.Header{Height: 1})

	// MsgEthereumTx is allowed for users, but only inside a tx with
	// ExtensionOptionsEthereumTx (handled by the EVM ante handler). Cosmos ante
	// rejects it via cosmosante.NewRejectMessagesDecorator with ErrInvalidType.
	const evmMsgTypeURL = "/cosmos.evm.vm.v1.MsgEthereumTx"

	// Routed Msgs allowed in user, validator, token-owner, or relayer txs.
	allowedUserMsgs := map[string]struct{}{
		// x/bank
		"/cosmos.bank.v1beta1.MsgSend":      {},
		"/cosmos.bank.v1beta1.MsgMultiSend": {},

		// x/distribution
		"/cosmos.distribution.v1beta1.MsgSetWithdrawAddress":          {},
		"/cosmos.distribution.v1beta1.MsgWithdrawDelegatorReward":     {},
		"/cosmos.distribution.v1beta1.MsgWithdrawValidatorCommission": {},

		// x/erc20 (MsgRegisterERC20 is user-callable when PermissionlessRegistration is enabled;
		// MsgMint checks pair.OwnerAddress; MsgBurn burns the sender's own tokens)
		"/cosmos.evm.erc20.v1.MsgBurn":          {},
		"/cosmos.evm.erc20.v1.MsgConvertCoin":   {},
		"/cosmos.evm.erc20.v1.MsgConvertERC20":  {},
		"/cosmos.evm.erc20.v1.MsgMint":          {},
		"/cosmos.evm.erc20.v1.MsgRegisterERC20": {},

		// x/gov v1
		"/cosmos.gov.v1.MsgCancelProposal": {},
		"/cosmos.gov.v1.MsgDeposit":        {},
		"/cosmos.gov.v1.MsgSubmitProposal": {},
		"/cosmos.gov.v1.MsgVote":           {},

		// x/slashing
		"/cosmos.slashing.v1beta1.MsgUnjail": {},

		// x/staking
		"/cosmos.staking.v1beta1.MsgEditValidator": {},

		// x/poa
		"/poa.MsgSelfRemoveValidator": {},

		// IBC transfer
		"/ibc.applications.transfer.v1.MsgTransfer": {},

		// IBC core v1 client, connection, and channel relayer flow
		"/ibc.core.client.v1.MsgCreateClient":              {},
		"/ibc.core.client.v1.MsgSubmitMisbehaviour":        {},
		"/ibc.core.client.v1.MsgUpdateClient":              {},
		"/ibc.core.client.v1.MsgUpgradeClient":             {},
		"/ibc.core.connection.v1.MsgConnectionOpenAck":     {},
		"/ibc.core.connection.v1.MsgConnectionOpenConfirm": {},
		"/ibc.core.connection.v1.MsgConnectionOpenInit":    {},
		"/ibc.core.connection.v1.MsgConnectionOpenTry":     {},
		"/ibc.core.channel.v1.MsgAcknowledgement":          {},
		"/ibc.core.channel.v1.MsgChannelCloseConfirm":      {},
		"/ibc.core.channel.v1.MsgChannelOpenAck":           {},
		"/ibc.core.channel.v1.MsgChannelOpenConfirm":       {},
		"/ibc.core.channel.v1.MsgChannelOpenInit":          {},
		"/ibc.core.channel.v1.MsgChannelOpenTry":           {},
		"/ibc.core.channel.v1.MsgRecvPacket":               {},
		"/ibc.core.channel.v1.MsgTimeout":                  {},
		"/ibc.core.channel.v1.MsgTimeoutOnClose":           {},
	}

	// Routed Msgs that pass ante because they are executed by governance
	// proposals, but whose msg servers reject any signer other than the gov
	// module authority.
	authorityOnlyMsgs := map[string]struct{}{
		"/cosmos.auth.v1beta1.MsgUpdateParams":               {},
		"/cosmos.bank.v1beta1.MsgSetSendEnabled":             {},
		"/cosmos.bank.v1beta1.MsgUpdateParams":               {},
		"/cosmos.consensus.v1.MsgUpdateParams":               {},
		"/cosmos.distribution.v1beta1.MsgCommunityPoolSpend": {},
		"/cosmos.distribution.v1beta1.MsgUpdateParams":       {},
		"/cosmos.evm.erc20.v1.MsgToggleConversion":           {},
		"/cosmos.evm.erc20.v1.MsgTransferOwnership":          {},
		"/cosmos.evm.erc20.v1.MsgUpdateParams":               {},
		"/cosmos.evm.feemarket.v1.MsgUpdateParams":           {},
		"/cosmos.evm.vm.v1.MsgRegisterPreinstalls":           {},
		"/cosmos.evm.vm.v1.MsgUpdateParams":                  {},
		"/cosmos.gov.v1.MsgExecLegacyContent":                {},
		"/cosmos.gov.v1.MsgUpdateParams":                     {},
		"/cosmos.slashing.v1beta1.MsgUpdateParams":           {},
		"/cosmos.staking.v1beta1.MsgUpdateParams":            {},
		"/cosmos.upgrade.v1beta1.MsgCancelUpgrade":           {},
		"/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade":         {},
		"/fastupgrade.MsgUpdateParams":                       {},
		"/ibc.applications.transfer.v1.MsgUpdateParams":      {},
		"/ibc.core.client.v1.MsgIBCSoftwareUpgrade":          {},
		"/ibc.core.client.v1.MsgRecoverClient":               {},
		"/ibc.core.client.v1.MsgUpdateParams":                {},
		"/ibc.core.connection.v1.MsgUpdateParams":            {},
		"/poa.MsgAddValidator":                               {},
		"/poa.MsgRemoveValidator":                            {},
		"/ratelimit.v1.MsgAddRateLimit":                      {},
		"/ratelimit.v1.MsgRemoveRateLimit":                   {},
		"/ratelimit.v1.MsgResetRateLimit":                    {},
		"/ratelimit.v1.MsgUpdateRateLimit":                   {},
	}

	msgURLs := registry.ListImplementations(sdk.MsgInterfaceProtoName)
	slices.Sort(msgURLs)

	seenMsg := make(map[string]bool, len(msgURLs))
	routed := make(map[string]bool, len(msgURLs))
	for _, typeURL := range msgURLs {
		seenMsg[typeURL] = true
		if router.HandlerByTypeURL(typeURL) == nil {
			continue
		}
		routed[typeURL] = true

		t.Run(typeURL, func(t *testing.T) {
			msg, err := registry.Resolve(typeURL)
			require.NoError(t, err)

			tx := singleMsgTx{msg: msg}
			_, anteErr := anteHandler(ctx, tx, false)
			_, poaErr := poaDecorator.AnteHandle(ctx, tx, false, noopNext)

			_, isAllowedUser := allowedUserMsgs[typeURL]
			_, isAuthorityOnly := authorityOnlyMsgs[typeURL]
			isAllowed := isAllowedUser || isAuthorityOnly

			if typeURL == evmMsgTypeURL {
				require.ErrorIs(t, anteErr, errortypes.ErrInvalidType, "MsgEthereumTx must be rejected by Cosmos ante")
				require.NoError(t, poaErr)
				require.False(t, isAllowed, "MsgEthereumTx is tracked via evmMsgTypeURL, not the Cosmos allowed lists")
				return
			}

			blockedByAppAnte := errors.Is(anteErr, errortypes.ErrUnauthorized)
			blockedByPoaAnte := errors.Is(poaErr, poaante.ErrTxTypeNotAllowed)

			switch {
			case blockedByAppAnte:
				require.NoError(t, poaErr, "msg %s is blocked by both app/ante and x/poa/ante", typeURL)
				require.False(t, isAllowed, "msg %s is blocked by app/ante but listed as allowed", typeURL)
			case blockedByPoaAnte:
				require.ErrorIs(t, anteErr, errortypes.ErrTxDecode, "unexpected app/ante error for PoA-blocked msg %s", typeURL)
				require.False(t, isAllowed, "msg %s is blocked by x/poa/ante but listed as allowed", typeURL)
			default:
				require.ErrorIs(t, anteErr, errortypes.ErrTxDecode, "unexpected app/ante error for %s", typeURL)
				require.NoError(t, poaErr, "unexpected x/poa/ante error for %s", typeURL)
				require.True(t, isAllowed,
					"unclassified routed msg %s: block it in app/ante/blocked_msgs.go (or x/poa/ante/poa.go) or add it to allowedUserMsgs / authorityOnlyMsgs",
					typeURL,
				)
			}
		})
	}

	// Ensure no routed Msg is registered solely under another interface and missed above.
	for _, iface := range registry.ListAllInterfaces() {
		for _, typeURL := range registry.ListImplementations(iface) {
			if seenMsg[typeURL] {
				continue
			}
			require.Nil(t, router.HandlerByTypeURL(typeURL),
				"routed msg %s is registered under %s instead of %s",
				typeURL, iface, sdk.MsgInterfaceProtoName,
			)
		}
	}

	// Ensure no stale or duplicate entries remain in the allowed lists.
	require.True(t, routed[evmMsgTypeURL], "evmMsgTypeURL %s is no longer routed", evmMsgTypeURL)
	for typeURL := range allowedUserMsgs {
		require.True(t, routed[typeURL], "allowedUserMsgs entry %s is no longer routed", typeURL)
		_, overlap := authorityOnlyMsgs[typeURL]
		require.False(t, overlap, "msg %s appears in both allowedUserMsgs and authorityOnlyMsgs", typeURL)
	}
	for typeURL := range authorityOnlyMsgs {
		require.True(t, routed[typeURL], "authorityOnlyMsgs entry %s is no longer routed", typeURL)
	}
}
