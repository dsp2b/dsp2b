package blueprint

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/dsp2b/dsp2b-go/pkg/assets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 手搭用例用的抽象物品与配方：原料 a b c，对应产物 pa pb pc
const (
	mbA, mbB, mbC        = 1001, 1002, 1003
	mbPA, mbPB, mbPC     = 1101, 1102, 1103
	mbProlif1, mbProlif2 = 1141, 1142
	mbAmmo1              = 1601
	mbAmmo2              = 1602
	mbAmmo3              = 1603

	mbBelt        int16 = 2001 // 低速传送带
	mbSorter      int16 = 2011 // 低速分拣器
	mbSplitter    int16 = 2020 // 四向分流器
	mbPiler       int16 = 2040 // 自动集装机
	mbStorage     int16 = 2101 // 小型储物仓
	mbStation     int16 = 2103 // 物流运输站
	mbSprayCoater int16 = 2313
	mbAssembler   int16 = 2303 // 制造台 Mk.I
	mbTurret      int16 = 3001 // 高斯机枪塔

	mbRecipeAB           = 1  // a + b → pa：一台机器要两种原料
	mbRecipeA            = 2  // a → pa
	mbRecipeB            = 3  // b → pb
	mbRecipeC            = 4  // c → pc
	mbRecipeAC           = 5  // a + c → pc
	mbRecipeNeedPA       = 6  // pa + c → pc：把带上的产物 pa 当原料
	mbRecipeDual         = 7  // c → pa + pb：双产物
	mbRecipeProlifAsItem = 8  // 增产剂 Mk.I + b → 增产剂 Mk.II
	mbRecipeMakeProlif   = 9  // b → 增产剂 Mk.I
	mbRecipeMakeB        = 10 // c → b
	mbRecipeMakeC        = 11 // b → c
	mbRecipeAmmo1        = 12 // a → 机枪弹箱
	mbRecipeAmmo2        = 13 // b → 钛化弹箱
	mbRecipeAmmo3        = 14 // c → 超合金弹箱
)

func mbRecipe(items, results []int32) assets.Proto[assets.RecipeProto] {
	return assets.Proto[assets.RecipeProto]{Proto: assets.RecipeProto{Items: items, Results: results}}
}

var mbRecipes = map[int32]assets.Proto[assets.RecipeProto]{
	mbRecipeAB:           mbRecipe([]int32{mbA, mbB}, []int32{mbPA}),
	mbRecipeA:            mbRecipe([]int32{mbA}, []int32{mbPA}),
	mbRecipeB:            mbRecipe([]int32{mbB}, []int32{mbPB}),
	mbRecipeC:            mbRecipe([]int32{mbC}, []int32{mbPC}),
	mbRecipeAC:           mbRecipe([]int32{mbA, mbC}, []int32{mbPC}),
	mbRecipeNeedPA:       mbRecipe([]int32{mbPA, mbC}, []int32{mbPC}),
	mbRecipeDual:         mbRecipe([]int32{mbC}, []int32{mbPA, mbPB}),
	mbRecipeProlifAsItem: mbRecipe([]int32{mbProlif1, mbB}, []int32{mbProlif2}),
	mbRecipeMakeProlif:   mbRecipe([]int32{mbB}, []int32{mbProlif1}),
	mbRecipeMakeB:        mbRecipe([]int32{mbC}, []int32{mbB}),
	mbRecipeMakeC:        mbRecipe([]int32{mbB}, []int32{mbC}),
	mbRecipeAmmo1:        mbRecipe([]int32{mbA}, []int32{mbAmmo1}),
	mbRecipeAmmo2:        mbRecipe([]int32{mbB}, []int32{mbAmmo2}),
	mbRecipeAmmo3:        mbRecipe([]int32{mbC}, []int32{mbAmmo3}),
}

// mbBuilder 手搭蓝图：建筑按加入顺序从 1 开始编号，按游戏语义填 TempOutputObjIdx / TempInputObjIdx
type mbBuilder struct {
	buildings []Building
}

// add 返回建筑在切片里的下标
func (m *mbBuilder) add(item int16, recipe int16) int {
	m.buildings = append(m.buildings, Building{
		Index:            int32(len(m.buildings) + 1),
		ItemId:           item,
		RecipeId:         recipe,
		TempOutputObjIdx: -1,
		TempInputObjIdx:  -1,
	})
	return len(m.buildings) - 1
}

