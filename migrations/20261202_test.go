package migrations

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeBuildingsIconPath(t *testing.T) {
	raw := `[{"item_id":2212,"name":"卫星配电站","icon_path":"Icons/ItemRecipe/orbital-substation","count":10},{"item_id":2012,"name":"高速分拣器","icon_path":"icons/item_recipe/inserter-2","count":18}]`
	got, changed, err := normalizeBuildingsIconPath(raw)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.JSONEq(t, `[{"item_id":2212,"name":"卫星配电站","icon_path":"icons/item_recipe/orbital-substation","count":10},{"item_id":2012,"name":"高速分拣器","icon_path":"icons/item_recipe/inserter-2","count":18}]`, got)

	got2, changed2, err := normalizeBuildingsIconPath(got)
	require.NoError(t, err)
	assert.False(t, changed2)
	assert.Equal(t, got, got2)
}
