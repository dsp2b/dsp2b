package blueprint_svc

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"sort"

	"github.com/dsp2b/dsp2b-go/internal/repository/blueprint_repo"

	"github.com/dsp2b/dsp2b-go/internal/model/entity/blueprint_entity"
	"github.com/dsp2b/dsp2b-go/internal/pkg/limiter"

	"github.com/codfrm/cago/pkg/logger"
	"github.com/codfrm/cago/pkg/utils/httputils"
	api "github.com/dsp2b/dsp2b-go/internal/api/blueprint"
	"github.com/dsp2b/dsp2b-go/pkg/assets"
	"github.com/dsp2b/dsp2b-go/pkg/blueprint"
	"github.com/dsp2b/dsp2b-go/pkg/utils"
	"go.uber.org/zap"
)

type BlueprintSvc interface {
	// Parse 蓝图解析
	Parse(ctx context.Context, req *api.ParseRequest) (*api.ParseResponse, error)
	// GetRecipePanel 获取配方面板
	GetRecipePanel(ctx context.Context, req *api.GetRecipePanelRequest) (*api.GetRecipePanelResponse, error)
	// IconInfo 获取icon信息
	IconInfo(ctx context.Context, itemId int) (*blueprint_entity.IconInfo, error)
	// ReplaceBlueprint 替换蓝图配方和建筑
	ReplaceBlueprint(ctx context.Context, req *api.ReplaceBlueprintRequest) (*api.ReplaceBlueprintResponse, error)
}

type blueprintSvc struct {
	IconPathMap    map[int32]*blueprint_entity.IconInfo
	ItemProtoMap   map[int32]assets.Proto[assets.ItemProto]
	RecipeProtoMap map[int32]assets.Proto[assets.RecipeProto]
	TechProtoMap   map[int32]assets.Proto[assets.TechProto]
	SignalProtoMap map[int32]assets.Proto[assets.SignalProto]
	RecipePanel    api.RecipePanel
}

var defaultBlueprint BlueprintSvc

func Blueprint() BlueprintSvc {
	return defaultBlueprint
}

