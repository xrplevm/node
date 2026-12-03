package keeper_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/xrplevm/node/v12/x/fastupgrade/types"
)

// The export has only the params, also while a timer is running.
func TestKeeper_ExportGenesis(t *testing.T) {
	f := newFixture(t)
	f.startTimer(f.proposeUpgrade())

	gs, err := f.k.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, &types.GenesisState{Params: types.Params{
		Enabled: true, TimelockBlocks: 150, PostponeBlocks: 10,
		Proposers: []string{f.other.String()}, PollIntervalBlocks: 50,
	}}, gs)
}

func TestKeeper_InitGenesis(t *testing.T) {
	f := newFixture(t)

	err := f.k.InitGenesis(f.ctx, types.GenesisState{Params: types.Params{TimelockBlocks: 0}})
	require.ErrorIs(t, err, types.ErrInvalidParams)

	params := types.Params{
		Enabled: true, TimelockBlocks: 150, PostponeBlocks: 10,
		Proposers: []string{f.other.String()}, PollIntervalBlocks: 25, AllowPrereleases: true,
	}
	require.NoError(t, f.k.InitGenesis(f.ctx, types.GenesisState{Params: params}))

	gs, err := f.k.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, &types.GenesisState{Params: params}, gs)
}
