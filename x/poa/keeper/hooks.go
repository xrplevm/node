package keeper

import (
	"bytes"
	"context"

	"cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/xrplevm/node/v12/x/poa/types"
)

var _ govtypes.GovHooks = Hooks{}

// Hooks wraps Keeper to implement govtypes.GovHooks.
type Hooks struct {
	k Keeper
}

// Hooks returns the governance hooks for x/poa.
func (k Keeper) Hooks() Hooks {
	return Hooks{k: k}
}

func (Hooks) AfterProposalSubmission(context.Context, uint64) error { return nil }
func (Hooks) AfterProposalDeposit(context.Context, uint64, sdk.AccAddress) error {
	return nil
}
func (Hooks) AfterProposalFailedMinDeposit(context.Context, uint64) error  { return nil }
func (Hooks) AfterProposalVotingPeriodEnded(context.Context, uint64) error { return nil }

func hasActiveStake(val stakingtypes.Validator) bool {
	return val.IsBonded() && !val.IsJailed() && val.Tokens.IsPositive()
}

// AfterProposalVote rejects votes from accounts that have no active stake.
func (h Hooks) AfterProposalVote(ctx context.Context, _ uint64, voterAddr sdk.AccAddress) error {
	val, err := h.k.sk.GetValidator(ctx, sdk.ValAddress(voterAddr))
	if err == nil && hasActiveStake(val) {
		return nil
	}
	if err != nil && !errors.IsOf(err, stakingtypes.ErrNoValidatorFound) {
		return err
	}

	delegations, err := h.k.sk.GetAllDelegatorDelegations(ctx, voterAddr)
	if err != nil {
		return err
	}
	for _, delegation := range delegations {
		if !delegation.Shares.IsPositive() {
			continue
		}
		valAddr, err := sdk.ValAddressFromBech32(delegation.GetValidatorAddr())
		if err != nil {
			return err
		}
		// Skip self-delegation; voterAddr was already checked as a validator above.
		if bytes.Equal(valAddr, voterAddr) {
			continue
		}
		delVal, err := h.k.sk.GetValidator(ctx, valAddr)
		if errors.IsOf(err, stakingtypes.ErrNoValidatorFound) {
			continue
		}
		if err != nil {
			return err
		}
		if hasActiveStake(delVal) {
			return nil
		}
	}

	return types.ErrVoterHasNoStake
}
