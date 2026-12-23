package blueprint_svc

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/codfrm/cago/configs"
	"github.com/codfrm/cago/configs/memory"
	"github.com/codfrm/cago/database/cache"
	api "github.com/dsp2b/dsp2b-go/internal/api/blueprint"
	"github.com/dsp2b/dsp2b-go/pkg/assets"
	bp "github.com/dsp2b/dsp2b-go/pkg/blueprint"
	"github.com/dsp2b/dsp2b-go/pkg/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	cfg, err := configs.NewConfig("test", configs.WithSource(memory.NewSource(map[string]interface{}{
		"cache": map[string]interface{}{
			"type": "memory",
		},
	})))
	if err != nil {
		panic(err)
	}
	err = cache.Cache().Start(context.Background(), cfg)
	if err != nil {
		panic(err)
	}
	err = InitBlueprint("../../../data/itemProtoSet.json",
		"../../../data/recipeProtoSet.json",
		"../../../data/techProtoSet.json",
		"../../../data/signalProtoSet.json")
	if err != nil {
		panic(err)
	}
	m.Run()
}

func Test_blueprintSvc_Parse(t *testing.T) {
	resp, err := Blueprint().Parse(context.Background(), &api.ParseRequest{
		Blueprint: "BLUEPRINT:0,30,1101,1104,1105,0,0,0,638417736554170000,0.9.26.13026,%E9%93%81%E5%9D%97-120.000%2Fmin,%E9%93%81%E5%9D%97-120.000%20%2Fmin%0A%E9%93%9C%E5%9D%97-120.000%20%2Fmin%0A%E9%AB%98%E7%BA%AF%E7%A1%85%E5%9D%97-60.000%20%2Fmin\"H4sIAAAAAAAAA43WTU8TURQG4NuC1ALSAQXlSwvl+3OgfBlNuBPXJuUf9Cd0J0t+iIv+lIkrF7owLo1Jt8LSLUmd4dzb9+B9m8xNyn1p+sw952Qybck8XiX3ktw35quLJfMWn7q5zP7YMMuaqH4xfbf+v2oJ6AEa7Pk6+ZC/fld2zSv3Tr8i5uNo6SGU83+azb8DJFlfxJj8AvmqZq+xvlzgz4hcYMSdalULKg9rYcRNwZhRoEELCqOFBcd8Cy3XwpP8n+/fPg+Q5LCFHNdUC7euhTH5SE+VrfOwFt4ZP/8KkD+1F7Twq7JtltxpvoUr18JTKftetXBPW8jxrGrhzrVQlY/UEyCdpYIflYZuwd+XZhzA96wzcH5KjksKTwBYG2bgcYInVak2zMATBD8D6NowA08GuJzdvsa0szRVpPdq9XowuKlabcpXUJMtVpOOC089AvCnxXTqNdL7NIC1YQaOCJ5RpdowA08T/Byga8MMPEOmfptN/TpLL4r0Pmzqs7JZNWlbeOpzAP40S6c+S3p/CWBtmIHnSO93rnf3JG6pknWWlV9knlQwD+BL1hk47L2cPfOlggV5o61ObdMKFkkFiwD+1HbhClqugiV5o6NO7dAKlkkFywD+1E7hCq6yCt5n6bW8kT+m/aNaZ1nD7sA3AFESZlk/K+umHpRfNp/cF14d0CRhxkVWyAxWipSf41WCVwFSG2bgBsENgK4NM/AawWuypQqkFK8TvA6Q2jADbxC8AfAwpMvHGXiT4E1g425TnYG3CN4CjhSOArxN8LZsPQV6FO8QvOP2RIGE4V2Cd4GNwmHPewTvAQ9+FCWPfyAJ3id4HzhVOA3wAcEHGJgHOgMfEnwoW6pASnFMcAzcVbgb4COCj4BvFL4J8DHBx+jZgx7FTYKbmPYAJAyfEHwiW6RARPEpwafAVmEb4DOCz2SrK1Cn+Jzgc9liBWKKLwi+kM0qYCn23xx9hf8BlMxa5yAOAAA=\"64627B4DFD142D3E53368FE51F673B06",
	})
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	for _, b := range resp.Buildings {
		assert.True(t, strings.HasPrefix(b.IconPath, "icons/item_recipe/"), "unexpected building icon_path: %s", b.IconPath)
	}
	for _, p := range resp.Products {
		assert.True(t, strings.HasPrefix(p.IconPath, "icons/item_recipe/"), "unexpected product icon_path: %s", p.IconPath)
	}
	require.NotNil(t, resp.Area)
	assert.Equal(t, 1, resp.Area.Count)
	assert.Greater(t, resp.Area.Width, 0)
	assert.Greater(t, resp.Area.Height, 0)

	byID := itemMapByID(resp.Items)
	// 该真实蓝图包含喷涂机，铁块(1101)可增产：120 * 1.25 = 150，铁矿(1001)消耗不变：-120
	require.Contains(t, byID, int16(1101))
	assert.Equal(t, api.ProductRoleMain, byID[1101].Role)
	require.NotNil(t, byID[1101].Rate)
	assert.InDelta(t, 150.0, *byID[1101].Rate, 1e-6)

	require.Contains(t, byID, int16(1001))
	assert.Equal(t, api.ProductRoleInput, byID[1001].Role)
	require.NotNil(t, byID[1001].Rate)
	assert.InDelta(t, -120.0, *byID[1001].Rate, 1e-6)

	prodByID := productMapByID(resp.Products)
	assert.Equal(t, 150.0, prodByID[1101].Count)
	assert.Equal(t, -120.0, prodByID[1001].Count)

	// ParseResponse 不应包含 legacy_products 字段
	raw, err := json.Marshal(resp)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "legacy_products")
}

