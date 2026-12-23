package blueprint

import "github.com/dsp2b/dsp2b-go/pkg/assets"

const (
	itemBeltMin, itemBeltMax         int16 = 2001, 2003 // 传送带
	itemSorterMin, itemSorterMax     int16 = 2011, 2014 // 分拣器
	itemSplitter                     int16 = 2020       // 四向分流器
	itemPiler                        int16 = 2040       // 自动集装机
	proliferatorMin, proliferatorMax int32 = 1141, 1143 // 增产剂 Mk.I~III

	// beltNets 里非带状建筑的 parent
	noNet int32 = -1
)

// isBeltLike 相连的传送带、四向分流器和自动集装机算同一条带
func isBeltLike(itemID int16) bool {
	return itemID >= itemBeltMin && itemID <= itemBeltMax || itemID == itemSplitter || itemID == itemPiler
}

func isSorter(itemID int16) bool {
	return itemID >= itemSorterMin && itemID <= itemSorterMax
}

func isProliferator(itemID int32) bool {
	return itemID >= proliferatorMin && itemID <= proliferatorMax
}

// HasMixedBelt 判断蓝图是否有「混带」：有机器从同一条传送带上取两种以上的原料。
// 相连的传送带、四向分流器和自动集装机算同一条带，满足任一情况即为混带：
//  1. 一台机器的配方所需原料中，除去由相邻机器经分拣器直接供给的，种数多于给它供料的传送带条数；
//  2. 同一条带上的各台机器所需原料没有任何共同的一种；
//  3. 带上已经放入一种已知物品，又有机器从这条带上取不含该物品的原料。
//
// 只凭带上有两种已知物品不算（炼油厂双产物、成品汇总带都会这样），所以给炮塔送多种弹药、
// 把混带分拣进物流站这类只运送不生产的不会识别。分拣器的过滤设置视为只搬运这一种物品；
// 由物流站、储物仓或蓝图外的建筑供料的机器不参与判断。
// 只用于喷涂的增产剂不计入：放到带上的增产剂不算已知物品，喷涂机没有配方也不是取料的机器；
// 增产剂作为配方原料时照常计入。
func HasMixedBelt(buildings []Building, recipes map[int32]assets.Proto[assets.RecipeProto]) bool {
	byIndex := newIndexLookup(buildings)
	nets := newBeltNets(buildings, byIndex)

	// 带网 → 带上已知的物品（分拣器过滤设置的物品、上游机器放入的产物）
	known := make(map[int32]map[int32]struct{})
	// 带网 → 从这条带取料的各台机器所需原料
	consumers := make(map[int32][][]int32)
	// 机器下标 → 供料来源
	feeds := make(map[int32]*machineFeed)
	addKnown := func(net, item int32) {
		if isProliferator(item) {
			return
		}
		if known[net] == nil {
			known[net] = make(map[int32]struct{})
		}
		known[net][item] = struct{}{}
	}

	for i := range buildings {
		s := &buildings[i]
		if !isSorter(s.ItemId) {
			continue
		}
		from, hasFrom := byIndex.get(s.TempInputObjIdx)
		to, hasTo := byIndex.get(s.TempOutputObjIdx)
		if !hasTo {
			continue
		}
		target := &buildings[to]
		if !hasFrom {
			// 输入端连到蓝图外：目标机器的来源无法确定，不参与判断
			if !isBeltLike(target.ItemId) && target.RecipeId > 0 {
				feedOf(feeds, to).unknown = true
			}
			continue
		}
		source := &buildings[from]
		sourceBelt, targetBelt := isBeltLike(source.ItemId), isBeltLike(target.ItemId)

		// 目标是有配方的机器：记下这一路供料来自哪条带、相邻机器的哪些产物，还是来源不明
		if !targetBelt && target.RecipeId > 0 {
			f := feedOf(feeds, to)
			switch {
			case sourceBelt:
				f.belts[nets.find(from)] = struct{}{}
			case source.RecipeId > 0 && hasRecipe(source.RecipeId, recipes):
				for _, item := range recipes[int32(source.RecipeId)].Proto.Results {
					f.direct = appendUnique(f.direct, item)
				}
			default:
				f.unknown = true
			}
		}

		switch {
		case sourceBelt && !targetBelt:
			// 带 → 机器
			net := nets.find(from)
			if s.FilterId > 0 {
				// 过滤后机器只算取这一种，其余原料不算取自带上
				addKnown(net, int32(s.FilterId))
			} else if need := recipeInputs(target.RecipeId, recipes); len(need) > 0 {
				consumers[net] = append(consumers[net], need)
			}
		case targetBelt && !sourceBelt:
			// 机器 → 带
			net := nets.find(to)
			if s.FilterId > 0 {
				addKnown(net, int32(s.FilterId))
			} else if source.RecipeId > 0 && hasRecipe(source.RecipeId, recipes) {
				for _, item := range recipes[int32(source.RecipeId)].Proto.Results {
					addKnown(net, item)
				}
			}
		}
	}

	// 情况 1
	for pos, f := range feeds {
		if f.unknown || len(f.belts) == 0 {
			continue
		}
		need := 0
		for _, item := range recipeInputs(buildings[pos].RecipeId, recipes) {
			if !containsItem(f.direct, item) {
				need++
			}
		}
		if need > len(f.belts) {
			return true
		}
	}

	// 情况 2、3；带上已知物品不少于两种时只凭这一点不算
	for net, sets := range consumers {
		items := known[net]
		switch len(items) {
		case 0:
			if len(sets) >= 2 && shareNothing(sets) {
				return true
			}
		case 1:
			for item := range items {
				for _, set := range sets {
					if !containsItem(set, item) {
						return true
					}
				}
			}
		}
	}
	return false
}

