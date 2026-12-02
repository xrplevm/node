package types

// DefaultGenesis returns the default genesis state.
func DefaultGenesis() *GenesisState {
	return &GenesisState{Params: DefaultParams()}
}

// Validate performs stateless genesis validation.
func (gs GenesisState) Validate() error {
	return gs.Params.Validate()
}
