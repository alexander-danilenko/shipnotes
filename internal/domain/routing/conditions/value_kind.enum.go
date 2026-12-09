package conditions

// ValueKind is the type of value a condition takes in the config.
type ValueKind int

const (
	// Regex is one regex written /pattern/flags.
	Regex ValueKind = iota + 1
	// Bool is true or false.
	Bool
)