func Test_blueprintSvc_ParseRealBlueprints(t *testing.T) {
	// 0.10.35 新格式蓝图(BLUEPRINT:1): 17x13, 1 区域, 无配方
	newFormatStr := "BLUEPRINT:1,10,0,0,0,0,0,0,639305347823681518,0.10.35.29151,%E6%96%B0%E8%93%9D%E5%9B%BE,,,,\"H4sIAAAAAAAACmNiYGDgAGI2BggQBGJeKJuR4T8DwwKoMC+DCJCe9f//fxCfj/MEIwMXQ4Pj1I9uFoxzJHeABP9DAQMcMMJZII2MMI2iDAyOq9TnmzNOkDR/tFrShJBGJphGYQYHkmxkhmlUZ2hwgNlIjEYWmEaQpvrd78wZLS5vt+mq30pIIyty4KwC2gpyao5DH0E/ssE0igEDJxqk8cQa8/sqiQQ1ssM0igADB2bjzxyFLYQ0csA0qgI1gW0EBs7+Ig5TQho5kQMHrBEYOHOqWggGDhdy4BgD/UlsPHIzIKUcEAYFjtGtnZsJaeRhQEo5EBs9d9hH6REMVV6YRmWg/+RBGoGBM2GrDUE/8sE0+tj2m4M1AgNnklIGQY38yIFjCXQuKHBm7zIgGI8CDPAEwOAoDdJIZCIXRA4cmI3EaBRiQMpWMBubtdsJ+lEYpvHu0jpzfZBGYOCoB3fj1QhmAQAPT1MpqAQAAA==\"183B251DCC0C750B44572E375B36121F"
	resp, err := Blueprint().Parse(context.Background(), &api.ParseRequest{Blueprint: newFormatStr})
	require.NoError(t, err)
	require.NotNil(t, resp.Area)
	assert.Equal(t, &api.AreaInfo{Width: 17, Height: 13, Count: 1}, resp.Area)
	assert.Empty(t, resp.Products)
	assert.Empty(t, resp.Items)

	// 真实单配方蓝图: 钛块-60/min (无喷涂机)
	titaniumStr := "BLUEPRINT:0,10,1106,0,0,0,0,0,638423980300910000,0.9.26.13026,%E9%92%9B%E5%9D%97-60.000%2Fmin,%E9%92%9B%E5%9D%97-60.000%20%2Fmin\"H4sIAAAAAAAAA4WRMQ7CMAxFnaY0pRyDibmMCBJxA07DyEE4EAMMzCw9ABs7Ia7T2CVFWHL7E+X95MsKxqVik/YAlygVLPjUaRc+NtdU73oLPhbtuOSqGOpB4D/Weo/9MCuYxx1viDmUqhcFLtr2lSDS0gQADbAqbE8GT00GOt5qRQSh/0coGUoRBDyOoCcizHBxu54TRDqPoH9EqOhIJyCp6QV3s5QRhqGCYWDILDXDeAvCSsA1A9bmmmGTwUV4PsAxqGG0TmR23/nRpJl4QcNAGpnUCc6zF2ECAJugPqLB+pD2AgAA\"25AB8B80EEF56D21AFDF13D2C7E89756"
	resp, err = Blueprint().Parse(context.Background(), &api.ParseRequest{Blueprint: titaniumStr})
	require.NoError(t, err)
	require.NotNil(t, resp.Area)
	assert.Equal(t, 1, resp.Area.Count)
	byID := itemMapByID(resp.Items)
	require.Contains(t, byID, int16(1106))
	assert.Equal(t, api.ProductRoleMain, byID[1106].Role)
	require.NotNil(t, byID[1106].Rate)
	assert.InDelta(t, 60.0, *byID[1106].Rate, 1e-6)
}

