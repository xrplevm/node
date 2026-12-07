package app_test

import (
	"math/big"
	"testing"
	"time"

	evmtypes "github.com/cosmos/evm/x/vm/types"
	"github.com/stretchr/testify/require"
	"github.com/xrplevm/node/v12/app"
)

// TestSetOsakaTime verifies that SetOsakaTime writes the expected Osaka
// activation timestamp for each chain ID, keeps the EVM chain config valid,
// and flips IsOsaka from false at t-1s to true at t.
func TestSetOsakaTime(t *testing.T) {
	sharedTestApp()
	origOsakaTime := evmtypes.GetChainConfig().OsakaTime
	t.Cleanup(func() {
		evmtypes.GetChainConfig().OsakaTime = origOsakaTime
	})

	tt := []struct {
		name       string
		evmChainID uint64
		expected   uint64
	}{
		{
			name:       "devnet",
			evmChainID: 1449900,
			expected:   uint64(time.Date(2026, time.December, 7, 10, 42, 56, 0, time.UTC).Unix()), //nolint:gosec // G115
		},
		{
			name:       "testnet",
			evmChainID: 1449000,
			expected:   uint64(time.Date(2026, time.November, 25, 12, 16, 16, 0, time.UTC).Unix()), //nolint:gosec // G115
		},
		{
			name:       "mainnet",
			evmChainID: 1440000,
			expected:   uint64(time.Date(2026, time.November, 30, 14, 14, 26, 0, time.UTC).Unix()), //nolint:gosec // G115
		},
		{
			name:       "unlisted chain runs from genesis",
			evmChainID: 1449999,
			expected:   0,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			app.SetOsakaTime(tc.evmChainID)

			require.NoError(t, evmtypes.GetChainConfig().Validate())

			ethCfg := evmtypes.GetEthChainConfig()
			require.NotNil(t, ethCfg.OsakaTime)
			require.Equal(t, tc.expected, *ethCfg.OsakaTime)
			// IsOsaka also checks IsLondon(blockHeight), so pass any height >= 0.
			require.True(t, ethCfg.IsOsaka(big.NewInt(1), tc.expected))
			if tc.expected > 0 {
				require.False(t, ethCfg.IsOsaka(big.NewInt(1), tc.expected-1))
			}
		})
	}
}
