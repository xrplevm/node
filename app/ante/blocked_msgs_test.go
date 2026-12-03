package ante

import (
	"testing"

	evidencetypes "cosmossdk.io/x/evidence/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	errortypes "github.com/cosmos/cosmos-sdk/types/errors"
	distrtypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	govv1beta1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1beta1"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	clienttypes "github.com/cosmos/ibc-go/v10/modules/core/02-client/types"
	clientv2types "github.com/cosmos/ibc-go/v10/modules/core/02-client/v2/types"
	channeltypes "github.com/cosmos/ibc-go/v10/modules/core/04-channel/types"
	channelv2types "github.com/cosmos/ibc-go/v10/modules/core/04-channel/v2/types"
	"github.com/stretchr/testify/require"
	"github.com/xrplevm/node/v12/x/poa/testutil"
	"go.uber.org/mock/gomock"
)

func TestBlockedMsgsDecorator_AnteHandle(t *testing.T) {
	proposalWithBlockedMsg, err := govv1.NewMsgSubmitProposal(
		[]sdk.Msg{&distrtypes.MsgFundCommunityPool{}}, nil, "", "", "test", "test", false,
	)
	require.NoError(t, err)

	tt := []struct {
		name          string
		msgs          []sdk.Msg
		expectedError error
	}{
		// Explicit case for every entry in blockedUserMsgs so removing any
		// entry from the deny list fails this test visibly.
		{
			name:          "should return error - rejects distr MsgFundCommunityPool",
			msgs:          []sdk.Msg{&distrtypes.MsgFundCommunityPool{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects distr MsgDepositValidatorRewardsPool",
			msgs:          []sdk.Msg{&distrtypes.MsgDepositValidatorRewardsPool{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects evidence MsgSubmitEvidence",
			msgs:          []sdk.Msg{&evidencetypes.MsgSubmitEvidence{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects gov v1beta1 MsgSubmitProposal",
			msgs:          []sdk.Msg{&govv1beta1.MsgSubmitProposal{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects gov v1beta1 MsgVote",
			msgs:          []sdk.Msg{&govv1beta1.MsgVote{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects gov v1beta1 MsgVoteWeighted",
			msgs:          []sdk.Msg{&govv1beta1.MsgVoteWeighted{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects gov v1beta1 MsgDeposit",
			msgs:          []sdk.Msg{&govv1beta1.MsgDeposit{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects gov v1 MsgVoteWeighted",
			msgs:          []sdk.Msg{&govv1.MsgVoteWeighted{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects IBC channel v1 MsgChannelCloseInit",
			msgs:          []sdk.Msg{&channeltypes.MsgChannelCloseInit{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects IBC channel v2 MsgSendPacket",
			msgs:          []sdk.Msg{&channelv2types.MsgSendPacket{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects IBC channel v2 MsgRecvPacket",
			msgs:          []sdk.Msg{&channelv2types.MsgRecvPacket{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects IBC channel v2 MsgAcknowledgement",
			msgs:          []sdk.Msg{&channelv2types.MsgAcknowledgement{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects IBC channel v2 MsgTimeout",
			msgs:          []sdk.Msg{&channelv2types.MsgTimeout{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects IBC client v2 MsgRegisterCounterparty",
			msgs:          []sdk.Msg{&clientv2types.MsgRegisterCounterparty{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects IBC client v2 MsgUpdateClientConfig",
			msgs:          []sdk.Msg{&clientv2types.MsgUpdateClientConfig{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects IBC client v1 MsgDeleteClientCreator",
			msgs:          []sdk.Msg{&clienttypes.MsgDeleteClientCreator{}},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name:          "should return error - rejects a blocked msg after an allowed msg",
			msgs:          []sdk.Msg{&stakingtypes.MsgEditValidator{}, &govv1.MsgVoteWeighted{}},
			expectedError: errortypes.ErrUnauthorized,
		},

		// Allowed control cases from the same modules as blocked msgs to catch
		// over-blocking.
		{
			name: "pass - allows staking MsgEditValidator",
			msgs: []sdk.Msg{&stakingtypes.MsgEditValidator{}},
		},
		{
			name: "pass - allows distr MsgWithdrawDelegatorReward",
			msgs: []sdk.Msg{&distrtypes.MsgWithdrawDelegatorReward{}},
		},
		{
			name: "pass - allows gov v1 MsgVote",
			msgs: []sdk.Msg{&govv1.MsgVote{}},
		},
		{
			name: "pass - allows IBC channel v1 MsgChannelCloseConfirm",
			msgs: []sdk.Msg{&channeltypes.MsgChannelCloseConfirm{}},
		},
		{
			name: "pass - allows IBC client v1 MsgUpdateClient",
			msgs: []sdk.Msg{&clienttypes.MsgUpdateClient{}},
		},
		// Decorator only checks top-level msgs; end-to-end gov execution is
		// verified in tests/integration/poa_test.go.
		{
			name: "pass - allows a gov proposal that carries a blocked msg",
			msgs: []sdk.Msg{proposalWithBlockedMsg},
		},
	}

	decorator := NewBlockedMsgsDecorator(blockedUserMsgs()...)

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			txMock := testutil.NewMockTx(ctrl)
			txMock.EXPECT().GetMsgs().Return(tc.msgs).AnyTimes()

			nextCalled := false
			mockNext := func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
				nextCalled = true
				return ctx, nil
			}

			_, err := decorator.AnteHandle(sdk.Context{}, txMock, false, mockNext)
			if tc.expectedError != nil {
				require.ErrorIs(t, err, tc.expectedError)
				require.False(t, nextCalled)
			} else {
				require.NoError(t, err)
				require.True(t, nextCalled)
			}
		})
	}
}

func TestNewBlockedMsgsDecorator_CustomMsgs(t *testing.T) {
	decorator := NewBlockedMsgsDecorator(&stakingtypes.MsgEditValidator{})

	tt := []struct {
		name          string
		msg           sdk.Msg
		expectedError error
	}{
		{
			name:          "should return error - blocks msg passed to constructor",
			msg:           &stakingtypes.MsgEditValidator{},
			expectedError: errortypes.ErrUnauthorized,
		},
		{
			name: "pass - allows msg not passed to constructor",
			msg:  &distrtypes.MsgFundCommunityPool{},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			txMock := testutil.NewMockTx(ctrl)
			txMock.EXPECT().GetMsgs().Return([]sdk.Msg{tc.msg}).AnyTimes()

			nextCalled := false
			mockNext := func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
				nextCalled = true
				return ctx, nil
			}

			_, err := decorator.AnteHandle(sdk.Context{}, txMock, false, mockNext)
			if tc.expectedError != nil {
				require.ErrorIs(t, err, tc.expectedError)
				require.False(t, nextCalled)
			} else {
				require.NoError(t, err)
				require.True(t, nextCalled)
			}
		})
	}
}