func InitBlueprint(itemProtoSetPath, recipeProtoSetPath, techProtoSetPath, signalProtoSetPath string) error {
	b, err := os.ReadFile(itemProtoSetPath)
	if err != nil {
		return err
	}
	itemProtoSet := assets.ItemProtoSet{}
	if err := json.Unmarshal(b, &itemProtoSet); err != nil {
		return err
	}
	b, err = os.ReadFile(recipeProtoSetPath)
	if err != nil {
		return err
	}
	recipeProtoSet := assets.RecipeProtoSet{}
	if err := json.Unmarshal(b, &recipeProtoSet); err != nil {
		return err
	}
	b, err = os.ReadFile(techProtoSetPath)
	if err != nil {
		return err
	}
	techProtoSet := assets.TechProtoSet{}
	if err := json.Unmarshal(b, &techProtoSet); err != nil {
		return err
	}
	b, err = os.ReadFile(signalProtoSetPath)
	if err != nil {
		return err
	}
	signalProtoSet := assets.SignalProtoSet{}
	if err := json.Unmarshal(b, &signalProtoSet); err != nil {
		return err
	}
	for i := range itemProtoSet.DataArray {
		itemProtoSet.DataArray[i].Proto.IconPath = utils.NormalizeIconPath(itemProtoSet.DataArray[i].Proto.IconPath)
	}
	for i := range recipeProtoSet.DataArray {
		recipeProtoSet.DataArray[i].Proto.IconPath = utils.NormalizeIconPath(recipeProtoSet.DataArray[i].Proto.IconPath)
	}
	for i := range techProtoSet.DataArray {
		techProtoSet.DataArray[i].Proto.IconPath = utils.NormalizeIconPath(techProtoSet.DataArray[i].Proto.IconPath)
	}
	for i := range signalProtoSet.DataArray {
		signalProtoSet.DataArray[i].Proto.IconPath = utils.NormalizeIconPath(signalProtoSet.DataArray[i].Proto.IconPath)
	}
	svc := &blueprintSvc{
		IconPathMap:    make(map[int32]*blueprint_entity.IconInfo),
		ItemProtoMap:   itemProtoSet.Map(),
		RecipeProtoMap: recipeProtoSet.Map(),
		TechProtoMap:   techProtoSet.Map(),
		SignalProtoMap: signalProtoSet.Map(),
	}
	for k, v := range svc.ItemProtoMap {
		if v.Proto.IconPath != "" {
			svc.IconPathMap[k] = &blueprint_entity.IconInfo{
				ItemID:   k,
				Name:     v.Name,
				IconPath: v.Proto.IconPath,
			}
		}
	}
	// 	生成配方面板文件
	panel := api.RecipePanel{}
	for k, v := range svc.RecipeProtoMap {
		if v.Proto.IconPath != "" {
			id := k + 20000
			svc.IconPathMap[id] = &blueprint_entity.IconInfo{
				ItemID:   k,
				Name:     v.Name,
				IconPath: v.Proto.IconPath,
			}
			svc.IconPathMap[k] = &blueprint_entity.IconInfo{
				ItemID:   k,
				Name:     v.Name,
				IconPath: v.Proto.IconPath,
			}
		}
		if v.Proto.GridIndex == 0 {
			continue
		}
		num := v.Proto.GridIndex % 1000
		x, y := num/100, num%100-1
		item := api.RecipePanelItem{
			ID:       v.ID,
			ItemID:   v.Proto.Results[0],
			Name:     v.Name,
			IconPath: v.Proto.IconPath,
		}
		i, ok := svc.ItemProtoMap[v.Proto.Results[0]]
		if !ok {
			return errors.New("not found item")
		}
		if item.IconPath == "" {
			// 找第一个产物的icon
			item.IconPath = i.Proto.IconPath
		}
		if len(i.Proto.Upgrades) > 0 {
			item.Upgrades = i.Proto.Upgrades
		}
		if v.Proto.GridIndex > 2000 {
			panel.BuildingPanel[x][y] = item
		} else {
			panel.ThingPanel[x][y] = item
		}
	}
	for k, v := range svc.TechProtoMap {
		if v.Proto.IconPath != "" {
			id := k + 40000
			svc.IconPathMap[id] = &blueprint_entity.IconInfo{
				ItemID:   k,
				Name:     v.Name,
				IconPath: v.Proto.IconPath,
			}
		}
	}
	for k, v := range svc.SignalProtoMap {
		if v.Proto.IconPath != "" {
			id := k
			svc.IconPathMap[id] = &blueprint_entity.IconInfo{
				ItemID:   k,
				Name:     v.Name,
				IconPath: v.Proto.IconPath,
			}
		}
	}
	svc.RecipePanel = panel
	defaultBlueprint = svc
	return nil
}

// decodeSlots 限制同时解码的蓝图数。一张最大的合法蓝图（1048576 个建筑，代码 16 MB）从收到
// 请求到算完要占约 450 MB，两张同时算会超过 pod 的 1024Mi。所以大请求和替换请求先在
// api.limitBody 里排队，每次只进一个，这里的另一个名额留给普通蓝图
var decodeSlots = make(limiter.Slots, 2)

// Parse 蓝图解析
func (b *blueprintSvc) Parse(ctx context.Context, req *api.ParseRequest) (*api.ParseResponse, error) {
	release, err := decodeSlots.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	decode, err := blueprint.Decode(req.Blueprint)
	if err != nil {
		return nil, httputils.NewBadRequestError(-1, err.Error())
	}
	buildings := b.countBuildings(decode.Buildings)
	b.logUnknownRecipes(ctx, decode.Buildings)
	// products 保持旧版计算结果不变以兼容旧前端；items 为新版角色与每分钟速率结果
	products := b.calcProduct(ctx, decode.Buildings)
	items, err := b.calcItems(ctx, decode.Buildings)
	if err != nil {
		return nil, err
	}
	stack := ComputeStack(decode.Buildings)
	area := computeArea(decode.Areas)
	mixedBelt := blueprint.HasMixedBelt(decode.Buildings, b.RecipeProtoMap)
	decode.Buildings = nil
	decode.Areas = nil
	return &api.ParseResponse{
		Blueprint: decode,
		Buildings: buildings,
		Products:  products,
		Items:     items,
		Stack:     stack,
		Area:      area,
		MixedBelt: mixedBelt,
	}, nil
}

