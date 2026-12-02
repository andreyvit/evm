package kvo

// ValueKind describes the representation a logical property uses.
type ValueKind int

// Property kinds distinguish words, scalar data, maps, and lists.
const (
	ValueKindUnknown ValueKind = iota
	ValueKindWord
	ValueKindMap
	ValueKindScalarData
	ValueKindPIIData
	ValueKindList
)
