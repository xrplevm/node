package keeper_test

import (
	"errors"
	"math"
	"strconv"
	"testing"
	"time"

	"cosmossdk.io/collections"
	collcodec "cosmossdk.io/collections/codec"
	upgradetypes "cosmossdk.io/x/upgrade/types"
	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/runtime"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/stretchr/testify/require"

	"github.com/xrplevm/node/v12/x/fastupgrade/types"
	poatypes "github.com/xrplevm/node/v12/x/poa/types"
)

// When all validators vote Yes, the block ends with a timer and one
// fastupgrade_started event. The start runs gov's tally, which deletes the
// votes it counts, so gov must still have every vote and the same tally after.
func TestKeeper_EndBlock_TimerStartKeepsVotesAndTally(t *testing.T) {
	f := newFixture(t)
	id := f.proposeUpgrade()
	f.votes(id, numValidators, yes())

	cacheCtx, _ := f.ctx.CacheContext()
	_, _, before, err := f.app.GovKeeper.Tally(cacheCtx, f.proposal(id))
	require.NoError(t, err)

	f.endBlock()

	timer, ok := f.timer()
	require.True(t, ok)
	require.Equal(t, types.Timer{ProposalId: id, UpgradeHeight: upgradeHeight}, timer)
	f.requireSingleEvent(types.EventTypeStarted, map[string]string{
		types.AttributeKeyProposalID:    firstProposalID,
		types.AttributeKeyPlanName:      targetVersion,
		types.AttributeKeyPlanInfo:      "info-" + targetVersion,
		types.AttributeKeyUpgradeHeight: upgradeHeightAttr,
	})

	require.Equal(t, numValidators, f.storedVotes(id))
	cacheCtx, _ = f.ctx.CacheContext()
	_, _, after, err := f.app.GovKeeper.Tally(cacheCtx, f.proposal(id))
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.Equal(t, tokens.MulRaw(numValidators).String(), after.YesCount)
}

func TestKeeper_EndBlock_GovTally(t *testing.T) {
	tt := []struct {
		name            string
		expedited       bool
		votes           func(f *fixture, id uint64)
		expectedStarted bool
	}{
		{
			name:  "should not start the timer - below gov quorum",
			votes: func(f *fixture, id uint64) { f.votes(id, 1, yes()) },
		},
		{
			name:            "should start the timer - gov tally passes",
			votes:           func(f *fixture, id uint64) { f.votes(id, 2, yes()) },
			expectedStarted: true,
		},
		{
			name: "should not start the timer - no votes reject gov tally",
			votes: func(f *fixture, id uint64) {
				f.votes(id, 2, yes())
				f.vote(id, f.vals[2], no())
				f.vote(id, f.vals[3], no())
			},
		},
		{
			name: "should not start the timer - veto rejects gov tally",
			votes: func(f *fixture, id uint64) {
				f.votes(id, 3, yes())
				f.vote(id, f.vals[3], veto())
				f.vote(id, f.vals[4], veto())
			},
		},
		{
			name: "should start the timer - abstain supplies quorum for yes",
			votes: func(f *fixture, id uint64) {
				f.vote(id, f.vals[0], yes())
				f.vote(id, f.vals[1], abstain())
			},
			expectedStarted: true,
		},
		{
			name:  "should not start the timer - all abstain rejects gov tally",
			votes: func(f *fixture, id uint64) { f.votes(id, 2, abstain()) },
		},
		{
			// 3/5 = 0.60 passes the regular 0.50 threshold, but fails gov's
			// 0.667 expedited threshold.
			name:      "should not start the timer - expedited fails expedited threshold",
			expedited: true,
			votes: func(f *fixture, id uint64) {
				f.votes(id, 3, yes())
				f.vote(id, f.vals[3], no())
				f.vote(id, f.vals[4], no())
			},
		},
		{
			name:      "should start the timer - expedited passes expedited threshold",
			expedited: true,
			votes: func(f *fixture, id uint64) {
				f.votes(id, 4, yes())
				f.vote(id, f.vals[4], no())
			},
			expectedStarted: true,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			var id uint64
			if tc.expedited {
				p, err := f.app.GovKeeper.SubmitProposal(f.ctx, []sdk.Msg{f.upgradeMsg(targetVersion)}, "", "title", "summary", f.other, true)
				require.NoError(t, err)
				require.NoError(t, f.app.GovKeeper.ActivateVotingPeriod(f.ctx, p))
				id = p.Id
			} else {
				id = f.proposeUpgrade()
			}

			tc.votes(f, id)
			beforeVotes := f.storedVotes(id)
			f.endBlock()

			f.requireStartOutcome(id, tc.expectedStarted)
			require.Equal(t, beforeVotes, f.storedVotes(id))
		})
	}
}

