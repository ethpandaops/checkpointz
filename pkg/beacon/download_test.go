package beacon

import (
	"context"
	"testing"

	sbeacon "github.com/ethpandaops/beacon/pkg/beacon"
	"github.com/ethpandaops/checkpointz/pkg/beacon/ssz"
	"github.com/ethpandaops/checkpointz/pkg/beacon/store"
	"github.com/ethpandaops/checkpointz/pkg/eth"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
)

// fakeBeaconNode serves a fixed state and records the state ids it was asked for.
type fakeBeaconNode struct {
	sbeacon.Node

	state    *spec.VersionedBeaconState
	stateIDs []string
}

func (f *fakeBeaconNode) FetchBeaconState(_ context.Context, stateID string) (*spec.VersionedBeaconState, error) {
	f.stateIDs = append(f.stateIDs, stateID)

	return f.state, nil
}

func newStateTestProvider(namespace string) *Default {
	logger, _ := test.NewNullLogger()

	return &Default{
		log:        logger,
		sszEncoder: ssz.NewEncoder(false),
		states:     store.NewBeaconState(logger, store.Config{MaxItems: 10}, namespace),
	}
}

func newTestState(slot phase0.Slot) *spec.VersionedBeaconState {
	return &spec.VersionedBeaconState{
		Version: spec.DataVersionPhase0,
		Phase0: &phase0.BeaconState{
			Slot:                        slot,
			Fork:                        &phase0.Fork{},
			LatestBlockHeader:           &phase0.BeaconBlockHeader{},
			BlockRoots:                  make([]phase0.Root, 8192),
			StateRoots:                  make([]phase0.Root, 8192),
			ETH1Data:                    &phase0.ETH1Data{BlockHash: make([]byte, 32)},
			RANDAOMixes:                 make([]phase0.Root, 65536),
			Slashings:                   make([]phase0.Gwei, 8192),
			JustificationBits:           []byte{0},
			PreviousJustifiedCheckpoint: &phase0.Checkpoint{},
			CurrentJustifiedCheckpoint:  &phase0.Checkpoint{},
			FinalizedCheckpoint:         &phase0.Checkpoint{},
		},
	}
}

func TestDownloadGenesisStateByIdentifier(t *testing.T) {
	d := newStateTestProvider("test_genesis_state")
	upstream := &fakeBeaconNode{state: newTestState(0)}

	stateRoot, err := d.sszEncoder.GetStateRoot(upstream.state)
	assert.NoError(t, err)

	err = d.downloadAndStoreBeaconState(context.Background(), stateRoot, phase0.Slot(0), &Node{Beacon: upstream})
	assert.NoError(t, err)
	assert.Equal(t, []string{"genesis"}, upstream.stateIDs)

	stored, err := d.states.GetByStateRoot(stateRoot)
	assert.NoError(t, err)
	assert.Same(t, upstream.state, stored)
}

func TestDownloadGenesisStateRootMismatch(t *testing.T) {
	d := newStateTestProvider("test_genesis_state_mismatch")
	upstream := &fakeBeaconNode{state: newTestState(0)}
	expectedRoot := phase0.Root{0x01}

	returnedRoot, err := d.sszEncoder.GetStateRoot(upstream.state)
	assert.NoError(t, err)

	err = d.downloadAndStoreBeaconState(context.Background(), expectedRoot, phase0.Slot(0), &Node{Beacon: upstream})
	assert.ErrorContains(t, err, "genesis state root mismatch")

	for _, root := range []phase0.Root{expectedRoot, returnedRoot} {
		stored, err := d.states.GetByStateRoot(root)
		assert.Error(t, err)
		assert.Nil(t, stored)
	}
}

func TestDownloadNonGenesisStateByRoot(t *testing.T) {
	d := newStateTestProvider("test_non_genesis_state")
	upstream := &fakeBeaconNode{state: newTestState(32)}

	stateRoot, err := d.sszEncoder.GetStateRoot(upstream.state)
	assert.NoError(t, err)

	err = d.downloadAndStoreBeaconState(context.Background(), stateRoot, phase0.Slot(32), &Node{Beacon: upstream})
	assert.NoError(t, err)
	assert.Equal(t, []string{eth.RootAsString(stateRoot)}, upstream.stateIDs)
}
