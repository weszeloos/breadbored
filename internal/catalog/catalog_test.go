package catalog_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
)

func TestDefaultCatalogAndEpochs(t *testing.T) {
	t.Parallel()

	cat := catalog.Default()
	epochs := cat.AllEpochs()
	require.Len(t, epochs, 8)
	assert.Equal(t, "Rev 0", catalog.Bit0Breadboard.SilkscreenLabel())
	assert.Equal(t, "Rev 7a", catalog.Bit7CustomASIC.SilkscreenLabel())
	assert.Equal(t, "Rev ?", catalog.EpochBit(0).SilkscreenLabel())

	next, ok := catalog.Bit0Breadboard.Next()
	assert.True(t, ok)
	assert.Equal(t, catalog.Bit1MultiLayerPCB, next)

	_, ok = catalog.Bit7CustomASIC.Next()
	assert.False(t, ok)

	ep, err := cat.Epoch(catalog.Bit7CustomASIC)
	require.NoError(t, err)
	assert.Equal(t, "Rev 7a", ep.Silkscreen)

	_, err = cat.Epoch(0)
	require.Error(t, err)

	part, err := cat.Part("xtal_osc")
	require.NoError(t, err)
	assert.Equal(t, catalog.CatCompute, part.Category)
	assert.Positive(t, part.AssemblyTime)
	assert.Positive(t, part.LeadTime)
	assert.GreaterOrEqual(t, part.ReelQuantity, uint64(4))
	assert.Positive(t, part.ReelDiscount)
	assert.NotEmpty(t, cat.AllParts())
	assert.GreaterOrEqual(t, len(cat.PartsForEpoch(catalog.Bit0Breadboard)), 4)

	for _, p := range cat.AllParts() {
		assert.Positive(t, p.AssemblyTime, p.ID)
		assert.Positive(t, p.LeadTime, p.ID)
		assert.Greater(t, p.ReelQuantity, uint64(1), p.ID)
		assert.Greater(t, p.ReelDiscount, 0.0, p.ID)
		assert.Less(t, p.ReelDiscount, 1.0, p.ID)
		assert.Positive(t, p.Footprint, p.ID)
	}

	var prevCap uint64
	for _, epSpec := range epochs {
		assert.Greater(t, epSpec.BoardCapacity, prevCap, epSpec.ID)
		assert.NotEmpty(t, epSpec.BoardUnitLabel, epSpec.ID)
		prevCap = epSpec.BoardCapacity
	}

	assert.Len(t, catalog.AllUnitRoles(), 4)
	assert.Equal(t, catalog.RoleRelay, catalog.RoleScout.Next())
	assert.Equal(t, catalog.RoleScout, catalog.RoleFieldTech.Next())
	assert.Equal(t, "Field-Tech", catalog.RoleFieldTech.String())
	assert.Equal(t, "FLD-TECH", catalog.RoleFieldTech.ShortLabel())
	assert.NotEmpty(t, catalog.RoleBruiser.TraitSummary())
	assert.False(t, catalog.UnitRole(99).Valid())
	assert.Equal(t, catalog.RoleScout, catalog.UnitRole(99).Next())

	_, err = cat.Part("missing")
	require.Error(t, err)

	tool, err := cat.Tool(catalog.ToolOscilloscope)
	require.NoError(t, err)
	assert.Equal(t, "tool_scope", tool.ID)
	assert.Len(t, cat.AllTools(), 6)
	assert.Len(t, cat.AllMonographs(), 3)

	_, err = cat.Tool(0)
	require.Error(t, err)
}
