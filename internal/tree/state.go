package tree

// State is the tri-state selection for a node (Arq-style).
type State int

const (
	// Checked means this node and all descendants are included in the backup.
	Checked State = iota
	// Unchecked means this node is excluded from the backup.
	Unchecked
	// Partial means some descendants are included and some are excluded.
	Partial
)

func (s State) String() string {
	switch s {
	case Checked:
		return "checked"
	case Unchecked:
		return "unchecked"
	case Partial:
		return "partial"
	default:
		return "unknown"
	}
}

// Symbol returns a compact checkbox glyph for the TUI.
func (s State) Symbol() string {
	switch s {
	case Checked:
		return "[x]"
	case Unchecked:
		return "[ ]"
	case Partial:
		return "[-]"
	default:
		return "[?]"
	}
}

// BaseSymbol is shown for nodes excluded by a base/global pattern file.
func BaseSymbol() string {
	return "[#]"
}