// countBuildings 按建筑类型统计数量，以及该类型上跑过的配方
func (b *blueprintSvc) countBuildings(list []blueprint.Building) []*api.Building {
	buldingsMap := make(map[int16]*api.Building)
	type itemRecipe struct{ item, recipe int16 }
	seenRecipes := make(map[itemRecipe]struct{})
	for _, v := range list {
		if _, ok := buldingsMap[v.ItemId]; ok {
			buldingsMap[v.ItemId].Count += 1
		} else {
			item, ok := b.ItemProtoMap[int32(v.ItemId)]
			if !ok {
				buldingsMap[v.ItemId] = &api.Building{
					ItemId:   v.ItemId,
					Name:     "unknown",
					IconPath: "unknown",
					Count:    1,
				}
				continue
			}
			buldingsMap[v.ItemId] = &api.Building{
				ItemId:   v.ItemId,
				Name:     item.Name,
				IconPath: item.Proto.IconPath,
				Count:    1,
			}
		}
		// 该建筑类型上跑过的配方 id（去重）。黑盒识别要用：判断蓝图中间品是否全部自产
		if v.RecipeId != 0 {
			key := itemRecipe{v.ItemId, v.RecipeId}
			if _, ok := seenRecipes[key]; !ok {
				seenRecipes[key] = struct{}{}
				buldingsMap[v.ItemId].RecipeIds = append(buldingsMap[v.ItemId].RecipeIds, v.RecipeId)
			}
		}
	}
	buildings := make([]*api.Building, 0, len(buldingsMap))
	for _, v := range buldingsMap {
		buildings = append(buildings, v)
	}
	return buildings
}

// logUnknownRecipes 记录配方数据里没有的配方（多半是游戏更新了而数据没更新），每个编号只记一次
func (b *blueprintSvc) logUnknownRecipes(ctx context.Context, buildings []blueprint.Building) {
	seen := make(map[int16]struct{})
	for _, v := range buildings {
		if v.RecipeId == 0 {
			continue
		}
		if _, ok := b.RecipeProtoMap[int32(v.RecipeId)]; ok {
			continue
		}
		if _, ok := seen[v.RecipeId]; ok {
			continue
		}
		seen[v.RecipeId] = struct{}{}
		logger.Ctx(ctx).Error("not found recipe", zap.Int16("recipe_id", v.RecipeId))
	}
}

// 传送带 / 分拣器 / 地基：不走「同位置同建筑」叠放规则（带子可立体交叉、地基是装饰）
var stackExempt = map[int16]bool{
	2001: true, 2002: true, 2003: true, // 传送带
	2011: true, 2012: true, 2013: true, 2014: true, // 分拣器
	1131: true, // 地基
}

// 自动集装机(2040)/喷涂机(2313) 附在传送带上，带子立体交叉时它们跟着叠 2 层是正常的，
// 阈值由前端按游戏规则套（见前端 blueprint-xianshu.ts）。

// stackKey 把坐标和角度换成比较用的整数。同一格的坐标常因游戏的计算误差差几个末位，
// 这里舍掉大约最低 7 位（数值为 30 时约 0.0002），差别再小就算同一位置。
// 用线上 3064 张蓝图比过：改成精确比较有 1063 张结果变化，按 0.001 取整有 431 张
func stackKey(v float32) int64 {
	return int64(float32(int32(math.Float32bits(v))))
}

// ComputeStack 统计堆叠特征，也给 cmd/recipes 回填工具用。
// 同一位置指 area + XY 相同，Z 不同也算——这正是「叠」。
func ComputeStack(buildings []blueprint.Building) *api.StackInfo {
	type itemPos struct {
		x, y int64
		item int16
		area int8
	}
	type beltPos struct {
		x, y, yaw int64
		area      int8
	}
	layers := make(map[itemPos]int32)
	beltSame := make(map[beltPos]int32)
	info := &api.StackInfo{}
	for _, v := range buildings {
		x, y := stackKey(v.LocalOffsetX), stackKey(v.LocalOffsetY)
		if !stackExempt[v.ItemId] {
			p := itemPos{x, y, v.ItemId, v.AreaIndex}
			layers[p]++
			if n := layers[p]; n >= 2 && n > info.PerItem[v.ItemId] {
				if info.PerItem == nil {
					info.PerItem = map[int16]int32{}
				}
				info.PerItem[v.ItemId] = n
			}
		}
		// 传送带/分拣器：同位置同朝向
		if v.ItemId >= 2001 && v.ItemId <= 2014 {
			p := beltPos{x, y, stackKey(v.Yaw), v.AreaIndex}
			beltSame[p]++
			if n := beltSame[p]; n >= 2 && n > info.BeltSameYawMax {
				info.BeltSameYawMax = n
			}
		}
	}
	if info.PerItem == nil && info.BeltSameYawMax == 0 {
		return nil
	}
	return info
}