// Two active proposals compete on one poll block, and the newest ID is checked
// first. These are subtests and not a table: each case sets up the newer
// proposal in its own way, so a table would need a field that only one case
// uses for almost every step.
func TestKeeper_EndBlock_NewestCandidateDecides(t *testing.T) {
	t.Run("should start the timer for the newest - both are ready", func(t *testing.T) {
		f := newFixture(t)
		older := f.proposeUpgrade()
		newer := f.propose(f.upgradeMsg("v1.2.0"))
		f.votes(older, numValidators, yes())
		f.votes(newer, numValidators, yes())
		f.endBlock()
		timer, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, newer, timer.ProposalId)
		f.requireSingleEvent(types.EventTypeStarted, nil)
	})

	// The newer expedited proposal has an earlier VotingEndTime than the older
	// regular one. Sorting by proposal ID descending still picks the newer one.
	t.Run("should start the timer for the newest - newer expedited beats older regular", func(t *testing.T) {
		f := newFixture(t)
		older := f.proposeUpgrade()
		p, err := f.app.GovKeeper.SubmitProposal(f.ctx, []sdk.Msg{f.upgradeMsg("v1.2.0")}, "", "title", "summary", f.other, true)
		require.NoError(t, err)
		require.NoError(t, f.app.GovKeeper.ActivateVotingPeriod(f.ctx, p))
		newer := p.Id
		require.True(t, f.proposal(newer).VotingEndTime.Before(*f.proposal(older).VotingEndTime))

		f.votes(older, numValidators, yes())
		f.votes(newer, numValidators, yes())
		f.endBlock()
		timer, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, newer, timer.ProposalId)
		f.requireSingleEvent(types.EventTypeStarted, nil)
	})

	t.Run("should start the timer for the older - the newest fails gov tally", func(t *testing.T) {
		f := newFixture(t)
		older := f.proposeUpgrade()
		newer := f.propose(f.upgradeMsg("v1.2.0"))
		f.votes(older, numValidators, yes())
		f.votes(newer, 1, yes())
		f.endBlock()
		timer, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, older, timer.ProposalId)
		f.requireSingleEvent(types.EventTypeStarted, nil)
	})

	// The newest proposal could only drop at H-1, so the older one starts.
	t.Run("should start the timer for the older - the newest has a plan height below the final check", func(t *testing.T) {
		f := newFixture(t)
		older := f.proposeUpgrade()
		msg := f.upgradeMsg("v1.2.0")
		msg.Plan.Height = upgradeHeight - 2
		newer := f.propose(msg)
		f.votes(older, numValidators, yes())
		f.votes(newer, numValidators, yes())
		f.endBlock()
		timer, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, older, timer.ProposalId)
		f.requireSingleEvent(types.EventTypeStarted, nil)
	})

	// The newest proposal is due on this poll block, so gov handles it later
	// in EndBlock and the poll skips it in favor of the older candidate.
	t.Run("should start the timer for the older - the newest is due on this poll block", func(t *testing.T) {
		f := newFixture(t)
		older := f.proposeUpgrade()
		period := time.Second
		f.setGovParams(func(p *govv1.Params) { p.VotingPeriod = &period })
		newer := f.propose(f.upgradeMsg("v1.2.0"))
		f.votes(older, numValidators, yes())
		f.votes(newer, numValidators, yes())

		f.setBlock(f.ctx.BlockHeight(), *f.proposal(newer).VotingEndTime)
		f.endBlock()
		timer, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, older, timer.ProposalId)
		f.requireSingleEvent(types.EventTypeStarted, nil)
	})
}

// The checks of guards at the timer start, apart from gov's tally.
func TestKeeper_EndBlock_StartGuards(t *testing.T) {
	finalCheck := upgradeHeight - 1

	tt := []struct {
		name string
		// planHeight is the plan height of the proposal. The default is
		// originalHeight.
		planHeight int64
		// voters is how many validators vote Yes. The default is all of them.
		voters int
		// before runs after the votes, before EndBlock. It is optional.
		before          func(f *fixture, id uint64)
		expectedStarted bool
	}{
		{
			name: "should not start the timer - pending plan",
			before: func(f *fixture, _ uint64) {
				require.NoError(f.t, f.app.UpgradeKeeper.ScheduleUpgrade(f.ctx, upgradetypes.Plan{Name: "other", Height: 5000}))
			},
		},
		{
			name: "should not start the timer - natural deadline due",
			before: func(f *fixture, id uint64) {
				f.setBlock(f.ctx.BlockHeight(), *f.proposal(id).VotingEndTime)
			},
		},
		{
			name: "should not start the timer - proposer removed from the list",
			before: func(f *fixture, _ uint64) {
				f.setProposers(f.vals[0])
			},
		},
		{
			name:            "should start the timer - plan height is the final check",
			planHeight:      finalCheck,
			expectedStarted: true,
		},
		{
			name:       "should not start the timer - plan height below the final check",
			planHeight: finalCheck - 1,
		},
		{
			// The timelock does not fit above this poll block height, so
			// EndBlock fails before it looks at a proposal.
			name: "should not start the timer - upgrade height overflow",
			before: func(f *fixture, _ uint64) {
				pollHeight := math.MaxInt64 - (math.MaxInt64 % int64(types.DefaultPollIntervalBlocks))
				f.setBlock(pollHeight, f.ctx.BlockTime())
			},
		},
		{
			// The forced panic of FailureClearsOnlyTheTimer, here in a start
			// check. It has no timer to retract, so it emits nothing.
			name: "should not start the timer - panic when gov tally divides by zero shares",
			before: func(f *fixture, _ uint64) {
				require.NoError(f.t, f.app.PoaKeeper.ExecuteRemoveValidator(f.ctx, f.vals[0].String()))
			},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			msg := f.upgradeMsg(targetVersion)
			if tc.planHeight != 0 {
				msg.Plan.Height = tc.planHeight
			}
			if tc.voters == 0 {
				tc.voters = numValidators
			}

			id := f.propose(msg)
			f.votes(id, tc.voters, yes())
			if tc.before != nil {
				tc.before(f, id)
			}
			f.endBlock()

			f.requireStartOutcome(id, tc.expectedStarted)
			require.Equal(t, tc.voters, f.storedVotes(id))
		})
	}
}