// belt 加一段带并与 prev 首尾相连；prev < 0 表示带的起点在蓝图外
func (m *mbBuilder) belt(item int16, prev int) int {
	i := m.add(item, 0)
	if prev >= 0 {
		m.buildings[i].TempInputObjIdx = m.buildings[prev].Index
		m.buildings[prev].TempOutputObjIdx = m.buildings[i].Index
	}
	return i
}

// sorter 加一台分拣器从 from 搬到 to；任一端 < 0 表示那一端在蓝图外
func (m *mbBuilder) sorter(from, to int, filter int16) {
	i := m.add(mbSorter, 0)
	if from >= 0 {
		m.buildings[i].TempInputObjIdx = m.buildings[from].Index
	}
	if to >= 0 {
		m.buildings[i].TempOutputObjIdx = m.buildings[to].Index
	}
	m.buildings[i].FilterId = filter
}

func (m *mbBuilder) mixed() bool {
	return HasMixedBelt(m.buildings, mbRecipes)
}

// sparse 把建筑编号和相互引用拉开到稀疏区间，像从大工厂里截下来的一角
func (m *mbBuilder) sparse() {
	renumber := make(map[int32]int32)
	for i := range m.buildings {
		renumber[m.buildings[i].Index] = int32(i+1) * 100000
	}
	for i := range m.buildings {
		b := &m.buildings[i]
		b.Index = renumber[b.Index]
		if v, ok := renumber[b.TempInputObjIdx]; ok {
			b.TempInputObjIdx = v
		}
		if v, ok := renumber[b.TempOutputObjIdx]; ok {
			b.TempOutputObjIdx = v
		}
	}
}

// 规则 1：配方所需原料中，除去相邻机器经分拣器直接供给的，种数多于给它供料的传送带条数
func TestHasMixedBelt_NeedsMoreKindsThanBelts(t *testing.T) {
	// 一台机器要 a、b 两种料，只从一条带上取
	b := &mbBuilder{}
	machine := b.add(mbAssembler, mbRecipeAB)
	b.sorter(b.belt(mbBelt, -1), machine, 0)
	assert.True(t, b.mixed())

	// 两条带各取一种：不算
	b = &mbBuilder{}
	machine = b.add(mbAssembler, mbRecipeAB)
	b.sorter(b.belt(mbBelt, -1), machine, 0)
	b.sorter(b.belt(mbBelt, -1), machine, 0)
	assert.False(t, b.mixed())

	// b 由相邻机器经分拣器直接供给，从带上只取一种：不算
	b = &mbBuilder{}
	belt := b.belt(mbBelt, -1)
	machine = b.add(mbAssembler, mbRecipeAB)
	b.sorter(belt, machine, 0)
	b.sorter(b.add(mbAssembler, mbRecipeMakeB), machine, 0)
	assert.False(t, b.mixed())

	// 没有传送带给它供料（a 的来源不在蓝图里）：不算从带上取料
	b = &mbBuilder{}
	machine = b.add(mbAssembler, mbRecipeAB)
	b.sorter(b.add(mbAssembler, mbRecipeMakeB), machine, 0)
	assert.False(t, b.mixed())
}

// 规则 2：同一条带上的各台机器所需原料没有任何共同的一种
func TestHasMixedBelt_ConsumersShareNothing(t *testing.T) {
	// 一台取 a，一台取 b
	b := &mbBuilder{}
	belt := b.belt(mbBelt, -1)
	b.sorter(belt, b.add(mbAssembler, mbRecipeA), 0)
	b.sorter(belt, b.add(mbAssembler, mbRecipeB), 0)
	assert.True(t, b.mixed())

	// 两台都要 a（第二台的 c 由相邻机器直接供给）：不算
	b = &mbBuilder{}
	belt = b.belt(mbBelt, -1)
	machine := b.add(mbAssembler, mbRecipeAC)
	b.sorter(belt, b.add(mbAssembler, mbRecipeA), 0)
	b.sorter(belt, machine, 0)
	b.sorter(b.add(mbAssembler, mbRecipeMakeC), machine, 0)
	assert.False(t, b.mixed())

	// 只有一台机器从带上取料：不算
	b = &mbBuilder{}
	belt = b.belt(mbBelt, -1)
	b.sorter(belt, b.add(mbAssembler, mbRecipeA), 0)
	assert.False(t, b.mixed())
}

