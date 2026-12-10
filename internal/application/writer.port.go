package application

// Writer persists the rendered notes and reports where they went. The fileoutput
// adapter writes a file and reports its path; the stdoutput adapter writes to
// standard output and reports "stdout". It is an application port because
// writing the document is orchestration plumbing, not domain logic.
type Writer interface {
	Write(content, path string) (string, error)
}
