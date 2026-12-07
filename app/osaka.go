package app

import (
	sdkmath "cosmossdk.io/math"
	evmtypes "github.com/cosmos/evm/x/vm/types"
)

const (
	mainnetEVMChainID uint64 = 1440000
	testnetEVMChainID uint64 = 1449000
	devnetEVMChainID  uint64 = 1449900
)

// osakaTimeByChainID maps the EVM chain ID of each existing network to the
// Unix timestamp (in seconds) of its v11.5.0 upgrade block, when Osaka
// activated on-chain. Unlisted networks run Osaka from genesis (timestamp 0).
var osakaTimeByChainID = map[uint64]uint64{
	devnetEVMChainID:  1796640176, // 2026-12-07 10:42:56 UTC (v11.5.0 upgrade, height 4697450)
	testnetEVMChainID: 1795608976, // 2026-11-25 12:16:16 UTC (v11.5.0 upgrade, height 9693400)
	mainnetEVMChainID: 1796048066, // 2026-11-30 14:14:26 UTC (v11.5.0 upgrade, height 8844600)
}

// SetOsakaTime sets the Osaka activation time in the process-wide EVM chain
// config for the given EVM chain ID. Unlisted chains run Osaka from genesis.
// Call it after evmkeeper.NewKeeper, which creates the config.
func SetOsakaTime(evmChainID uint64) {
	// GetChainConfig returns the pointer that the EVM module reads on each use.
	osakaTime := sdkmath.NewIntFromUint64(osakaTimeByChainID[evmChainID])
	evmtypes.GetChainConfig().OsakaTime = &osakaTime
}
