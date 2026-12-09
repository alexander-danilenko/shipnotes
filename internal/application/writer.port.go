package application

// Writer persists the rendered notes and reports the final path. The fileoutput
// adapter implements it. It is an application port because writing the document
// is orchestration plumbing, not domain logic.
type Writer interface {
	Write(content, path string) (string, error)
}