// The whole successful path of one proposal, with gov running after the
// module as in the app. The vote must not close before H-1. At H-1 the
// module closes it, and gov passes the proposal in the same block and
// schedules the plan at H.
func TestKeeper_EndBlock_EarlyCloseExecutesInSameBlock(t *testing.T) {
	f := newFixture(t)
	id := f.proposeUpgrade()
	original := f.proposal(id)
	timer := f.startTimer(id)
	H := timer.UpgradeHeight

	// H-2, a wait block: nothing is touched.
	f.advanceTo(H - 2)
	f.fullEndBlock()
	_, ok := f.timer()
	require.True(t, ok)
	require.Zero(t, f.fastUpgradeEvents())
	require.True(t, f.queued(*original.VotingEndTime, id))

	// H-1, the final check.
	f.nextBlock()
	require.Equal(t, H-1, f.ctx.BlockHeight())
	f.fullEndBlock()

	// The module removed the timer and announced the early close.
	_, ok = f.timer()
	require.False(t, ok)
	f.requireSingleEvent(types.EventTypeEarlyClose, map[string]string{
		types.AttributeKeyProposalID:    firstProposalID,
		types.AttributeKeyPlanName:      targetVersion,
		types.AttributeKeyUpgradeHeight: upgradeHeightAttr,
	})

	// Gov passed the proposal in this block, with the new end time, the plan
	// height H, and all the votes. Its queue key is gone.
	p := f.proposal(id)
	require.Equal(t, govv1.StatusPassed, p.Status)
	require.Equal(t, f.ctx.BlockTime(), *p.VotingEndTime)
	require.Equal(t, H, f.planHeight(p))
	require.Equal(t, tokens.MulRaw(numValidators).String(), p.FinalTallyResult.YesCount)
	require.False(t, f.queued(*original.VotingEndTime, id))
	require.False(t, f.queued(f.ctx.BlockTime(), id))

	// x/upgrade has the plan at H. Only the height changed.
	plan, err := f.app.UpgradeKeeper.GetUpgradePlan(f.ctx)
	require.NoError(t, err)
	require.Equal(t, upgradetypes.Plan{Name: targetVersion, Height: H, Info: "info-" + targetVersion}, plan)
}

// A No vote during the timelock does not stop the early close while gov's
// tally still passes.
func TestKeeper_EndBlock_NoVoteWhileTallyPassesStillClosesEarly(t *testing.T) {
	f := newFixture(t)
	id := f.proposeUpgrade()
	timer := f.startTimer(id)

	f.nextBlock()
	f.vote(id, f.vals[0], no())

	f.advanceTo(timer.UpgradeHeight - 1)
	f.fullEndBlock()

	f.requireSingleEvent(types.EventTypeEarlyClose, nil)
	p := f.proposal(id)
	require.Equal(t, govv1.StatusPassed, p.Status)
	require.Equal(t, timer.UpgradeHeight, f.planHeight(p))
}

// Gov changes timelock_blocks while a timer runs. The new timelock must not
// move the H of that timer.
func TestKeeper_EndBlock_TimelockUpdateDuringTimer(t *testing.T) {
	f := newFixture(t)
	id := f.proposeUpgrade()
	timer := f.startTimer(id)

	// The next block has a timelock of 10. The timer keeps its H.
	f.nextBlock()
	f.setParams(true, 10)
	f.endBlock()
	unchanged, ok := f.timer()
	require.True(t, ok)
	require.Equal(t, timer, unchanged)

	// The final check runs at the original H-1 and closes the vote.
	f.advanceTo(timer.UpgradeHeight - 1)
	f.fullEndBlock()
	f.requireSingleEvent(types.EventTypeEarlyClose, map[string]string{
		types.AttributeKeyProposalID:    firstProposalID,
		types.AttributeKeyUpgradeHeight: upgradeHeightAttr,
	})
	require.Equal(t, govv1.StatusPassed, f.proposal(id).Status)
}

