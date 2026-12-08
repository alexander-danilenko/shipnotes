package conditions

// Registry lists every condition a routing rule can use, in the order the
// docs present them.
var Registry = []Definition{
	Subject,
	Body,
	AlreadyShipped,
	TicketFilterMatch,
	TicketStatusLabel,
	TicketTitle,
	TicketProjectCode,
	TicketProjectName,
}

// Lookup returns the condition registered under key.
func Lookup(key string) (Definition, bool) {
	for _, definition := range Registry {
		if definition.Key == key {
			return definition, true
		}
	}

	return Definition{}, false
}