// 规则 3：带上已经放入一种已知物品，又有机器从这条带上取不含该物品的原料
func TestHasMixedBelt_KnownItemAndOtherNeed(t *testing.T) {
	// 带上放入 pa，另一台机器从带上取 b
	b := &mbBuilder{}
	belt := b.belt(mbBelt, -1)
	b.sorter(b.add(mbAssembler, mbRecipeA), belt, 0)
	b.sorter(belt, b.add(mbAssembler, mbRecipeB), 0)
	assert.True(t, b.mixed())

	// 取的原料含带上已有的 pa：不算
	b = &mbBuilder{}
	belt = b.belt(mbBelt, -1)
	b.sorter(b.add(mbAssembler, mbRecipeA), belt, 0)
	machine := b.add(mbAssembler, mbRecipeNeedPA)
	b.sorter(belt, machine, 0)
	b.sorter(b.add(mbAssembler, mbRecipeMakeC), machine, 0)
	assert.False(t, b.mixed())
}

// 相连的传送带、四向分流器和自动集装机算同一条带
func TestHasMixedBelt_ConnectedBeltsAreOneBelt(t *testing.T) {
	// 带上放入 pa，经过 linker 从带尾取 b
	build := func(linker int16) *mbBuilder {
		b := &mbBuilder{}
		belt := b.belt(mbBelt, -1)
		b.sorter(b.add(mbAssembler, mbRecipeA), belt, 0)
		prev := -1
		if linker > 0 {
			prev = b.belt(linker, belt)
		}
		belt = b.belt(mbBelt, prev)
		b.sorter(belt, b.add(mbAssembler, mbRecipeB), 0)
		return b
	}
	assert.True(t, build(mbSplitter).mixed(), "四向分流器相连")
	assert.True(t, build(mbPiler).mixed(), "自动集装机相连")
	assert.False(t, build(0).mixed(), "两段带不相连")
}

// 分拣器的过滤设置视为该分拣器只搬运这一种物品
func TestHasMixedBelt_FilteredSorterCarriesOneItem(t *testing.T) {
	// 机器 → 带：双产物机器经过滤的分拣器只往带上放 pa，带上已知物品只有 pa；
	// 又有机器从带上取 c，算混带。不过滤时带上已知 pa、pb 两种，不算
	build := func(filter int16) *mbBuilder {
		b := &mbBuilder{}
		belt := b.belt(mbBelt, -1)
		b.sorter(b.add(mbAssembler, mbRecipeDual), belt, filter)
		b.sorter(belt, b.add(mbAssembler, mbRecipeC), 0)
		return b
	}
	assert.True(t, build(mbPA).mixed())
	assert.False(t, build(0).mixed())

	// 带 → 机器：带上已知有 pa；m1 的 a 经过滤的分拣器取（b 由相邻机器直接供给），
	// 过滤后 m1 只算取 a，带上已知 pa、a，m2 取含 pa 的原料，没有机器取带外的料，不算
	build2 := func(filter int16) *mbBuilder {
		b := &mbBuilder{}
		belt := b.belt(mbBelt, -1)
		b.sorter(b.add(mbAssembler, mbRecipeA), belt, 0)
		m1 := b.add(mbAssembler, mbRecipeAB)
		b.sorter(b.add(mbAssembler, mbRecipeMakeB), m1, 0)
		b.sorter(belt, m1, filter)
		m2 := b.add(mbAssembler, mbRecipeNeedPA)
		b.sorter(b.add(mbAssembler, mbRecipeMakeC), m2, 0)
		b.sorter(belt, m2, 0)
		return b
	}
	assert.False(t, build2(mbA).mixed())
	// 不过滤时 m1 的原料 a、b 都算取自带上，不含 pa，算混带
	assert.True(t, build2(0).mixed())

	// 两台过滤的分拣器从同一条带分别取 a、b 送给同一台机器：过滤不改变「这条带给它供料」
	b := &mbBuilder{}
	belt := b.belt(mbBelt, -1)
	machine := b.add(mbAssembler, mbRecipeAB)
	b.sorter(belt, machine, mbA)
	b.sorter(belt, machine, mbB)
	assert.True(t, b.mixed())
}

