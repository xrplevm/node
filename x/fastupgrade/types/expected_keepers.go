package types

import (
	"context"

	upgradetypes "cosmossdk.io/x/upgrade/types"
)

// Gov has no interface here on purpose. The module also depends on gov, and
// it is the only keeper the module writes to: see Keeper.gov in
// keeper/keeper.go.

// UpgradeKeeper is the x/upgrade state the module reads.
type UpgradeKeeper interface {
	GetLastCompletedUpgrade(ctx context.Context) (string, int64, error)
	GetUpgradePlan(ctx context.Context) (upgradetypes.Plan, error)
	GetDoneHeight(ctx context.Context, name string) (int64, error)
}
