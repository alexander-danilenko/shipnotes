package config

// Op is how an override changes the current value of its key.
type Op string

// The override operations. Append and Prepend work only on list keys (R9).
const (
	OpReplace Op = "="
	OpAppend  Op = "+="
	OpPrepend Op = "^="
)
