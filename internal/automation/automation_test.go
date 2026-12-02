package automation_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/automation"
	"github.com/weszeloos/sprocketry/pkg/dag"
)

func TestControllerDAGAndAutoBuyers(t *testing.T) {
	t.Parallel()

	ctrl, err := automation.NewController()
	require.NoError(t, err)

	assert.Equal(t, []string{"rd_decoupling"}, ctrl.Unlockable())
	require.Error(t, ctrl.Complete("rd_polyfuse"))

	require.NoError(t, ctrl.Complete("rd_decoupling"))
	st, err := ctrl.State("rd_polyfuse")
	require.NoError(t, err)
	assert.Equal(t, dag.Unlockable, st)
	assert.Equal(t, []string{"rd_decoupling"}, ctrl.Completed())

	ctrl.SetAutoBuyer("xtal_osc", true)
	assert.True(t, ctrl.AutoBuyerEnabled("xtal_osc"))
	assert.False(t, ctrl.AutoBuyerEnabled("ldo_rail"))

	require.NoError(t, ctrl.RestoreCompleted([]string{"rd_decoupling", "rd_polyfuse"}))
	assert.Equal(t, []string{"rd_decoupling", "rd_polyfuse"}, ctrl.Completed())
	require.Error(t, ctrl.RestoreCompleted([]string{"missing"}))
}
