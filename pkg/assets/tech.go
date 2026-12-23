package assets

type TechProtoSet struct {
	ProtoSet[TechProto]
}

type TechProto struct {
	Desc                  string
	Conclusion            string
	Published             bool
	IsHiddenTech          bool
	IsObsolete            bool
	PreItem               []int32
	Level                 int32
	MaxLevel              int32
	LevelCoef1            int32
	LevelCoef2            int32
	IconPath              string
	IsLabTech             bool
	PreTechs              []int32
	PreTechsImplicit      []int32
	PreTechsMax           bool
	Items                 []int32
	ItemPoints            []int32
	PropertyOverrideItems []int32
	PropertyItemCounts    []int32
	HashNeeded            int64
	UnlockRecipes         []int32
	UnlockFunctions       []int32
	UnlockValues          []float64
	AddItems              []int32
	AddItemCounts         []int32
	Position              Vector2
}
