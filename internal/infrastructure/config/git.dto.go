package config

// Git holds where the release range starts and which ref holds shipped work.
type Git struct {
	Remote     string `yaml:"remote"`
	LastRef    string `yaml:"last_ref"`
	ShippedRef string `yaml:"shipped_ref"`
}
