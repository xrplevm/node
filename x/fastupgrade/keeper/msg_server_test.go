package keeper_test

import (
	"testing"

	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	"github.com/stretchr/testify/require"

	"github.com/xrplevm/node/v12/x/fastupgrade/keeper"
	"github.com/xrplevm/node/v12/x/fastupgrade/types"
)

func TestMsgServer_UpdateParams(t *testing.T) {
	govAddr := authtypes.NewModuleAddress(govtypes.ModuleName).String()
	otherAddr := authtypes.NewModuleAddress("other").String()

	valid := types.Params{
		Enabled: true, TimelockBlocks: 2, PostponeBlocks: 1,
		Proposers: []string{otherAddr}, PollIntervalBlocks: 1, AllowPrereleases: true,
	}

	tt := []struct {
		name        string
		authority   string
		params      types.Params
		expectedErr error
	}{
		{
			name:        "should fail - authority is not the gov module",
			authority:   otherAddr,
			params:      valid,
			expectedErr: govtypes.ErrInvalidSigner,
		},
		{
			name:        "should fail - invalid params",
			authority:   govAddr,
			params:      types.Params{TimelockBlocks: 1},
			expectedErr: types.ErrInvalidParams,
		},
		{
			name:      "should pass - valid params",
			authority: govAddr,
			params:    valid,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)

			_, err := keeper.NewMsgServerImpl(f.k).UpdateParams(f.ctx, &types.MsgUpdateParams{Authority: tc.authority, Params: tc.params})
			if tc.expectedErr != nil {
				require.ErrorIs(t, err, tc.expectedErr)
				return
			}
			require.NoError(t, err)

			res, err := keeper.NewQueryServerImpl(f.k).Params(f.ctx, &types.QueryParamsRequest{})
			require.NoError(t, err)
			require.Equal(t, tc.params, res.Params)
		})
	}
}
