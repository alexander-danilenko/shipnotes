package config

// committedTokenWarning returns a warning when the main config file, which is
// meant to be committed, holds a plain jira.token. A token in
// .shipnotes.local.yml, an env file or the environment stays on one machine, so
// it is not warned about, and neither is a $NAME reference to one. ok is false
// when there is nothing to warn about, or when there is no main file (nil).
func committedTokenWarning(main *configDocument) (warning string, ok bool) {
	if main == nil {
		return "", false
	}

	token := nodeAt(main.Root, "jira.token")
	if token == nil || token.Value == "" {
		return "", false
	}

	if _, isRef := envRefName(token.Value); isRef {
		return "", false // ${NAME} names a variable; the secret is elsewhere.
	}

	return main.Path + ": jira.token is a plain value in a committed file; " +
		"move it to an env file and refer to it as ${NAME}, or to .shipnotes.local.yml", true
}
