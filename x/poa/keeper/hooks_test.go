package keeper

import (
	"bytes"
	"errors"
	"testing"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/stretchr/testify/require"
	"github.com/xrplevm/node/v12/x/poa/testutil"
	"github.com/xrplevm/node/v12/x/poa/types"
)

func TestHooks_AfterProposalVote(t *testing.T) {
	setupSdkConfig()

	voterAddr, err := sdk.AccAddressFromBech32("ethm1wunfhl05vc8r8xxnnp8gt62wa54r6y52pg03zq")
	require.NoError(t, err)
	valAddr := sdk.ValAddress(voterAddr)

	otherAcc, err := sdk.AccAddressFromBech32("ethm1a0pd5cyew47pvgf7rd7axxy3humv9ev0nnkprp")
	require.NoError(t, err)
	otherValAddr := sdk.ValAddress(otherAcc)

	storeErr := errors.New("store read failure")

	tt := []struct {
		name                string
		stakingMocks        func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper)
		expectedErr         error
		expectedErrContains string
	}{
		{
			name: "should pass - bonded unjailed validator with positive tokens",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Bonded, Tokens: math.NewInt(1_000_000)}, nil,
				)
			},
		},
		{
			name: "should fail - bonded jailed validator with positive tokens",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Bonded, Jailed: true, Tokens: math.NewInt(1_000_000)}, nil,
				)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: valAddr.String(), Shares: math.LegacyNewDec(1_000_000)},
				}, nil)
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Bonded, Jailed: true, Tokens: math.NewInt(1_000_000)}, nil,
				)
			},
			expectedErr: types.ErrVoterHasNoStake,
		},
		{
			name: "should fail - jailed unbonding validator with positive tokens",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Unbonding, Jailed: true, Tokens: math.NewInt(1_000_000)}, nil,
				)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: valAddr.String(), Shares: math.LegacyNewDec(1_000_000)},
				}, nil)
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Unbonding, Jailed: true, Tokens: math.NewInt(1_000_000)}, nil,
				)
			},
			expectedErr: types.ErrVoterHasNoStake,
		},
		{
			name: "should fail - unbonded unjailed validator with positive tokens",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Unbonded, Tokens: math.NewInt(1_000_000)}, nil,
				)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{}, nil)
			},
			expectedErr: types.ErrVoterHasNoStake,
		},
		{
			name: "should fail - bonded validator with zero tokens",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Bonded, Tokens: math.ZeroInt()}, nil,
				)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{}, nil)
			},
			expectedErr: types.ErrVoterHasNoStake,
		},
		{
			name: "should fail - unstaked EOA with no delegations",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{}, nil)
			},
			expectedErr: types.ErrVoterHasNoStake,
		},
		{
			name: "should fail - removed validator with zero tokens and no delegations",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Unbonding, Jailed: true, Tokens: math.ZeroInt()}, nil,
				)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{}, nil)
			},
			expectedErr: types.ErrVoterHasNoStake,
		},
		{
			name: "should pass - jailed validator delegating to another bonded validator",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Unbonding, Jailed: true, Tokens: math.NewInt(1_000_000)}, nil,
				)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: valAddr.String(), Shares: math.LegacyNewDec(1_000_000)},
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: otherValAddr.String(), Shares: math.LegacyNewDec(100)},
				}, nil)
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Unbonding, Jailed: true, Tokens: math.NewInt(1_000_000)}, nil,
				)
				stakingKeeper.EXPECT().GetValidator(ctx, otherValAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Bonded, Tokens: math.NewInt(1_000_000)}, nil,
				)
			},
		},
		{
			name: "should pass - delegator to bonded unjailed validator",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: otherValAddr.String(), Shares: math.LegacyNewDec(100)},
				}, nil)
				stakingKeeper.EXPECT().GetValidator(ctx, otherValAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Bonded, Tokens: math.NewInt(1_000_000)}, nil,
				)
			},
		},
		{
			name: "should pass - delegator skips zero shares, missing, and inactive validators before bonded validator",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				zeroSharesValAddr := sdk.ValAddress(bytes.Repeat([]byte{0x01}, 20))
				missingValAddr := sdk.ValAddress(bytes.Repeat([]byte{0x02}, 20))
				inactiveValAddr := sdk.ValAddress(bytes.Repeat([]byte{0x03}, 20))

				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: zeroSharesValAddr.String(), Shares: math.LegacyZeroDec()},
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: missingValAddr.String(), Shares: math.LegacyNewDec(50)},
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: inactiveValAddr.String(), Shares: math.LegacyNewDec(75)},
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: otherValAddr.String(), Shares: math.LegacyNewDec(100)},
				}, nil)
				stakingKeeper.EXPECT().GetValidator(ctx, missingValAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetValidator(ctx, inactiveValAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Unbonding, Jailed: true, Tokens: math.NewInt(1_000_000)}, nil,
				)
				stakingKeeper.EXPECT().GetValidator(ctx, otherValAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Bonded, Tokens: math.NewInt(1_000_000)}, nil,
				)
			},
		},
		{
			name: "should fail - delegator to jailed unbonding validator with positive tokens",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: otherValAddr.String(), Shares: math.LegacyNewDec(100)},
				}, nil)
				stakingKeeper.EXPECT().GetValidator(ctx, otherValAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Unbonding, Jailed: true, Tokens: math.NewInt(1_000_000)}, nil,
				)
			},
			expectedErr: types.ErrVoterHasNoStake,
		},
		{
			name: "should fail - delegator to zero-token validator",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: otherValAddr.String(), Shares: math.LegacyNewDec(100)},
				}, nil)
				stakingKeeper.EXPECT().GetValidator(ctx, otherValAddr).Return(
					stakingtypes.Validator{Status: stakingtypes.Bonded, Tokens: math.ZeroInt()}, nil,
				)
			},
			expectedErr: types.ErrVoterHasNoStake,
		},
		{
			name: "should fail - delegator with zero shares",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: otherValAddr.String(), Shares: math.LegacyZeroDec()},
				}, nil)
			},
			expectedErr: types.ErrVoterHasNoStake,
		},
		{
			name: "should fail - orphaned delegation to missing validator",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: otherValAddr.String(), Shares: math.LegacyNewDec(100)},
				}, nil)
				stakingKeeper.EXPECT().GetValidator(ctx, otherValAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
			},
			expectedErr: types.ErrVoterHasNoStake,
		},
		{
			name: "should fail - invalid validator address in delegation",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: "invalid-val-addr", Shares: math.LegacyNewDec(100)},
				}, nil)
			},
			expectedErrContains: "decoding bech32 failed",
		},
		{
			name: "should fail - unexpected GetValidator store error",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, storeErr)
			},
			expectedErr: storeErr,
		},
		{
			name: "should fail - unexpected GetAllDelegatorDelegations store error",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return(nil, storeErr)
			},
			expectedErr: storeErr,
		},
		{
			name: "should fail - unexpected delegated GetValidator store error",
			stakingMocks: func(ctx sdk.Context, stakingKeeper *testutil.MockStakingKeeper) {
				stakingKeeper.EXPECT().GetValidator(ctx, valAddr).Return(stakingtypes.Validator{}, stakingtypes.ErrNoValidatorFound)
				stakingKeeper.EXPECT().GetAllDelegatorDelegations(ctx, voterAddr).Return([]stakingtypes.Delegation{
					{DelegatorAddress: voterAddr.String(), ValidatorAddress: otherValAddr.String(), Shares: math.LegacyNewDec(100)},
				}, nil)
				stakingKeeper.EXPECT().GetValidator(ctx, otherValAddr).Return(stakingtypes.Validator{}, storeErr)
			},
			expectedErr: storeErr,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			poaKeeper, ctx := setupPoaKeeper(t, tc.stakingMocks, func(_ sdk.Context, _ *testutil.MockBankKeeper) {})
			hooks := poaKeeper.Hooks()

			err := hooks.AfterProposalVote(ctx, 1, voterAddr)
			switch {
			case tc.expectedErr != nil:
				require.ErrorIs(t, err, tc.expectedErr)
			case tc.expectedErrContains != "":
				require.ErrorContains(t, err, tc.expectedErrContains)
			default:
				require.NoError(t, err)
			}
		})
	}

	// Verify no-op hook methods return nil.
	poaKeeper, ctx := setupPoaKeeper(
		t,
		func(_ sdk.Context, _ *testutil.MockStakingKeeper) {},
		func(_ sdk.Context, _ *testutil.MockBankKeeper) {},
	)
	hooks := poaKeeper.Hooks()
	require.NoError(t, hooks.AfterProposalSubmission(ctx, 1))
	require.NoError(t, hooks.AfterProposalDeposit(ctx, 1, voterAddr))
	require.NoError(t, hooks.AfterProposalFailedMinDeposit(ctx, 1))
	require.NoError(t, hooks.AfterProposalVotingPeriodEnded(ctx, 1))
}
