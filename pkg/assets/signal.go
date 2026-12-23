package assets

type SignalProtoSet struct {
	ProtoSet[SignalProto]
}

type SignalProto struct {
	GridIndex int32
	IconPath  string
}
