package blueprint

import (
	"github.com/codfrm/cago/pkg/utils/httputils"
	"github.com/codfrm/cago/server/mux"
	"github.com/dsp2b/dsp2b-go/pkg/blueprint"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Tag struct {
	ItemId   int    `json:"item_id"`
	Name     string `json:"name"`
	IconPath string `json:"icon_path"`
}

// CreateRequest 创建蓝图
type CreateRequest struct {
	mux.Meta    `path:"/blueprint" method:"POST"`
	Blueprint   string               `json:"blueprint"`   // 蓝图代码
	Collections []primitive.ObjectID `json:"collections"` // 蓝图集id
	Title       string               `json:"title"`       // 蓝图标题
	Description string               `json:"description"` // 蓝图描述
	Products    []*Product           `json:"products"`    // 蓝图产物
	PicList     []string             `json:"pic_list"`    // 蓝图图片
	Tags        []*Tag               `json:"tags"`
}

type CreateResponse struct {
	ID primitive.ObjectID `json:"id"`
}

type Blueprint struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Blueprint   string `json:"blueprint"`
}

type Item struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// ListRequest 蓝图列表
type ListRequest struct {
	mux.Meta              `path:"/blueprint" method:"GET"`
	httputils.PageRequest `form:",inline"`
}

type ListResponse struct {
	httputils.PageResponse[*Item] `json:",inline"`
}

type DetailRequest struct {
	mux.Meta `path:"/blueprint/:id" method:"GET"`
	ID       string `uri:"id"`
}

type DetailResponse struct {
	Blueprint `json:",inline"`
}

// ParseRequest 蓝图解析
type ParseRequest struct {
	mux.Meta  `path:"/blueprint/parse" method:"POST"`
	Blueprint string `form:"blueprint" json:"blueprint" binding:"required"`
}

type Building struct {
	ItemId    int16   `json:"item_id"`
	Name      string  `json:"name"`
	IconPath  string  `json:"icon_path"`
	Count     int     `json:"count"`
	RecipeIds []int16 `json:"recipe_ids,omitempty"` // 该建筑类型上跑过的配方 id（去重），黑盒识别用
}

// 堆叠特征：蓝图里「同一位置（同 area + XY）同一种建筑」的最大层数，以及传送带「同位置同朝向」的最大层数。
// 游戏正常放置一个位置只能有一个建筑（少数有科技允许垂直串联），叠了就是仙术蓝图。
// 规则来源（反编译 0.10.35 Assembly-CSharp，BuildTool_Click.cs:1265 / GameHistoryData）：
//   - 研究站/储物仓/储液罐/分流器 可垂直串联，层数由科技决定（研究站上限 15、其它 8）
//   - 其它建筑没有任何叠放规则
//   - 传送带/分拣器可立体交叉但「同位置同朝向」叠不了
type StackInfo struct {
	// 每种建筑（item_id）的最大层数，只记 ≥2 的
	PerItem map[int16]int32 `json:"per_item,omitempty"`
	// 传送带/分拣器「同位置同朝向」的最大层数（≥3 就是垂直堆叠仙术）
	BeltSameYawMax int32 `json:"belt_same_yaw_max,omitempty"`
}

type AreaInfo struct {
	Width  int `json:"width"`
	Height int `json:"height"`
	Count  int `json:"count"`
}

type ParseResponse struct {
	Blueprint blueprint.Blueprint `json:"blueprint"`
	Buildings []*Building         `json:"buildings"`
	Products  []*Product          `json:"products"`
	Items     []*ParsedItem       `json:"items"`
	Stack     *StackInfo          `json:"stack,omitempty"`
	Area      *AreaInfo           `json:"area,omitempty"`
	// 混带识别结果，只作为作者发布时的默认值；没有混带时也输出 false
	MixedBelt bool `json:"mixed_belt"`
}

const (
	ProductRoleMain      = "main"
	ProductRoleByproduct = "byproduct"
	ProductRoleSurplus   = "surplus"
	ProductRoleInput     = "input"
)

type ParsedItem struct {
	ItemId   int16    `json:"item_id"`
	Name     string   `json:"name"`
	IconPath string   `json:"icon_path"`
	CanBuild bool     `json:"can_build"`
	Role     string   `json:"role"`
	Rate     *float64 `json:"rate"`
}

type Product struct {
	ItemId   int16   `json:"item_id"`
	Name     string  `json:"name"`
	IconPath string  `json:"icon_path"`
	Count    float64 `json:"count"`
	CanBuild bool    `json:"can_build"`
}

// GetRecipePanelRequest 获取配方面板
type GetRecipePanelRequest struct {
	mux.Meta `path:"/blueprint/recipe_panel" method:"GET"`
}

type GetRecipePanelResponse struct {
	RecipePanel `json:",inline"`
}

type RecipePanel struct {
	ThingPanel    [9][14]RecipePanelItem `json:"thing_panel"`
	BuildingPanel [8][14]RecipePanelItem `json:"building_panel"`
}

type RecipePanelItem struct {
	ID       int32   `json:"id"`
	ItemID   int32   `json:"item_id"`
	Name     string  `json:"name"`
	IconPath string  `json:"icon_path"`
	Upgrades []int32 `json:"upgrades"`
}

type ReplaceItem struct {
	ID       int    `json:"id"`
	ItemID   int    `json:"item_id"`
	Name     string `json:"name"`
	IconPath string `json:"icon_path"`
	Upgrades []int  `json:"upgrades"`
}

type Replace struct {
	Source *ReplaceItem `json:"source"`
	Target *ReplaceItem `json:"target,omitempty"`
}

// ReplaceBlueprintRequest 替换蓝图配方和建筑
type ReplaceBlueprintRequest struct {
	mux.Meta `path:"/blueprint/:id/replace" method:"POST"`
	ID       primitive.ObjectID `uri:"id"`
	Building []*Replace         `json:"building"`
	Recipe   []*Replace         `json:"recipe"`
}

type ReplaceBlueprintResponse struct {
	Blueprint string `json:"blueprint"`
}

// PostCollectionRequest 创建蓝图集
type PostCollectionRequest struct {
	Title  string `json:"title"`
	Parent string `json:"parent"`
	Public int    `json:"public"`
}

type PostCollectionResponse string