// Something changes during the timelock, so the final check at H-1 must drop
// the timer. A drop leaves the proposal as it was: the stock gov vote goes on
// with the original plan height and deadline.
func TestKeeper_EndBlock_FinalCheckDropsKeepOriginalProposal(t *testing.T) {
	tt := []struct {
		name           string
		expectedReason string
		// setup runs before the proposal is submitted. It is optional.
		setup func(f *fixture)
		// propose submits the proposal under test. Defaults to proposeUpgrade.
		propose func(f *fixture) uint64
		// during runs after the timer started, before H-1.
		during func(f *fixture, id uint64)
		// atFinal runs in the H-1 block before EndBlock. It is optional.
		atFinal func(f *fixture, id uint64)
	}{
		{
			name:           "should drop the timer - vote changes reject gov tally",
			expectedReason: "gov_tally_rejected",
			during: func(f *fixture, id uint64) {
				f.vote(id, f.vals[0], no())
				f.vote(id, f.vals[1], no())
				f.vote(id, f.vals[2], no())
			},
		},
		{
			name:           "should drop the timer - gov threshold raised above yes share",
			expectedReason: "gov_tally_rejected",
			during: func(f *fixture, id uint64) {
				f.vote(id, f.vals[0], no())
				f.setGovParams(func(p *govv1.Params) { p.Threshold = "0.9" })
			},
		},
		{
			name:           "should drop the timer - another upgrade completed",
			expectedReason: "not_eligible",
			during: func(f *fixture, _ uint64) {
				f.applyUpgrade("v1.3.0")
			},
		},
		{
			name:           "should drop the timer - proposer removed from the list",
			expectedReason: "not_eligible",
			during: func(f *fixture, _ uint64) {
				f.setProposers(f.vals[0])
			},
		},
		{
			name:           "should drop the timer - allow_prereleases disabled",
			expectedReason: "not_eligible",
			setup: func(f *fixture) {
				params, err := f.k.Params.Get(f.ctx)
				require.NoError(f.t, err)
				params.AllowPrereleases = true
				require.NoError(f.t, f.k.SetParams(f.ctx, params))
			},
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.1.0-rc.1"))
			},
			during: func(f *fixture, _ uint64) {
				params, err := f.k.Params.Get(f.ctx)
				require.NoError(f.t, err)
				params.AllowPrereleases = false
				require.NoError(f.t, f.k.SetParams(f.ctx, params))
			},
		},
		{
			name:           "should drop the timer - plan pending",
			expectedReason: "plan_pending",
			during: func(f *fixture, _ uint64) {
				require.NoError(f.t, f.app.UpgradeKeeper.ScheduleUpgrade(f.ctx, upgradetypes.Plan{Name: "other", Height: 5000}))
			},
		},
		{
			// The veto is 3 of 8 stakes, 0.375: above gov's veto threshold
			// of 0.334, so gov would reject it.
			name:           "should drop the timer - delegator vetoes",
			expectedReason: "gov_tally_rejected",
			during: func(f *fixture, id uint64) {
				f.delegate(f.other, f.vals[0], tokens.MulRaw(3))
				f.vote(id, f.other, veto())
			},
		},
		{
			// The proposal's own deadline wins over the postponement.
			name:           "should drop the timer - natural deadline due and another proposal due",
			expectedReason: "natural_deadline",
			during: func(f *fixture, _ uint64) {
				period := time.Second
				f.setGovParams(func(p *govv1.Params) { p.VotingPeriod = &period })
				f.propose(f.upgradeMsg("v2.0.0"))
			},
			atFinal: func(f *fixture, id uint64) {
				f.setBlock(f.ctx.BlockHeight(), *f.proposal(id).VotingEndTime)
			},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.setup != nil {
				tc.setup(f)
			}
			propose := tc.propose
			if propose == nil {
				propose = (*fixture).proposeUpgrade
			}
			id := propose(f)
			timer := f.startTimer(id)
			original := f.proposal(id)

			// A wait block with the change of the case. The timer stays:
			// only the final check decides.
			f.nextBlock()
			tc.during(f, id)
			votes := f.storedVotes(id)
			f.endBlock()
			_, ok := f.timer()
			require.True(t, ok)

			// H-1, the final check: the module drops the timer.
			f.advanceTo(timer.UpgradeHeight - 1)
			if tc.atFinal != nil {
				tc.atFinal(f, id)
			}
			f.endBlock()
			f.requireDropped(timer, tc.expectedReason)

			// The proposal is untouched: every field, the plan height, the
			// queue key, and the votes.
			p := f.proposal(id)
			require.Equal(t, original, p)
			require.Equal(t, originalHeight, f.planHeight(p))
			require.True(t, f.queued(*original.VotingEndTime, id))
			require.Equal(t, votes, f.storedVotes(id))
		})
	}
}

// The proposal's own deadline arrives in block H-1, the block of the final
// check. The deadline wins: the module drops the timer, and gov passes the
// proposal in the same block with the original plan height.
func TestKeeper_EndBlock_NaturalDeadlineAtFinalCheckUsesOriginalHeight(t *testing.T) {
	f := newFixture(t)
	id := f.proposeUpgrade()
	timer := f.startTimer(id)

	// H-1, and the block time is the deadline of the proposal.
	f.advanceTo(timer.UpgradeHeight - 1)
	f.setBlock(f.ctx.BlockHeight(), *f.proposal(id).VotingEndTime)
	f.fullEndBlock()

	// The module dropped the timer and did not close the vote early.
	f.requireDropped(timer, "natural_deadline")

	// Gov passed the proposal, and x/upgrade has the plan at the original
	// height, not at H.
	p := f.proposal(id)
	require.Equal(t, govv1.StatusPassed, p.Status)
	plan, err := f.app.UpgradeKeeper.GetUpgradePlan(f.ctx)
	require.NoError(t, err)
	require.Equal(t, originalHeight, plan.Height)
}

// The four conditions that the module checks in every block, not only at
// H-1. Each one drops the timer in the block where it becomes true.
func TestKeeper_EndBlock_TimerDropped(t *testing.T) {
	tt := []struct {
		name           string
		expectedReason string
		// during runs in the block after the timer started.
		during func(f *fixture, id uint64, timer types.Timer)
	}{
		{
			name:           "should drop the timer - module disabled",
			expectedReason: "disabled",
			during: func(f *fixture, _ uint64, _ types.Timer) {
				f.setParams(false, 150)
			},
		},
		{
			name:           "should drop the timer - proposal canceled",
			expectedReason: "not_voting",
			during: func(f *fixture, id uint64, _ types.Timer) {
				require.NoError(f.t, f.app.GovKeeper.CancelProposal(f.ctx, id, f.other.String()))
			},
		},
		{
			name:           "should drop the timer - final check block missed",
			expectedReason: "missed_window",
			during: func(f *fixture, _ uint64, timer types.Timer) {
				f.setBlock(timer.UpgradeHeight, f.ctx.BlockTime())
			},
		},
		{
			// The module runs before gov, so it sees the deadline in the
			// block where gov ends the vote.
			name:           "should drop the timer - deadline before the final check",
			expectedReason: "natural_deadline",
			during: func(f *fixture, id uint64, _ types.Timer) {
				f.setBlock(f.ctx.BlockHeight(), *f.proposal(id).VotingEndTime)
			},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.proposeUpgrade()
			timer := f.startTimer(id)

			f.nextBlock()
			tc.during(f, id, timer)
			f.endBlock()

			f.requireDropped(timer, tc.expectedReason)

			// The drop is final: the next block has no second event and
			// no new timer.
			f.nextBlock()
			f.endBlock()
			require.Zero(t, f.fastUpgradeEvents())
		})
	}
}