// indexLookup 按建筑 Index 找切片下标。编号通常连续，用切片查得快；
// 编号跨度太大时（蓝图是大工厂里截下来的一角，或编号异常）退回 map，避免按跨度分配内存
type indexLookup struct {
	base    int32
	slots   []int32 // Index 减 base 为下标，存下标加一，0 表示没有这个建筑
	byIndex map[int32]int32
}

func newIndexLookup(buildings []Building) *indexLookup {
	if len(buildings) == 0 {
		return &indexLookup{}
	}
	lo, hi := buildings[0].Index, buildings[0].Index
	for i := 1; i < len(buildings); i++ {
		switch idx := buildings[i].Index; {
		case idx < lo:
			lo = idx
		case idx > hi:
			hi = idx
		}
	}
	l := &indexLookup{base: lo}
	if int64(hi)-int64(lo) <= int64(4*len(buildings))+256 {
		l.slots = make([]int32, hi-lo+1)
		for i := range buildings {
			l.slots[buildings[i].Index-lo] = int32(i) + 1
		}
		return l
	}
	l.byIndex = make(map[int32]int32, len(buildings))
	for i := range buildings {
		l.byIndex[buildings[i].Index] = int32(i)
	}
	return l
}

func (l *indexLookup) get(index int32) (int32, bool) {
	if l.byIndex != nil {
		pos, ok := l.byIndex[index]
		return pos, ok
	}
	i := int64(index) - int64(l.base)
	if i < 0 || i >= int64(len(l.slots)) {
		return 0, false
	}
	if pos := l.slots[i]; pos > 0 {
		return pos - 1, true
	}
	return 0, false
}

// beltNets 并查集：相连的带状建筑归为同一个带网，parent 按建筑下标索引
type beltNets struct {
	parent []int32
}

func newBeltNets(buildings []Building, byIndex *indexLookup) *beltNets {
	n := &beltNets{parent: make([]int32, len(buildings))}
	for i := range buildings {
		n.parent[i] = noNet
		if isBeltLike(buildings[i].ItemId) {
			n.parent[i] = int32(i)
		}
	}
	for i := range buildings {
		if n.parent[i] == noNet {
			continue
		}
		b := &buildings[i]
		for _, o := range [2]int32{b.TempOutputObjIdx, b.TempInputObjIdx} {
			if j, ok := byIndex.get(o); ok && n.parent[j] != noNet {
				n.union(int32(i), j)
			}
		}
	}
	return n
}

func (n *beltNets) find(x int32) int32 {
	for n.parent[x] != x {
		n.parent[x] = n.parent[n.parent[x]]
		x = n.parent[x]
	}
	return x
}

func (n *beltNets) union(a, b int32) {
	ra, rb := n.find(a), n.find(b)
	if ra != rb {
		n.parent[ra] = rb
	}
}

// machineFeed 一台机器的供料来源
type machineFeed struct {
	belts   map[int32]struct{} // 给它供料的带网
	direct  []int32            // 相邻机器经分拣器直接供给的物品
	unknown bool               // 有来源不明的供料（物流站、储物仓、蓝图外的建筑）
}

func feedOf(feeds map[int32]*machineFeed, pos int32) *machineFeed {
	if f := feeds[pos]; f != nil {
		return f
	}
	f := &machineFeed{belts: make(map[int32]struct{})}
	feeds[pos] = f
	return f
}

func hasRecipe(recipeID int16, recipes map[int32]assets.Proto[assets.RecipeProto]) bool {
	_, ok := recipes[int32(recipeID)]
	return ok
}

// recipeInputs 配方所需原料（去重）；没有配方数据时为空
func recipeInputs(recipeID int16, recipes map[int32]assets.Proto[assets.RecipeProto]) []int32 {
	if recipeID <= 0 {
		return nil
	}
	r, ok := recipes[int32(recipeID)]
	if !ok {
		return nil
	}
	items := make([]int32, 0, len(r.Proto.Items))
	for _, item := range r.Proto.Items {
		items = appendUnique(items, item)
	}
	return items
}

// shareNothing 各原料集合没有任何共同的一种
func shareNothing(sets [][]int32) bool {
	for _, item := range sets[0] {
		common := true
		for _, set := range sets[1:] {
			if !containsItem(set, item) {
				common = false
				break
			}
		}
		if common {
			return false
		}
	}
	return true
}

func containsItem(items []int32, item int32) bool {
	for _, v := range items {
		if v == item {
			return true
		}
	}
	return false
}

func appendUnique(items []int32, item int32) []int32 {
	if containsItem(items, item) {
		return items
	}
	return append(items, item)
}
