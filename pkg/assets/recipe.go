package assets

type RecipeProtoSet struct {
	ProtoSet[RecipeProto]
}

type RecipeProto struct {
	Type          ERecipeType
	Handcraft     bool
	Explicit      bool
	TimeSpend     int32   // 速度, 每分钟多少个
	Items         []int32 // 入
	ItemCounts    []int32 // 入数量
	Results       []int32 // 出
	ResultCounts  []int32 // 出数量
	GridIndex     int32
	IconPath      string
	Description   string
	NonProductive bool
}

type ERecipeType int32

const (
	None ERecipeType = iota
	Smelt
	Chemical
	Refine
	Assemble
	Particle
	Exchange
	PhotonStore
	Fractionate
	Research = 15
)
