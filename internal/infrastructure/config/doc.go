// Package config loads and validates the shipnotes configuration. It is an
// infrastructure adapter: it reads .shipnotes.yml and .shipnotes.local.yml,
// applies env-var and flag overrides, runs the three validation gates, and
// produces a Config the cli turns into the run's settings.
//
// The flow is LoadFiles (gates 1 and 2), then LoadEnvFiles, then Finalize with
// EnvOverrides and the flag overrides (gate 3). Each gate reports every problem
// at once, so the user can fix them in a single pass.
package config
