package v12

import (
	"os"
	"slices"
	"testing"

	"cosmossdk.io/log"
	storetypes "cosmossdk.io/store/types"
	upgradetypes "cosmossdk.io/x/upgrade/types"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/runtime"
	sdktestutil "github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	evmtypes "github.com/cosmos/evm/x/vm/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"github.com/xrplevm/node/v12/x/fastupgrade"
	fastupgradekeeper "github.com/xrplevm/node/v12/x/fastupgrade/keeper"
	fastupgradetypes "github.com/xrplevm/node/v12/x/fastupgrade/types"
)

func TestMain(m *testing.M) {
	cfg := sdk.GetConfig()
	cfg.SetBech32PrefixForAccount("ethm", "ethmpub")
	cfg.Seal()
	os.Exit(m.Run())
}

var _ EvmKeeper = (*mockEvmKeeper)(nil)

type mockEvmKeeper struct {
	params evmtypes.Params
}

func (m *mockEvmKeeper) GetParams(sdk.Context) evmtypes.Params { return m.params }
func (m *mockEvmKeeper) SetParams(_ sdk.Context, params evmtypes.Params) error {
	m.params = params
	return nil
}

func TestCreateUpgradeHandler(t *testing.T) {
	// Seed retired stores and mount the new fastupgrade store.
	storeNames := append(slices.Clone(RetiredStoreKeys), fastupgradetypes.StoreKey)
	keys := storetypes.NewKVStoreKeys(storeNames...)
	ctx := sdktestutil.DefaultContextWithKeys(keys, nil, nil).WithLogger(log.NewNopLogger())
	for _, name := range RetiredStoreKeys {
		ctx.KVStore(keys[name]).Set([]byte("a"), []byte{1})
		ctx.KVStore(keys[name]).Set([]byte("b"), []byte{2})
	}

	// Build keepers and module manager.
	cdc := codec.NewProtoCodec(codectypes.NewInterfaceRegistry())
	configurator := module.NewConfigurator(cdc, grpc.NewServer(), grpc.NewServer())
	evmKeeper := &mockEvmKeeper{params: evmtypes.Params{
		ActiveStaticPrecompiles: []string{
			evmtypes.Bech32PrecompileAddress,
			evmtypes.GovPrecompileAddress,
			evmtypes.BankPrecompileAddress,
		},
	}}
	fastUpgradeKeeper := fastupgradekeeper.NewKeeper(
		cdc,
		runtime.NewKVStoreService(keys[fastupgradetypes.StoreKey]),
		authtypes.NewModuleAddress(govtypes.ModuleName).String(),
		nil,
		nil,
	)
	mm := module.NewManager(fastupgrade.NewAppModule(fastUpgradeKeeper))

	// Run the v12 upgrade handler.
	vm, err := CreateUpgradeHandler(mm, configurator, evmKeeper, keys, fastUpgradeKeeper)(
		ctx,
		upgradetypes.Plan{Name: UpgradeName},
		module.VersionMap{},
	)
	require.NoError(t, err)
	require.Equal(t, module.VersionMap{fastupgradetypes.ModuleName: fastupgrade.ConsensusVersion}, vm)

	// Gov precompile is removed, and other precompiles stay.
	require.Equal(t,
		[]string{evmtypes.Bech32PrecompileAddress, evmtypes.BankPrecompileAddress},
		evmKeeper.params.ActiveStaticPrecompiles,
	)

	// x/fastupgrade is enabled with the v12 proposer and defaults.
	gotParams, err := fastUpgradeKeeper.Params.Get(ctx)
	require.NoError(t, err)
	require.Equal(t,
		fastupgradetypes.Params{
			Enabled:            true,
			TimelockBlocks:     150,
			PostponeBlocks:     10,
			Proposers:          []string{FastUpgradeProposer},
			PollIntervalBlocks: 50,
			AllowPrereleases:   false,
		},
		gotParams,
	)

	// Upgrade metadata is compatible with fastupgrade and adds only its store.
	_, ok := fastupgradetypes.ParseVersion(UpgradeName, false)
	require.True(t, ok)
	require.Equal(t, storetypes.StoreUpgrades{Added: []string{fastupgradetypes.StoreKey}}, StoreUpgrades())

	// Every retired store is empty.
	for _, name := range RetiredStoreKeys {
		itr := ctx.KVStore(keys[name]).Iterator(nil, nil)
		require.False(t, itr.Valid(), "store %s is not empty", name)
		require.NoError(t, itr.Close())
	}
}
