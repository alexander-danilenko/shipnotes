// Package config loads and validates the shipnotes configuration. It is an
// infrastructure adapter: it layers .shipnotes.yml and .shipnotes.local.yml
// over the embedded default config (templates/default.config_template.yml, the
// one source of defaults), applies env-var and flag overrides, runs the three
// validation gates, and produces a Config the cli turns into the run's
// settings. The routing rules in it are complete domain rules, ready to run.
//
// Load is the one entry point. It runs loadFiles (gates 1 and 2), then
// loadConfiguredEnvFiles, then finalize with the env and the flag overrides
// (gate 3). Each gate reports every problem at once, with its key and source,
// so the user can fix them in a single pass.
//
// The yaml tags of Config and the types it holds are the config file format. A
// test keeps them in step with schema/shipnotes.schema.json.
package config