func productMapByID(products []*api.Product) map[int16]*api.Product {
	m := make(map[int16]*api.Product, len(products))
	for _, p := range products {
		m[p.ItemId] = p
	}
	return m
}

func itemMapByID(items []*api.ParsedItem) map[int16]*api.ParsedItem {
	m := make(map[int16]*api.ParsedItem, len(items))
	for _, it := range items {
		m[it.ItemId] = it
	}
	return m
}

func TestCalcItems_RolesAndOmission(t *testing.T) {
	svc := Blueprint().(*blueprintSvc)
	ctx := context.Background()

	// 2 台电弧熔炉产铁块(120/min) + 1 台制造台Mk.II产齿轮(消耗60铁块/min, 产出60齿轮/min)
	// 铁矿(1001) = input(-120), 铁块(1101) = surplus(+60), 齿轮(1201) = main(+60)
	items, err := svc.calcItems(ctx, []bp.Building{
		{ItemId: 2302, RecipeId: 1},
		{ItemId: 2302, RecipeId: 1},
		{ItemId: 2304, RecipeId: 5},
	})
	require.NoError(t, err)
	byID := itemMapByID(items)
	require.Len(t, byID, 3)

	assert.Equal(t, api.ProductRoleInput, byID[1001].Role)
	require.NotNil(t, byID[1001].Rate)
	assert.InDelta(t, -120.0, *byID[1001].Rate, 1e-6)

	assert.Equal(t, api.ProductRoleSurplus, byID[1101].Role)
	require.NotNil(t, byID[1101].Rate)
	assert.InDelta(t, 60.0, *byID[1101].Rate, 1e-6)

	assert.Equal(t, api.ProductRoleMain, byID[1201].Role)
	require.NotNil(t, byID[1201].Rate)
	assert.InDelta(t, 60.0, *byID[1201].Rate, 1e-6)

	// 中间品正好用完(net == 0): 1 熔炉(60铁块) + 1 制造台Mk.II(消耗60铁块) -> 铁块应省略
	items, err = svc.calcItems(ctx, []bp.Building{
		{ItemId: 2302, RecipeId: 1},
		{ItemId: 2304, RecipeId: 5},
	})
	require.NoError(t, err)
	byID = itemMapByID(items)
	assert.NotContains(t, byID, int16(1101))
	assert.Equal(t, api.ProductRoleInput, byID[1001].Role)
	assert.Equal(t, api.ProductRoleMain, byID[1201].Role)

	// 中间品供不应求(net < 0 但蓝图内有产出): 1 熔炉(60铁块) + 2 制造台Mk.II(消耗120铁块) -> 铁块应省略
	items, err = svc.calcItems(ctx, []bp.Building{
		{ItemId: 2302, RecipeId: 1},
		{ItemId: 2304, RecipeId: 5},
		{ItemId: 2304, RecipeId: 5},
	})
	require.NoError(t, err)
	byID = itemMapByID(items)
	assert.NotContains(t, byID, int16(1101))
}