// SpeedMultiplier 速度倍率
type SpeedMultiplier struct {
	Name string
	// 速度倍率
	Multiplier float64
	// 增产速度
	Productivity float64
}

var speedMultiplierMap = map[int16]SpeedMultiplier{
	2302: {"电弧熔炉", 1, 0},
	2315: {"位面熔炉", 2, 0},
	2319: {"熔炉 Mk.III", 3, 0},

	2303: {"制作台Mk.Ⅰ", 0.75, 0},
	2304: {"制作台Mk.Ⅱ", 1, 0},
	2305: {"制作台Mk.Ⅲ", 1.5, 0},
	2318: {"重组式制造台", 3, 0},

	2901: {"矩阵研究站", 1, 0},
	2902: {"自演化研究站", 3, 0},

	2309: {"化工厂", 1, 0},
	2317: {"量子化工厂", 2, 0},

	1141: {"增产剂 Mk.I", 1.25, 1.125},
	1142: {"增产剂 Mk.II", 1.5, 1.2},
	1143: {"增产剂 Mk.III", 2, 1.25},
}

const (
	itemHydrogen     int16 = 1120
	itemDeuterium    int16 = 1121
	itemSprayCoater  int16 = 2313
	itemFractionator int16 = 2314
	// 避免浮点误差把供需刚好抵消的中间品误判为有余量
	rateEps = 1e-9
)

func computeArea(areas []blueprint.Area) *api.AreaInfo {
	if len(areas) == 0 {
		return nil
	}
	best := areas[0]
	bestSize := int(best.Width) * int(best.Height)
	for _, a := range areas[1:] {
		size := int(a.Width) * int(a.Height)
		if size > bestSize {
			best = a
			bestSize = size
		}
	}
	return &api.AreaInfo{
		Width:  int(best.Width),
		Height: int(best.Height),
		Count:  len(areas),
	}
}

// 游戏规则：配方未标记为不可增产且所有原料均可增产时，增产模式才按额外产出(×1.25)计算，否则改为加速(×2)
func (b *blueprintSvc) canProductive(recipe assets.Proto[assets.RecipeProto]) bool {
	if recipe.Proto.NonProductive {
		return false
	}
	for _, itemID := range recipe.Proto.Items {
		item, ok := b.ItemProtoMap[itemID]
		if !ok || !item.Proto.Productive {
			return false
		}
	}
	return true
}

