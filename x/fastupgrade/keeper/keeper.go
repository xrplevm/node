package keeper

import (
	"fmt"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/store"
	"cosmossdk.io/log"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govkeeper "github.com/cosmos/cosmos-sdk/x/gov/keeper"

	"github.com/xrplevm/node/v12/x/fastupgrade/types"
)

type Keeper struct {
	authority string
	// gov is the concrete keeper, not an interface in expected_keepers.go: the
	// module uses gov's collections (Proposals, ActiveProposalsQueue), and
	// those are fields, which an interface cannot expose.
	gov     *govkeeper.Keeper
	upgrade types.UpgradeKeeper

	Params collections.Item[types.Params]
	// Timer is the one running timelock, if any.
	Timer collections.Item[types.Timer]
}

// NewKeeper creates the keeper.
func NewKeeper(
	cdc codec.BinaryCodec,
	storeService store.KVStoreService,
	authority string,
	gov *govkeeper.Keeper,
	upgrade types.UpgradeKeeper,
) Keeper {
	if _, err := sdk.AccAddressFromBech32(authority); err != nil {
		panic(fmt.Errorf("invalid fastupgrade authority %q: %w", authority, err))
	}

	sb := collections.NewSchemaBuilder(storeService)
	k := Keeper{
		authority: authority,
		gov:       gov,
		upgrade:   upgrade,
		Params:    collections.NewItem(sb, types.ParamsKey, "params", codec.CollValue[types.Params](cdc)),
		Timer:     collections.NewItem(sb, types.TimerKey, "timer", codec.CollValue[types.Timer](cdc)),
	}
	if _, err := sb.Build(); err != nil {
		panic(err)
	}
	return k
}

func (k Keeper) Logger(ctx sdk.Context) log.Logger {
	return ctx.Logger().With("module", "x/"+types.ModuleName)
}

// SetParams validates params and stores them. MsgUpdateParams and upgrade
// handlers use it.
func (k Keeper) SetParams(ctx sdk.Context, params types.Params) error {
	if err := params.Validate(); err != nil {
		return err
	}
	return k.Params.Set(ctx, params)
}