// failingEncode is a proposal codec that reads but cannot store.
type failingEncode struct {
	collcodec.ValueCodec[govv1.Proposal]
}

func (failingEncode) Encode(govv1.Proposal) ([]byte, error) {
	return nil, errors.New("encode failed")
}

// The module's own code fails at the final check. EndBlock must not halt the
// chain: it returns nil, drops only the timer, and discards the work of the
// block, so the proposal stays as it was.
//
// Both failures are forced on purpose. The code under test exists for
// failures that nobody foresaw, so the test has to make one.
func TestKeeper_EndBlock_FailureClearsOnlyTheTimer(t *testing.T) {
	tt := []struct {
		name    string
		failure func(f *fixture)
	}{
		{
			// A panic in gov's code, and a state of the fixture only. Its
			// validators have MinSelfDelegation 0, so a removed one stays
			// bonded with zero shares until staking's EndBlocker, and gov's
			// Tally divides by those shares. With MinSelfDelegation 1, as
			// x/poa sets it, staking jails the removed validator and the
			// tally does not see it.
			name: "should drop the timer - panic when gov tally divides by zero shares",
			failure: func(f *fixture) {
				require.NoError(f.t, f.app.PoaKeeper.ExecuteRemoveValidator(f.ctx, f.vals[0].String()))
			},
		},
		{
			// An error after a write. Gov's SetProposal fails after
			// endVotingNow removed the queue key. The proposal is still
			// queued only because the module discards the scratch copy.
			name: "should drop the timer - error after a gov write, the proposal cannot be stored",
			failure: func(f *fixture) {
				sb := collections.NewSchemaBuilder(runtime.NewKVStoreService(f.app.GetKey(govtypes.StoreKey)))
				f.app.GovKeeper.Proposals = collections.NewMap(sb, govtypes.ProposalsKeyPrefix, "proposals", collections.Uint64Key,
					collcodec.ValueCodec[govv1.Proposal](failingEncode{codec.CollValue[govv1.Proposal](f.app.AppCodec())}))
			},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.proposeUpgrade()
			timer := f.startTimer(id)
			original := f.proposal(id)

			// H-1, the final check, with the failure in place.
			f.advanceTo(timer.UpgradeHeight - 1)
			tc.failure(f)

			// endBlock requires that EndBlock returns nil, and a panic
			// would fail the test: the chain does not halt.
			f.endBlock()

			// Only the timer is gone. The proposal is as it was before
			// the block.
			f.requireDropped(timer, "internal_error")
			require.Equal(t, original, f.proposal(id))
			require.True(t, f.queued(*original.VotingEndTime, id))
		})
	}
}

