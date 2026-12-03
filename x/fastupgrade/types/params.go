package types

import (
	"slices"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

const (
	DefaultTimelockBlocks uint64 = 150
	MinTimelockBlocks     uint64 = 2
	MaxTimelockBlocks     uint64 = 100000

	DefaultPostponeBlocks uint64 = 10
	MinPostponeBlocks     uint64 = 1
	MaxPostponeBlocks     uint64 = 100000

	DefaultPollIntervalBlocks uint64 = 50
	MinPollIntervalBlocks     uint64 = 1
	MaxPollIntervalBlocks     uint64 = 100000

	// MaxProposers limits the proposers list. Validate runs on every
	// MsgUpdateParams that a node receives, before the signature and the fee
	// are checked, and it compares each proposer with all earlier ones. With
	// no limit, anyone could send long lists at no cost and make nodes spend
	// CPU on them.
	//
	// 16 is not a tuned value: any small number keeps the check cheap. The
	// v12 upgrade stores one proposer, so 16 leaves room for more.
	MaxProposers = 16
)

// DefaultParams returns the disabled default parameters. The proposers list
// is empty, so no proposal can use the fast path until gov adds a proposer.
func DefaultParams() Params {
	return Params{
		Enabled:            false,
		TimelockBlocks:     DefaultTimelockBlocks,
		PostponeBlocks:     DefaultPostponeBlocks,
		PollIntervalBlocks: DefaultPollIntervalBlocks,
		AllowPrereleases:   false,
	}
}

// Validate checks the parameters.
func (p Params) Validate() error {
	if p.TimelockBlocks < MinTimelockBlocks || p.TimelockBlocks > MaxTimelockBlocks {
		return ErrInvalidParams.Wrapf("timelock_blocks must be in [%d, %d], got %d", MinTimelockBlocks, MaxTimelockBlocks, p.TimelockBlocks)
	}
	if p.PostponeBlocks < MinPostponeBlocks || p.PostponeBlocks > MaxPostponeBlocks {
		return ErrInvalidParams.Wrapf("postpone_blocks must be in [%d, %d], got %d", MinPostponeBlocks, MaxPostponeBlocks, p.PostponeBlocks)
	}
	if p.PollIntervalBlocks < MinPollIntervalBlocks || p.PollIntervalBlocks > MaxPollIntervalBlocks {
		return ErrInvalidParams.Wrapf("poll_interval_blocks must be in [%d, %d], got %d", MinPollIntervalBlocks, MaxPollIntervalBlocks, p.PollIntervalBlocks)
	}
	if len(p.Proposers) > MaxProposers {
		return ErrInvalidParams.Wrapf("proposers must have at most %d entries, got %d", MaxProposers, len(p.Proposers))
	}
	for i, proposer := range p.Proposers {
		// The fast path compares the stored text with gov's proposer, so the
		// address must be in the form that gov stores.
		addr, err := sdk.AccAddressFromBech32(proposer)
		if err != nil || addr.String() != proposer {
			return ErrInvalidParams.Wrapf("proposers: %q is not a canonical account address", proposer)
		}
		if slices.Contains(p.Proposers[:i], proposer) {
			return ErrInvalidParams.Wrapf("proposers: duplicate %s", proposer)
		}
	}
	return nil
}