func TestCalcItems_ByproductAndNetting(t *testing.T) {
	svc := Blueprint().(*blueprintSvc)
	ctx := context.Background()

	// 配方 16 等离子精炼: 消耗原油(1007) 30/min, 产出精炼油(1114) 30/min + 氢(1120) 15/min
	// 有其他成品(1114)时，氢(1120)为 byproduct
	items, err := svc.calcItems(ctx, []bp.Building{
		{ItemId: 2308, RecipeId: 16},
	})
	require.NoError(t, err)
	byID := itemMapByID(items)
	assert.Equal(t, api.ProductRoleMain, byID[1114].Role)
	assert.Equal(t, api.ProductRoleByproduct, byID[1120].Role)
	assert.Equal(t, api.ProductRoleInput, byID[1007].Role)

	// 配方 58 X射线裂解: 消耗精炼油(1114) 15 + 氢(1120) 30, 产出氢(1120) 45 + 高能石墨(1109) 15
	// 单配方先按净值计算: 氢(1120) 净产出 +15 (不算被消耗)，且有高能石墨(1109) -> 氢为 byproduct 而非 surplus
	items, err = svc.calcItems(ctx, []bp.Building{
		{ItemId: 2308, RecipeId: 58},
	})
	require.NoError(t, err)
	byID = itemMapByID(items)
	assert.Equal(t, api.ProductRoleMain, byID[1109].Role)
	assert.Equal(t, api.ProductRoleByproduct, byID[1120].Role)
	require.NotNil(t, byID[1120].Rate)
	assert.InDelta(t, 15.0, *byID[1120].Rate, 1e-6)
	assert.Equal(t, api.ProductRoleInput, byID[1114].Role)

	// 配方 121 重整精炼: 消耗精炼油(1114) 30 + 氢(1120) 15 + 煤(1006) 15, 产出精炼油(1114) 45
	// 单配方先按净值计算: 精炼油(1114) 净产出 +15 -> main 而非 surplus
	items, err = svc.calcItems(ctx, []bp.Building{
		{ItemId: 2308, RecipeId: 121},
	})
	require.NoError(t, err)
	byID = itemMapByID(items)
	assert.Equal(t, api.ProductRoleMain, byID[1114].Role)
	require.NotNil(t, byID[1114].Rate)
	assert.InDelta(t, 15.0, *byID[1114].Rate, 1e-6)
	assert.Equal(t, api.ProductRoleInput, byID[1120].Role)
	assert.Equal(t, api.ProductRoleInput, byID[1006].Role)

	// 仅产出氢(1120)且无其他未消耗成品时，氢应为 main 而非 byproduct
	// 用独立副本加一个仅产氢的合成配方，避免修改全局 RecipeProtoMap
	clonedRecipes := make(map[int32]assets.Proto[assets.RecipeProto], len(svc.RecipeProtoMap)+1)
	for k, v := range svc.RecipeProtoMap {
		clonedRecipes[k] = v
	}
	clonedRecipes[9999] = assets.Proto[assets.RecipeProto]{
		ID: 9999,
		Proto: assets.RecipeProto{
			TimeSpend:    60,
			Items:        []int32{1007},
			ItemCounts:   []int32{1},
			Results:      []int32{1120},
			ResultCounts: []int32{1},
		},
	}
	localSvc := &blueprintSvc{
		ItemProtoMap:   svc.ItemProtoMap,
		RecipeProtoMap: clonedRecipes,
	}
	items, err = localSvc.calcItems(ctx, []bp.Building{
		{ItemId: 2308, RecipeId: 9999},
	})
	require.NoError(t, err)
	byID = itemMapByID(items)
	assert.Equal(t, api.ProductRoleMain, byID[1120].Role)
	assert.Equal(t, api.ProductRoleInput, byID[1007].Role)
}