func TestKeeper_EndBlock_Eligibility(t *testing.T) {
	tt := []struct {
		name string
		// setup runs before the proposal. It is optional.
		setup func(f *fixture)
		// propose submits the proposal. The default is f.proposeUpgrade().
		propose func(f *fixture) uint64
		// noBaseVersion uses a fixture with the module enabled and no completed
		// upgrade.
		noBaseVersion   bool
		expectedStarted bool
	}{
		{
			name: "should not start the timer - module disabled",
			setup: func(f *fixture) {
				f.setParams(false, 150)
			},
		},
		{
			// f.other submits the proposals of the fixture.
			name:            "should start the timer - proposer is the second in the list",
			setup:           func(f *fixture) { f.setProposers(f.vals[0], f.other) },
			expectedStarted: true,
		},
		{
			name:  "should not start the timer - empty proposers list",
			setup: func(f *fixture) { f.setProposers() },
		},
		{
			name:          "should not start the timer - no completed upgrade",
			noBaseVersion: true,
		},
		{
			name: "should not start the timer - two messages",
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg(targetVersion), f.upgradeMsg("v1.2.0"))
			},
		},
		{
			name: "should not start the timer - not an upgrade message",
			propose: func(f *fixture) uint64 {
				return f.propose(&types.MsgUpdateParams{Authority: f.govAddr, Params: types.DefaultParams()})
			},
		},
		{
			name: "should not start the timer - major bump",
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v2.0.0"))
			},
		},
		{
			name: "should start the timer - patch after the stable base",
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.0.1"))
			},
			expectedStarted: true,
		},
		{
			name: "should not start the timer - non-strict name",
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.01.0"))
			},
		},
		{
			name:          "should not start the timer - already completed name",
			setup:         func(f *fixture) { f.completeUpgrades(targetVersion, baseVersion) },
			noBaseVersion: true,
		},
		{
			// v1.0.0 and then v1.1.0 ran, so the base version is v1.1.0.
			name:  "should start the timer - later release of the last completed upgrade",
			setup: func(f *fixture) { f.completeUpgrades(baseVersion, targetVersion) },
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.2.0"))
			},
			noBaseVersion:   true,
			expectedStarted: true,
		},
		{
			name:  "should start the timer - patch after the last completed upgrade",
			setup: func(f *fixture) { f.completeUpgrades(baseVersion, targetVersion) },
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.1.5"))
			},
			noBaseVersion:   true,
			expectedStarted: true,
		},
		{
			name:          "should not start the timer - latest upgrade name is not a version",
			setup:         func(f *fixture) { f.completeUpgrades(baseVersion, "hotfix") },
			noBaseVersion: true,
		},
		{
			name: "should start the timer - later minor with patch",
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.3.7"))
			},
			expectedStarted: true,
		},
		{
			name: "should not start the timer - plan fails validation",
			propose: func(f *fixture) uint64 {
				msg := f.upgradeMsg(targetVersion)
				msg.Plan.Time = f.ctx.BlockTime().Add(time.Hour)
				return f.propose(msg)
			},
		},
		{
			name: "should start the timer - allow_prereleases allows rc of a later minor",
			setup: func(f *fixture) {
				params, err := f.k.Params.Get(f.ctx)
				require.NoError(f.t, err)
				params.AllowPrereleases = true
				require.NoError(f.t, f.k.SetParams(f.ctx, params))
			},
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.1.0-rc.1"))
			},
			expectedStarted: true,
		},
		{
			name: "should start the timer - allow_prereleases allows rc to next rc on same minor",
			setup: func(f *fixture) {
				f.completeUpgrades(baseVersion, "v1.1.0-rc.1")
				params, err := f.k.Params.Get(f.ctx)
				require.NoError(f.t, err)
				params.AllowPrereleases = true
				require.NoError(f.t, f.k.SetParams(f.ctx, params))
			},
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.1.0-rc.2"))
			},
			noBaseVersion:   true,
			expectedStarted: true,
		},
		{
			name: "should start the timer - allow_prereleases allows rc to final on same minor",
			setup: func(f *fixture) {
				f.completeUpgrades(baseVersion, "v1.1.0-rc.2")
				params, err := f.k.Params.Get(f.ctx)
				require.NoError(f.t, err)
				params.AllowPrereleases = true
				require.NoError(f.t, f.k.SetParams(f.ctx, params))
			},
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg(targetVersion))
			},
			noBaseVersion:   true,
			expectedStarted: true,
		},
		{
			name: "should not start the timer - allow_prereleases still rejects major rc",
			setup: func(f *fixture) {
				params, err := f.k.Params.Get(f.ctx)
				require.NoError(f.t, err)
				params.AllowPrereleases = true
				require.NoError(f.t, f.k.SetParams(f.ctx, params))
			},
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v2.0.0-rc.1"))
			},
		},
		{
			name: "should start the timer - allow_prereleases allows patch rc after the stable base",
			setup: func(f *fixture) {
				params, err := f.k.Params.Get(f.ctx)
				require.NoError(f.t, err)
				params.AllowPrereleases = true
				require.NoError(f.t, f.k.SetParams(f.ctx, params))
			},
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.0.1-rc.1"))
			},
			expectedStarted: true,
		},
		{
			name:  "should not start the timer - lower patch than a prerelease base",
			setup: func(f *fixture) { f.completeUpgrades(baseVersion, "v1.1.2-rc.1") },
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.1.1"))
			},
			noBaseVersion: true,
		},
		{
			// v1.1.0-rc.2 ran before v1.1.0-rc.1, so the base version is
			// v1.1.0-rc.1 and only the done height rejects v1.1.0-rc.2.
			name: "should not start the timer - allow_prereleases still rejects already completed rc",
			setup: func(f *fixture) {
				f.completeUpgrades(baseVersion, "v1.1.0-rc.2", "v1.1.0-rc.1")
				params, err := f.k.Params.Get(f.ctx)
				require.NoError(f.t, err)
				params.AllowPrereleases = true
				require.NoError(f.t, f.k.SetParams(f.ctx, params))
			},
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.1.0-rc.2"))
			},
			noBaseVersion: true,
		},
		{
			name: "should not start the timer - prerelease plan while allow_prereleases is off",
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.1.0-rc.1"))
			},
		},
		{
			name:  "should start the timer - allow_prereleases off, next minor after a prerelease base",
			setup: func(f *fixture) { f.completeUpgrades(baseVersion, "v1.1.0-rc.1") },
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.2.0"))
			},
			noBaseVersion:   true,
			expectedStarted: true,
		},
		{
			name:  "should start the timer - allow_prereleases off, final after a prerelease base",
			setup: func(f *fixture) { f.completeUpgrades(baseVersion, "v1.1.0-rc.1") },
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg(targetVersion))
			},
			noBaseVersion:   true,
			expectedStarted: true,
		},
		{
			name: "should not start the timer - allow_prereleases rejects an earlier rc than the base",
			setup: func(f *fixture) {
				f.completeUpgrades(baseVersion, "v1.1.0-rc.2")
				params, err := f.k.Params.Get(f.ctx)
				require.NoError(f.t, err)
				params.AllowPrereleases = true
				require.NoError(f.t, f.k.SetParams(f.ctx, params))
			},
			propose: func(f *fixture) uint64 {
				return f.propose(f.upgradeMsg("v1.1.0-rc.1"))
			},
			noBaseVersion: true,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			var f *fixture
			if tc.noBaseVersion {
				f = newFixtureWithoutBaseVersion(t)
			} else {
				f = newFixture(t)
			}
			if tc.setup != nil {
				tc.setup(f)
			}
			if tc.propose == nil {
				tc.propose = (*fixture).proposeUpgrade
			}

			id := tc.propose(f)
			f.votes(id, numValidators, yes())
			f.endBlock()

			f.requireStartOutcome(id, tc.expectedStarted)
		})
	}
}

