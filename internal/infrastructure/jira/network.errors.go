package jira

import (
	"fmt"
	"net/url"
	"strings"
)

// NetworkError means we could not reach the Jira API at all (DNS, connection,
// timeout, VPN interference, and so on). Its message gives detailed, actionable
// troubleshooting guidance.
type NetworkError struct {
	BaseURL string
	Cause   error
}

func (e *NetworkError) Error() string {
	hostname := "unknown"
	if parsed, err := url.Parse(e.BaseURL); err == nil && parsed.Hostname() != "" {
		hostname = parsed.Hostname()
	}

	lines := []string{
		"Failed to connect to Jira API at " + e.BaseURL,
		"",
		fmt.Sprintf("Error: %s", e.Cause),
		"",
		"Possible causes:",
		"  • Network connectivity issues",
		"  • Corporate firewall or proxy blocking the request",
		"  • Cloudflare Warp VPN may be interfering with network requests",
		"",
		"Troubleshooting steps:",
		"  1. Check your internet connection",
		"  2. Verify Jira URL is accessible: " + e.BaseURL,
		"  3. If using Cloudflare Warp VPN, try disabling it temporarily",
		"  4. Check if corporate firewall/proxy requires configuration",
		"  5. Verify DNS resolution for: " + hostname,
	}

	return strings.Join(lines, "\n")
}

func (e *NetworkError) Unwrap() error { return e.Cause }