// 计算新版物品角色与每分钟速率
func (b *blueprintSvc) calcItems(ctx context.Context, buildings []blueprint.Building) ([]*api.ParsedItem, error) {
	increase := false
	hasFractionator := false
	for _, v := range buildings {
		if v.ItemId == itemSprayCoater {
			increase = true
		} else if v.ItemId == itemFractionator {
			hasFractionator = true
		}
	}

	produced := make(map[int16]float64)
	consumed := make(map[int16]float64)
	hasProduced := make(map[int16]bool)
	hasConsumed := make(map[int16]bool)
	rateUnknown := make(map[int16]bool)

	for _, v := range buildings {
		if v.RecipeId == 0 {
			continue
		}
		recipe, ok := b.RecipeProtoMap[int32(v.RecipeId)]
		if !ok {
			continue // logUnknownRecipes 已统一记录
		}
		pSpeedMultiplier := 1.0
		mSpeedMultiplier := 1.0
		if sm, ok := speedMultiplierMap[v.ItemId]; ok {
			pSpeedMultiplier = sm.Multiplier
			mSpeedMultiplier = sm.Multiplier
		}
		if increase && len(v.Parameters) > 0 {
			inc := speedMultiplierMap[1143]
			if v.Parameters[0] == 1 || !b.canProductive(recipe) {
				pSpeedMultiplier *= inc.Multiplier
				mSpeedMultiplier *= inc.Multiplier
			} else {
				pSpeedMultiplier *= inc.Productivity
			}
		}

		// 配方自身既消耗又产出同一物品时（如 X 射线裂解 58、重整精炼 121），先按净值归类
		delta := make(map[int16]float64)
		cyclesPerMin := 60 / (float64(recipe.Proto.TimeSpend) / 60)
		for n, id := range recipe.Proto.Results {
			delta[int16(id)] += cyclesPerMin * float64(recipe.Proto.ResultCounts[n]) * pSpeedMultiplier
		}
		for n, id := range recipe.Proto.Items {
			delta[int16(id)] -= cyclesPerMin * float64(recipe.Proto.ItemCounts[n]) * mSpeedMultiplier
		}
		for id, d := range delta {
			if d > rateEps {
				produced[id] += d
				hasProduced[id] = true
			} else if d < -rateEps {
				consumed[id] += -d
				hasConsumed[id] = true
			}
		}
	}

	// 分馏塔没有配方编号，重氢计为产出、氢计为消耗，两者数量均无法计算
	if hasFractionator {
		hasProduced[itemDeuterium] = true
		rateUnknown[itemDeuterium] = true
		hasConsumed[itemHydrogen] = true
		rateUnknown[itemHydrogen] = true
	}

	// 仅当蓝图还有其他未消耗成品时，未消耗的氢记为副产
	hasOtherFinished := false
	for id := range hasProduced {
		if id != itemHydrogen && !hasConsumed[id] {
			hasOtherFinished = true
			break
		}
	}

	allIDs := make(map[int16]struct{}, len(hasProduced)+len(hasConsumed))
	for id := range hasProduced {
		allIDs[id] = struct{}{}
	}
	for id := range hasConsumed {
		allIDs[id] = struct{}{}
	}

	items := make([]*api.ParsedItem, 0, len(allIDs))
	for id := range allIDs {
		prod := hasProduced[id]
		cons := hasConsumed[id]
		var role string
		var rate *float64

		switch {
		case !prod && cons:
			role = api.ProductRoleInput
			if !rateUnknown[id] {
				r := -consumed[id]
				rate = &r
			}
		case prod && !cons:
			if id == itemHydrogen && hasOtherFinished {
				role = api.ProductRoleByproduct
			} else {
				role = api.ProductRoleMain
			}
			if !rateUnknown[id] {
				r := produced[id]
				rate = &r
			}
		case prod && cons:
			net := produced[id] - consumed[id]
			if rateUnknown[id] || net <= rateEps {
				continue
			}
			role = api.ProductRoleSurplus
			rate = &net
		default:
			continue
		}

		item, ok := b.ItemProtoMap[int32(id)]
		if !ok {
			logger.Ctx(ctx).Error("not found item", zap.Int16("item_id", id))
			continue
		}
		items = append(items, &api.ParsedItem{
			ItemId:   id,
			Name:     item.Name,
			IconPath: item.Proto.IconPath,
			CanBuild: item.Proto.CanBuild,
			Role:     role,
			Rate:     rate,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].ItemId < items[j].ItemId
	})
	return items, nil
}