func TestKeeper_EndBlock_Polling(t *testing.T) {
	t.Run("should start only on poll blocks without new votes", func(t *testing.T) {
		f := newFixture(t)
		f.nextBlock() // height 101: not a multiple of 50
		id := f.proposeUpgrade()
		f.votes(id, numValidators, yes())

		f.endBlock()
		f.requireStartOutcome(id, false)

		// Advance to height 150 with no new votes: the timer starts there.
		f.advanceTo(150)
		f.endBlock()
		timer, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, types.Timer{ProposalId: id, UpgradeHeight: 150 + int64(types.DefaultTimelockBlocks)}, timer)
		f.requireSingleEvent(types.EventTypeStarted, map[string]string{
			types.AttributeKeyProposalID: firstProposalID,
		})
	})

	t.Run("should apply updated poll_interval_blocks on subsequent blocks", func(t *testing.T) {
		f := newFixture(t)
		params, err := f.k.Params.Get(f.ctx)
		require.NoError(t, err)
		params.PollIntervalBlocks = 7
		require.NoError(t, f.k.SetParams(f.ctx, params))

		f.advanceTo(104) // 104 % 7 == 6
		id := f.proposeUpgrade()
		f.votes(id, numValidators, yes())
		f.endBlock()
		f.requireStartOutcome(id, false)

		f.nextBlock() // 105 % 7 == 0
		f.endBlock()
		timer, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, types.Timer{ProposalId: id, UpgradeHeight: 105 + int64(types.DefaultTimelockBlocks)}, timer)
	})

	t.Run("should not replace a running timer on a poll block", func(t *testing.T) {
		f := newFixture(t)
		first := f.proposeUpgrade()
		timer := f.startTimer(first)

		f.advanceTo(150) // next poll block, still before H-1 (249)
		second := f.propose(f.upgradeMsg("v1.2.0"))
		f.votes(second, numValidators, yes())
		f.endBlock()

		got, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, timer, got)
		require.Zero(t, f.fastUpgradeEvents())
	})

	t.Run("should start automatically once a pending plan clears", func(t *testing.T) {
		f := newFixture(t)
		require.NoError(t, f.app.UpgradeKeeper.ScheduleUpgrade(f.ctx, upgradetypes.Plan{Name: "other", Height: 5000}))
		id := f.proposeUpgrade()
		f.votes(id, numValidators, yes())

		f.endBlock()
		f.requireStartOutcome(id, false)

		// Clearing the pending plan allows the next poll block to start the
		// timer without a validator re-voting.
		require.NoError(t, f.app.UpgradeKeeper.ClearUpgradePlan(f.ctx))
		f.advanceTo(150)
		f.endBlock()
		timer, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, types.Timer{ProposalId: id, UpgradeHeight: 150 + int64(types.DefaultTimelockBlocks)}, timer)
	})

	t.Run("should skip an undecodable active proposal without blocking a valid one", func(t *testing.T) {
		f := newFixture(t)
		valid := f.proposeUpgrade()
		f.votes(valid, numValidators, yes())

		// Insert a higher-ID active proposal whose stored bytes cannot decode.
		corruptID := valid + 1
		futureEnd := f.ctx.BlockTime().Add(time.Hour)
		require.NoError(t, f.app.GovKeeper.ActiveProposalsQueue.Set(f.ctx, collections.Join(futureEnd, corruptID), corruptID))
		store := f.ctx.KVStore(f.app.GetKey(govtypes.StoreKey))
		key, err := collections.EncodeKeyWithPrefix(govtypes.ProposalsKeyPrefix, collections.Uint64Key, corruptID)
		require.NoError(t, err)
		store.Set(key, []byte{0xff, 0xff, 0xff})

		f.endBlock()
		timer, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, types.Timer{ProposalId: valid, UpgradeHeight: upgradeHeight}, timer)
		f.requireSingleEvent(types.EventTypeStarted, map[string]string{
			types.AttributeKeyProposalID: strconv.FormatUint(valid, 10),
		})
	})

	t.Run("should start on the next poll block after allow_prereleases is enabled", func(t *testing.T) {
		f := newFixture(t)
		id := f.propose(f.upgradeMsg("v1.1.0-rc.1"))
		f.votes(id, numValidators, yes())

		f.endBlock()
		f.requireStartOutcome(id, false)

		f.nextBlock()
		params, err := f.k.Params.Get(f.ctx)
		require.NoError(t, err)
		params.AllowPrereleases = true
		require.NoError(t, f.k.SetParams(f.ctx, params))

		f.advanceTo(150)
		f.endBlock()
		timer, ok := f.timer()
		require.True(t, ok)
		require.Equal(t, types.Timer{ProposalId: id, UpgradeHeight: 150 + int64(types.DefaultTimelockBlocks)}, timer)
		f.requireSingleEvent(types.EventTypeStarted, map[string]string{
			types.AttributeKeyProposalID: strconv.FormatUint(id, 10),
		})
	})
}

