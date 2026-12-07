package app_test

import (
	"encoding/json"
	"testing"

	evmtypes "github.com/cosmos/evm/x/vm/types"
	"github.com/stretchr/testify/require"
	"github.com/xrplevm/node/v12/app"
)

// Mainnet and testnet have the Bech32 and Bank Cosmos static precompiles active.
// P256VERIFY (0x100) is always active as part of the Osaka native precompile set.
func TestGenesis_ActiveStaticPrecompiles(t *testing.T) {
	exrpApp := sharedTestApp()

	tt := []struct {
		name    string
		genesis map[string]json.RawMessage
	}{
		{
			name:    "App.DefaultGenesis",
			genesis: exrpApp.DefaultGenesis(),
		},
		{
			name:    "NewDefaultGenesisState",
			genesis: app.NewDefaultGenesisState(exrpApp),
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			var evmGenState evmtypes.GenesisState
			exrpApp.AppCodec().MustUnmarshalJSON(tc.genesis[evmtypes.ModuleName], &evmGenState)

			require.Equal(t, []string{
				evmtypes.Bech32PrecompileAddress,
				evmtypes.BankPrecompileAddress,
			}, evmGenState.Params.ActiveStaticPrecompiles)
		})
	}
}
