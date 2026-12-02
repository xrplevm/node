package keeper

import (
	"errors"
	"slices"

	"cosmossdk.io/collections"
	upgradetypes "cosmossdk.io/x/upgrade/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"

	"github.com/xrplevm/node/v12/x/fastupgrade/types"
)

// eligibleUpgradeMessage returns the proposal's upgrade message when the
// proposer is in params.Proposers, which allows nobody when it is empty, and
// the proposal holds exactly one MsgSoftwareUpgrade whose plan is valid and not
// below minPlanHeight, whose plan name is a vMAJOR.MINOR.PATCH (plus optional
// -<prerelease> when params.AllowPrereleases is true) release of the same major
// that comes after the last completed upgrade, and whose plan name has not
// already completed. The last completed upgrade is parsed with prereleases
// always allowed, as it is chain history, not a proposal. It returns nil when
// the proposal is not eligible.
func (k Keeper) eligibleUpgradeMessage(ctx sdk.Context, p govv1.Proposal, params types.Params, minPlanHeight int64) (*upgradetypes.MsgSoftwareUpgrade, error) {
	if !slices.Contains(params.Proposers, p.Proposer) {
		return nil, nil
	}
	if len(p.Messages) != 1 {
		return nil, nil
	}
	msg, ok := p.Messages[0].GetCachedValue().(*upgradetypes.MsgSoftwareUpgrade)
	if !ok {
		return nil, nil
	}
	// An invalid plan is not an error here: stock gov decides the proposal.
	//nolint:nilerr
	if msg.Plan.ValidateBasic() != nil {
		return nil, nil
	}
	// minPlanHeight is H-1 at timer start (so a plan that would expire before
	// the final check does not start a timer) and ctx.BlockHeight() at H-1.
	if msg.Plan.Height < minPlanHeight {
		return nil, nil
	}
	target, ok := types.ParseVersion(msg.Plan.Name, params.AllowPrereleases)
	if !ok {
		return nil, nil
	}
	lastName, _, err := k.upgrade.GetLastCompletedUpgrade(ctx)
	if err != nil {
		return nil, err
	}
	base, ok := types.ParseVersion(lastName, true)
	if !ok || !target.IsUpgradeOf(base) {
		return nil, nil
	}
	// Reject plan names that already ran: x/upgrade refuses to run the same
	// upgrade name twice, and GetDoneHeight returns 0 when it has not run.
	doneHeight, err := k.upgrade.GetDoneHeight(ctx, msg.Plan.Name)
	if err != nil {
		return nil, err
	}
	if doneHeight != 0 {
		return nil, nil
	}
	return msg, nil
}

// votingProposal returns the proposal when it exists and is in its voting period.
func (k Keeper) votingProposal(ctx sdk.Context, id uint64) (govv1.Proposal, bool, error) {
	p, err := k.gov.Proposals.Get(ctx, id)
	if errors.Is(err, collections.ErrNotFound) {
		return govv1.Proposal{}, false, nil
	}
	if err != nil {
		return govv1.Proposal{}, false, err
	}
	return p, p.Status == govv1.StatusVotingPeriod, nil
}

func (k Keeper) upgradePlanExists(ctx sdk.Context) (bool, error) {
	_, err := k.upgrade.GetUpgradePlan(ctx)
	if errors.Is(err, upgradetypes.ErrNoUpgradePlanFound) {
		return false, nil
	}
	return err == nil, err
}

// tallyCheck runs gov's stock Tally on a scratch copy of state that is never
// written back: Tally deletes every vote it counts. Relying on gov's own tally
// alone (with no extra bonded-stake floor) is intentional: validators are
// required to run Cosmovisor with the upgrade binary staged so every node
// switches automatically at H once gov's tally passes.
func (k Keeper) tallyCheck(ctx sdk.Context, p govv1.Proposal) (types.Reason, error) {
	cacheCtx, _ := ctx.CacheContext()
	passes, _, _, err := k.gov.Tally(cacheCtx, p)
	if err != nil {
		return "", err
	}
	if !passes {
		return types.ReasonGovTallyRejected, nil
	}
	return types.ReasonOK, nil
}