// An expedited proposal that becomes regular loses its timer at the
// expedited deadline. Gov deleted its votes, so new Yes votes start a new
// timer on the next poll block, and the vote closes early at the new H-1.
func TestKeeper_EndBlock_ExpeditedConvertedToRegularDuringTimer(t *testing.T) {
	f := newFixture(t)

	// An expedited proposal with all Yes votes: a timer starts.
	p, err := f.app.GovKeeper.SubmitProposal(f.ctx, []sdk.Msg{f.upgradeMsg(targetVersion)}, "", "title", "summary", f.other, true)
	require.NoError(t, err)
	require.NoError(t, f.app.GovKeeper.ActivateVotingPeriod(f.ctx, p))
	id := p.Id
	first := f.startTimer(id)

	// Two validators change to No. Yes is 3 of 5, 0.6: below gov's
	// expedited threshold of 0.667. This is a wait block, so nothing
	// happens yet.
	f.nextBlock()
	f.vote(id, f.vals[0], no())
	f.vote(id, f.vals[1], no())
	f.fullEndBlock()

	// The expedited deadline comes before H-1. The module drops the timer,
	// and gov's expedited tally fails in the same block.
	f.nextBlock()
	expeditedEnd := *f.proposal(id).VotingEndTime
	f.setBlock(f.ctx.BlockHeight(), expeditedEnd)
	f.fullEndBlock()
	f.requireDropped(first, "natural_deadline")

	// Gov made the proposal regular, with a later deadline and no votes.
	converted := f.proposal(id)
	require.False(t, converted.Expedited)
	require.Equal(t, govv1.StatusVotingPeriod, converted.Status)
	require.True(t, converted.VotingEndTime.After(expeditedEnd))
	require.Zero(t, f.storedVotes(id))

	// All validators vote Yes again on a non-poll block: no timer yet.
	f.nextBlock()
	f.votes(id, numValidators, yes())
	f.endBlock()
	f.requireStartOutcome(id, false)

	// On the next poll block a new timer starts, and its H counts from there.
	f.advanceTo(150)
	f.endBlock()
	second, ok := f.timer()
	require.True(t, ok)
	require.Equal(t, int64(150)+150, second.UpgradeHeight)

	// The new H-1, the final check.
	f.advanceTo(second.UpgradeHeight - 1)
	f.fullEndBlock()

	// The vote closed early. Gov passed the proposal with the new H, and
	// its queue key at the regular deadline is gone.
	f.requireSingleEvent(types.EventTypeEarlyClose, nil)
	passed := f.proposal(id)
	require.Equal(t, govv1.StatusPassed, passed.Status)
	require.Equal(t, second.UpgradeHeight, f.planHeight(passed))
	require.False(t, f.queued(*converted.VotingEndTime, id))
}

// Another proposal ends in block H-1. Gov executes it before it tallies
// ours, so gov's result could differ from the module's check. The module
// must not close the vote there: it moves H later by postpone_blocks and
// closes the vote at the new H-1.
func TestKeeper_EndBlock_OtherProposalDueAtFinalCheckPostponesTimer(t *testing.T) {
	const postponeBlocks = 7

	// The upgrade proposal gets its timer.
	f := newFixture(t)
	params, err := f.k.Params.Get(f.ctx)
	require.NoError(t, err)
	params.PostponeBlocks = postponeBlocks
	require.NoError(t, f.k.SetParams(f.ctx, params))
	id := f.proposeUpgrade()
	timer := f.startTimer(id)
	original := f.proposal(id)

	// A second proposal removes a validator, and its voting period ends in
	// block H-1. Blocks are one second apart. The millisecond puts the
	// deadline inside that second and not on its edge.
	finalCheck := timer.UpgradeHeight - 1
	period := time.Duration(finalCheck-f.ctx.BlockHeight())*time.Second - time.Millisecond
	f.setGovParams(func(p *govv1.Params) { p.VotingPeriod = &period })
	removal := f.propose(&poatypes.MsgRemoveValidator{Authority: f.govAddr, ValidatorAddress: f.vals[4].String()})
	f.votes(removal, numValidators, yes())

	// H-1: the module runs, then gov. Staking's EndBlocker runs after gov
	// on a chain, and it takes the removed validator out of the set.
	f.advanceTo(finalCheck)
	f.fullEndBlock()
	_, err = f.app.StakingKeeper.EndBlocker(f.ctx)
	require.NoError(t, err)

	// The module moved H and announced it. Gov executed the removal, and
	// the upgrade proposal is untouched.
	H := timer.UpgradeHeight + postponeBlocks
	postponedHeightAttr := strconv.FormatInt(H, 10)
	f.requireSingleEvent(types.EventTypePostponed, map[string]string{
		types.AttributeKeyProposalID:    firstProposalID,
		types.AttributeKeyUpgradeHeight: postponedHeightAttr,
	})
	postponed, ok := f.timer()
	require.True(t, ok)
	require.Equal(t, types.Timer{ProposalId: id, UpgradeHeight: H}, postponed)
	require.Equal(t, govv1.StatusPassed, f.proposal(removal).Status)
	require.Equal(t, original, f.proposal(id))

	// The new H-1: no other proposal ends here, so the vote closes early
	// with the new H.
	f.advanceTo(H - 1)
	f.fullEndBlock()
	f.requireSingleEvent(types.EventTypeEarlyClose, map[string]string{types.AttributeKeyUpgradeHeight: postponedHeightAttr})
	p := f.proposal(id)
	require.Equal(t, govv1.StatusPassed, p.Status)
	require.Equal(t, H, f.planHeight(p))
}

// Postponing H-1 past the proposal's original plan height drops the timer at
// the postponed final check with not_eligible, leaving the proposal untouched.
func TestKeeper_EndBlock_PostponedPastOriginalPlanHeightDrops(t *testing.T) {
	f := newFixture(t)
	msg := f.upgradeMsg(targetVersion)
	msg.Plan.Height = upgradeHeight - 1
	id := f.propose(msg)
	timer := f.startTimer(id)
	original := f.proposal(id)

	finalCheck := timer.UpgradeHeight - 1
	period := time.Duration(finalCheck-f.ctx.BlockHeight())*time.Second - time.Millisecond
	f.setGovParams(func(p *govv1.Params) { p.VotingPeriod = &period })
	f.propose(f.upgradeMsg("v2.0.0"))

	f.advanceTo(finalCheck)
	f.fullEndBlock()
	postponed, ok := f.timer()
	require.True(t, ok)
	require.Equal(t, timer.UpgradeHeight+int64(types.DefaultPostponeBlocks), postponed.UpgradeHeight)

	// At the postponed H-1, the block height is now past the proposal's
	// original plan height, so guards rejects it as not_eligible.
	f.advanceTo(postponed.UpgradeHeight - 1)
	f.endBlock()
	f.requireDropped(postponed, "not_eligible")
	require.Equal(t, original, f.proposal(id))
}