// 建筑编号稀疏时走 map 查找，结果不变
func TestHasMixedBelt_SparseIndexes(t *testing.T) {
	for _, mixed := range []bool{true, false} {
		b := &mbBuilder{}
		belt := b.belt(mbBelt, -1)
		b.sorter(b.add(mbAssembler, mbRecipeA), belt, 0)
		var recipe int16 = mbRecipeB
		if !mixed {
			// 取的原料含带上已有的 pa
			recipe = mbRecipeNeedPA
		}
		machine := b.add(mbAssembler, recipe)
		if !mixed {
			b.sorter(b.add(mbAssembler, mbRecipeMakeC), machine, 0)
		}
		b.sorter(belt, machine, 0)
		assert.Equal(t, mixed, b.mixed())
		b.sparse()
		assert.Equal(t, mixed, b.mixed(), "编号稀疏")
	}
}

// 由物流站、储物仓或蓝图外的建筑供料的机器不参与判断
func TestHasMixedBelt_UnknownSourceNotCounted(t *testing.T) {
	feeds := map[string]func(b *mbBuilder, machine int){
		"物流站": func(b *mbBuilder, machine int) { b.sorter(b.add(mbStation, 0), machine, 0) },
		"储物仓": func(b *mbBuilder, machine int) { b.sorter(b.add(mbStorage, 0), machine, 0) },
		"蓝图外": func(b *mbBuilder, machine int) { b.sorter(-1, machine, 0) },
	}
	for name, feed := range feeds {
		b := &mbBuilder{}
		machine := b.add(mbAssembler, mbRecipeAB)
		b.sorter(b.belt(mbBelt, -1), machine, 0)
		feed(b, machine)
		assert.False(t, b.mixed(), name)
	}

	// 对照：没有来源不明的供料时，a、b 只能都来自这一条带，算混带
	b := &mbBuilder{}
	machine := b.add(mbAssembler, mbRecipeAB)
	b.sorter(b.belt(mbBelt, -1), machine, 0)
	assert.True(t, b.mixed())
}

// 只用于喷涂的增产剂不计入；增产剂作为配方原料时照常计入
func TestHasMixedBelt_Proliferator(t *testing.T) {
	// 带上已知只有 pa，喷涂机从带上取增产剂不算取料
	b := &mbBuilder{}
	belt := b.belt(mbBelt, -1)
	b.sorter(b.add(mbAssembler, mbRecipeA), belt, 0)
	b.sorter(belt, b.add(mbSprayCoater, 0), 0)
	assert.False(t, b.mixed())

	// 放到带上的增产剂不算已知物品
	b = &mbBuilder{}
	belt = b.belt(mbBelt, -1)
	b.sorter(b.add(mbAssembler, mbRecipeMakeProlif), belt, 0)
	b.sorter(belt, b.add(mbAssembler, mbRecipeB), 0)
	assert.False(t, b.mixed())

	// 增产剂 Mk.II 要增产剂 Mk.I 和 b 两种料，只从一条带上取：照常计入
	b = &mbBuilder{}
	machine := b.add(mbAssembler, mbRecipeProlifAsItem)
	b.sorter(b.belt(mbBelt, -1), machine, 0)
	assert.True(t, b.mixed())
}

// 只运送不生产的混带不识别：给炮塔送多种弹药、把混带上的物品分拣进物流站
func TestHasMixedBelt_TransportOnlyNotMixed(t *testing.T) {
	b := &mbBuilder{}
	belt := b.belt(mbBelt, -1)
	for _, recipe := range []int16{mbRecipeAmmo1, mbRecipeAmmo2, mbRecipeAmmo3} {
		b.sorter(b.add(mbAssembler, recipe), belt, 0)
	}
	b.sorter(belt, b.add(mbTurret, 0), 0)
	b.sorter(belt, b.add(mbStation, 0), 0)
	assert.False(t, b.mixed())
}