func TestCalcProductLegacyVsNew(t *testing.T) {
	// 构造真实可编码蓝图：喷涂机 + 不可增产配方(58 X射线裂解, 增产模式) + 刚好抵消的中间品(1熔炉产60铁块 + 1制造台Mk.II耗60铁块产60齿轮)
	// 验证 Parse 返回的 products 严格等于旧算法（含 net==0 中间品、按 ×1.25 算不可增产配方、无 role/rate），
	// 而 items 为新算法结果（省去 net==0 中间品、不可增产改 ×2、有 role/rate、无 count）。
	synthetic := bp.Blueprint{
		Header: bp.Header{
			GameVersion: "0.10.30.22292",
			ShortDesc:   "diff-old-vs-new",
		},
		BuildingHeader: bp.BuildingHeader{Version: 1},
		Areas:          []bp.Area{{Width: 10, Height: 10}},
		Buildings: []bp.Building{
			{Version: -101, Index: 0, ItemId: 2313},
			{Version: -101, Index: 1, ItemId: 2308, RecipeId: 58, Parameters: []int32{0}},
			{Version: -101, Index: 2, ItemId: 2302, RecipeId: 1},
			{Version: -101, Index: 3, ItemId: 2304, RecipeId: 5},
		},
	}
	code, err := synthetic.Encode()
	require.NoError(t, err)

	resp, err := Blueprint().Parse(context.Background(), &api.ParseRequest{Blueprint: code})
	require.NoError(t, err)

	// products 必须严格匹配旧算法：1109=19, 1120=26, 1114=-15, 1101=0(不省略), 1001=-60, 1201=60
	prodByID := productMapByID(resp.Products)
	require.Contains(t, prodByID, int16(1101), "legacy products must keep net==0 intermediate")
	assert.Equal(t, 0.0, prodByID[1101].Count)
	assert.Equal(t, 19.0, prodByID[1109].Count)
	assert.Equal(t, 26.0, prodByID[1120].Count)
	assert.Equal(t, -15.0, prodByID[1114].Count)

	// items 必须为新算法：省略 1101，且配方 58 改为加速 ×2
	require.NotEmpty(t, resp.Items)
	itemByID := make(map[int16]*api.ParsedItem, len(resp.Items))
	for _, it := range resp.Items {
		itemByID[it.ItemId] = it
	}
	assert.NotContains(t, itemByID, int16(1101))
	require.Contains(t, itemByID, int16(1109))
	assert.Equal(t, api.ProductRoleMain, itemByID[1109].Role)
	assert.InDelta(t, 30.0, *itemByID[1109].Rate, 1e-6)
	assert.Equal(t, api.ProductRoleByproduct, itemByID[1120].Role)
	assert.InDelta(t, 30.0, *itemByID[1120].Rate, 1e-6)
	assert.Equal(t, api.ProductRoleInput, itemByID[1114].Role)
	assert.InDelta(t, -30.0, *itemByID[1114].Rate, 1e-6)

	// JSON 字段隔离：products 无 role/rate，items 无 count
	rawProd, err := json.Marshal(resp.Products)
	require.NoError(t, err)
	assert.NotContains(t, string(rawProd), `"role"`)
	assert.NotContains(t, string(rawProd), `"rate"`)

	rawItems, err := json.Marshal(resp.Items)
	require.NoError(t, err)
	assert.NotContains(t, string(rawItems), `"count"`)
}

func TestCalcItems_Proliferator(t *testing.T) {
	svc := Blueprint().(*blueprintSvc)
	ctx := context.Background()

	// 1) 可增产配方(配方1 铁块) + 喷涂机 + 增产模式(Parameters[0]==0): 产出 x1.25 (75), 消耗 x1 (-60)
	items, err := svc.calcItems(ctx, []bp.Building{
		{ItemId: 2313},
		{ItemId: 2302, RecipeId: 1, Parameters: []int32{0}},
	})
	require.NoError(t, err)
	byID := itemMapByID(items)
	require.NotNil(t, byID[1101].Rate)
	require.NotNil(t, byID[1001].Rate)
	assert.InDelta(t, 75.0, *byID[1101].Rate, 1e-6)
	assert.InDelta(t, -60.0, *byID[1001].Rate, 1e-6)

	// 2) 可增产配方(配方1 铁块) + 喷涂机 + 加速模式(Parameters[0]==1): 产出 x2 (120), 消耗 x2 (-120)
	items, err = svc.calcItems(ctx, []bp.Building{
		{ItemId: 2313},
		{ItemId: 2302, RecipeId: 1, Parameters: []int32{1}},
	})
	require.NoError(t, err)
	byID = itemMapByID(items)
	assert.InDelta(t, 120.0, *byID[1101].Rate, 1e-6)
	assert.InDelta(t, -120.0, *byID[1001].Rate, 1e-6)

	// 3) NonProductive 配方(配方58 X射线裂解) + 喷涂机 + 增产模式(Parameters[0]==0): 改为加速 x2
	// 1109: +30, 1120: +30 (byproduct), 1114: -30
	items, err = svc.calcItems(ctx, []bp.Building{
		{ItemId: 2313},
		{ItemId: 2308, RecipeId: 58, Parameters: []int32{0}},
	})
	require.NoError(t, err)
	byID = itemMapByID(items)
	assert.InDelta(t, 30.0, *byID[1109].Rate, 1e-6)
	assert.InDelta(t, 30.0, *byID[1120].Rate, 1e-6)
	assert.InDelta(t, -30.0, *byID[1114].Rate, 1e-6)

	// 4) 非 NonProductive 但含不可增产原料的配方(配方89 高速传送带: 2001 Productive=false) + 喷涂机 + 增产模式: 改为加速 x2
	// 1 台制造台Mk.II(1x): 2002: 180*2=360, 2001: -180*2=-360, 1204: -60*2=-120
	items, err = svc.calcItems(ctx, []bp.Building{
		{ItemId: 2313},
		{ItemId: 2304, RecipeId: 89, Parameters: []int32{0}},
	})
	require.NoError(t, err)
	byID = itemMapByID(items)
	assert.InDelta(t, 360.0, *byID[2002].Rate, 1e-6)
	assert.InDelta(t, -360.0, *byID[2001].Rate, 1e-6)
	assert.InDelta(t, -120.0, *byID[1204].Rate, 1e-6)
}

