package v12

import (
	sdk "github.com/cosmos/cosmos-sdk/types"

	fastupgradetypes "github.com/xrplevm/node/v12/x/fastupgrade/types"
)

// FastUpgradeKeeper is the narrow interface required by the v12 upgrade handler.
type FastUpgradeKeeper interface {
	SetParams(ctx sdk.Context, params fastupgradetypes.Params) error
}