// 仅凭一条带上有两种已知物品不算混带：炼油厂双产物、成品汇总带
func TestHasMixedBelt_TwoKnownItemsAloneNotMixed(t *testing.T) {
	build := func() (*mbBuilder, int) {
		b := &mbBuilder{}
		belt := b.belt(mbBelt, -1)
		b.sorter(b.add(mbAssembler, mbRecipeDual), belt, 0)
		b.sorter(b.add(mbAssembler, mbRecipeA), belt, 0)
		return b, belt
	}
	b, _ := build()
	assert.False(t, b.mixed())

	// 情况 3 只在带上恰好一种已知物品时适用：已知 pa、pb 两种，另有机器从带上取 c 也不算
	b, belt := build()
	b.sorter(belt, b.add(mbAssembler, mbRecipeC), 0)
	assert.False(t, b.mixed())
}

// 配方数据缺失时不崩：配方未知的机器不参与判断
func TestHasMixedBelt_NoRecipeData(t *testing.T) {
	b := &mbBuilder{}
	machine := b.add(mbAssembler, 999)
	b.sorter(b.belt(mbBelt, -1), machine, 0)
	assert.False(t, HasMixedBelt(b.buildings, nil))
	assert.False(t, HasMixedBelt(nil, mbRecipes))
}

// 真实蓝图样例覆盖三种情况与各项排除，期望值写在 testdata 里：
//   - mixed_circuit_board、mixed_xianshu_coil：情况 1，电路板要 2 种、超级磁场环要 3 种料，都只从 1 条带上取
//   - mixed_proliferator_mk2：情况 1，增产剂 Mk.III 把增产剂 Mk.II 当原料，照常计入
//   - mixed_disjoint_consumers：情况 2，同一条带上的熔炉分别取铁矿、铜矿
//   - mixed_known_item_other_need：情况 3，带上已有铜块，又有熔炉从这条带取铜矿
//   - not_mixed_filtered_sorter：带 → 机器的分拣器设了过滤，各机器只取过滤的那一种，忽略过滤会被情况 2 误判
//   - not_mixed_unknown_source：制造台的一种原料由储物仓供给，不参与判断
//   - transport_only_ammo：三种弹箱混在一条带上，下游机器的其它原料来自储物仓，只运送不生产
//   - not_mixed_refinery_two_outputs：炼油厂双产物，带上有两种已知物品
//   - not_mixed_titled_1、not_mixed_titled_2：标题写明非混带
func TestHasMixedBelt_RealSamples(t *testing.T) {
	samples := map[string]struct {
		Title     string `json:"title"`
		Code      string `json:"code"`
		MixedBelt bool   `json:"mixed_belt"`
	}{}
	raw, err := os.ReadFile("../../testdata/mixed_belt_samples.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &samples))
	require.NotEmpty(t, samples)

	raw, err = os.ReadFile("../../data/recipeProtoSet.json")
	require.NoError(t, err)
	recipeSet := assets.RecipeProtoSet{}
	require.NoError(t, json.Unmarshal(raw, &recipeSet))
	recipes := recipeSet.Map()

	for name, s := range samples {
		bp, err := Decode(s.Code)
		require.NoError(t, err, name)
		assert.Equal(t, s.MixedBelt, HasMixedBelt(bp.Buildings, recipes), "%s: %s", name, s.Title)
	}
}

// 一台机器由很多条互不相连的带供料时，带网去重不能逐个比对。
// 与每条带各供一台机器的同样大小的蓝图比耗时，避免受机器快慢影响
func TestHasMixedBelt_ManyBeltsIsNotQuadratic(t *testing.T) {
	const n = 60000
	build := func(shared bool) *mbBuilder {
		b := &mbBuilder{}
		machine := b.add(mbAssembler, mbRecipeA)
		for range n {
			if !shared {
				machine = b.add(mbAssembler, mbRecipeA)
			}
			b.sorter(b.belt(mbBelt, -1), machine, 0)
		}
		return b
	}
	measure := func(b *mbBuilder) time.Duration {
		start := time.Now()
		assert.False(t, b.mixed())
		return time.Since(start)
	}
	separate := measure(build(false))
	shared := measure(build(true))
	assert.Less(t, shared, 5*separate+200*time.Millisecond)
}