// calcProduct 保持旧版产量计算逻辑，确保 products 字段与旧服务完全一致
func (b *blueprintSvc) calcProduct(ctx context.Context, buildings []blueprint.Building) []*api.Product {
	productMap := make(map[int16]*api.Product)
	increase := false
	for _, v := range buildings {
		if v.ItemId == itemSprayCoater {
			increase = true
			break
		}
	}
	for _, v := range buildings {
		if v.RecipeId == 0 {
			continue
		}
		recipe, ok := b.RecipeProtoMap[int32(v.RecipeId)]
		if !ok {
			continue // logUnknownRecipes 已统一记录
		}
		pSpeedMultiplier := 1.0
		mSpeedMultiplier := 1.0
		if sm, ok := speedMultiplierMap[v.ItemId]; ok {
			pSpeedMultiplier = sm.Multiplier
			mSpeedMultiplier = sm.Multiplier
		}
		if increase && len(v.Parameters) > 0 {
			inc := speedMultiplierMap[1143]
			if v.Parameters[0] == 1 {
				pSpeedMultiplier *= inc.Multiplier
				mSpeedMultiplier *= inc.Multiplier
			} else {
				pSpeedMultiplier *= inc.Productivity
			}
		}
		cyclesPerMin := 60 / (float64(recipe.Proto.TimeSpend) / 60)
		for n, id := range recipe.Proto.Items {
			speed := cyclesPerMin * float64(recipe.Proto.ItemCounts[n]) * mSpeedMultiplier
			key := int16(id)
			if p, ok := productMap[key]; ok {
				p.Count -= speed
			} else {
				item, ok := b.ItemProtoMap[id]
				if !ok {
					logger.Ctx(ctx).Error("not found item", zap.Int32("item_id", id))
					continue
				}
				productMap[key] = &api.Product{
					ItemId:   key,
					Name:     item.Name,
					IconPath: item.Proto.IconPath,
					Count:    -speed,
					CanBuild: item.Proto.CanBuild,
				}
			}
		}
		for n, id := range recipe.Proto.Results {
			speed := cyclesPerMin * float64(recipe.Proto.ResultCounts[n]) * pSpeedMultiplier
			key := int16(id)
			if p, ok := productMap[key]; ok {
				p.Count += speed
			} else {
				item, ok := b.ItemProtoMap[id]
				if !ok {
					logger.Ctx(ctx).Error("not found item", zap.Int32("item_id", id))
					continue
				}
				productMap[key] = &api.Product{
					ItemId:   key,
					Name:     item.Name,
					IconPath: item.Proto.IconPath,
					Count:    speed,
					CanBuild: item.Proto.CanBuild,
				}
			}
		}
	}
	products := make([]*api.Product, 0, len(productMap))
	for _, v := range productMap {
		v.Count = math.Round(v.Count)
		products = append(products, v)
	}
	sort.Slice(products, func(i, j int) bool {
		return products[i].ItemId < products[j].ItemId
	})
	return products
}

// GetRecipePanel 获取配方面板
func (b *blueprintSvc) GetRecipePanel(ctx context.Context, req *api.GetRecipePanelRequest) (*api.GetRecipePanelResponse, error) {
	return &api.GetRecipePanelResponse{
		RecipePanel: b.RecipePanel,
	}, nil
}

func (b *blueprintSvc) IconInfo(ctx context.Context, itemId int) (*blueprint_entity.IconInfo, error) {
	item, ok := b.IconPathMap[int32(itemId)]
	if !ok {
		return nil, errors.New("not found item")
	}
	return item, nil
}

// replaceMap 把替换规则整理成 来源编号 → 目标编号，没选目标的跳过
func replaceMap(rules []*api.Replace, id func(*api.ReplaceItem) int) (map[int16]int16, error) {
	valid := func(item *api.ReplaceItem) bool {
		return id(item) > 0 && id(item) <= math.MaxInt16
	}
	m := make(map[int16]int16, len(rules))
	for _, v := range rules {
		if v == nil || v.Source == nil || !valid(v.Source) || v.Target != nil && !valid(v.Target) {
			return nil, httputils.NewBadRequestError(-1, "替换规则不正确")
		}
		if v.Target != nil {
			m[int16(id(v.Source))] = int16(id(v.Target))
		}
	}
	return m, nil
}

// ReplaceBlueprint 替换蓝图配方和建筑
func (b *blueprintSvc) ReplaceBlueprint(ctx context.Context, req *api.ReplaceBlueprintRequest) (*api.ReplaceBlueprintResponse, error) {
	replaceBuildingMap, err := replaceMap(req.Building, func(v *api.ReplaceItem) int { return v.ItemID })
	if err != nil {
		return nil, err
	}
	replaceRecipeMap, err := replaceMap(req.Recipe, func(v *api.ReplaceItem) int { return v.ID })
	if err != nil {
		return nil, err
	}
	// 先占名额再取蓝图，排队的请求不会各自拿着一份代码
	release, err := decodeSlots.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	m, err := blueprint_repo.Blueprint().Find(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, httputils.NewNotFoundError(-1, "蓝图不存在")
	}
	blueprint, err := blueprint.Decode(m.Blueprint)
	if err != nil {
		return nil, err
	}
	for k, v := range blueprint.Buildings {
		if newId, ok := replaceBuildingMap[v.ItemId]; ok {
			blueprint.Buildings[k].ItemId = newId
		}
		if v.RecipeId == 0 {
			continue
		}
		if newId, ok := replaceRecipeMap[v.RecipeId]; ok {
			blueprint.Buildings[k].RecipeId = newId
		}
	}
	code, err := blueprint.Encode()
	if err != nil {
		return nil, err
	}
	return &api.ReplaceBlueprintResponse{Blueprint: code}, nil
}