func TestCalcItems_Fractionator(t *testing.T) {
	svc := Blueprint().(*blueprintSvc)
	ctx := context.Background()

	items, err := svc.calcItems(ctx, []bp.Building{
		{ItemId: 2314},
	})
	require.NoError(t, err)
	byID := itemMapByID(items)
	require.Contains(t, byID, int16(1121))
	require.Contains(t, byID, int16(1120))

	assert.Equal(t, api.ProductRoleMain, byID[1121].Role)
	assert.Nil(t, byID[1121].Rate)

	assert.Equal(t, api.ProductRoleInput, byID[1120].Role)
	assert.Nil(t, byID[1120].Rate)

	// JSON 序列化必须包含 "rate":null 且不含 "count"
	raw, err := json.Marshal(byID[1121])
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"rate":null`)
	assert.NotContains(t, string(raw), `"count"`)
}

func TestComputeArea(t *testing.T) {
	assert.Nil(t, computeArea(nil))
	assert.Equal(t, &api.AreaInfo{Width: 17, Height: 13, Count: 1}, computeArea([]bp.Area{
		{Width: 17, Height: 13},
	}))
	assert.Equal(t, &api.AreaInfo{Width: 30, Height: 40, Count: 3}, computeArea([]bp.Area{
		{Width: 10, Height: 10},
		{Width: 30, Height: 40},
		{Width: 20, Height: 25},
	}))
}

func TestNormalizeIconPath(t *testing.T) {
	assert.Equal(t, "icons/item_recipe/orbital-substation", utils.NormalizeIconPath("Icons/ItemRecipe/orbital-substation"))
	assert.Equal(t, "icons/item_recipe/orbital-substation", utils.NormalizeIconPath("icons/item_recipe/orbital-substation"))
	assert.Equal(t, "icons/signal/signal-518", utils.NormalizeIconPath("Icons/Signal/signal-518"))
	assert.Equal(t, "icons/tech/4201", utils.NormalizeIconPath("Icons/Tech/4201"))
	assert.Equal(t, "", utils.NormalizeIconPath(""))
}

func TestInitBlueprintNormalizesIconPaths(t *testing.T) {
	svc, ok := Blueprint().(*blueprintSvc)
	require.True(t, ok)
	require.NotEmpty(t, svc.ItemProtoMap)
	require.NotEmpty(t, svc.IconPathMap)

	assertNormalized := func(kind string, id int32, p string) {
		t.Helper()
		if p == "" {
			return
		}
		assert.Equal(t, strings.ToLower(p), p, "%s %d IconPath must be lowercase: %s", kind, id, p)
		assert.True(t, strings.HasPrefix(p, "icons/"), "%s %d IconPath must start with icons/: %s", kind, id, p)
		assert.NotContains(t, p, "ItemRecipe", "%s %d IconPath must use snake_case: %s", kind, id, p)
	}

	for id, v := range svc.ItemProtoMap {
		assertNormalized("item", id, v.Proto.IconPath)
	}
	for id, v := range svc.RecipeProtoMap {
		assertNormalized("recipe", id, v.Proto.IconPath)
	}
	for id, v := range svc.TechProtoMap {
		assertNormalized("tech", id, v.Proto.IconPath)
	}
	for id, v := range svc.SignalProtoMap {
		assertNormalized("signal", id, v.Proto.IconPath)
	}
	for id, v := range svc.IconPathMap {
		assertNormalized("iconMap", id, v.IconPath)
	}
	for _, row := range svc.RecipePanel.BuildingPanel {
		for _, item := range row {
			assertNormalized("buildingPanel", item.ID, item.IconPath)
		}
	}
	for _, row := range svc.RecipePanel.ThingPanel {
		for _, item := range row {
			assertNormalized("thingPanel", item.ID, item.IconPath)
		}
	}
}
