package main

import "testing"

func TestReleaseVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build string
		want  string
	}{
		{name: "tagged release", build: "v1.2.0", want: "1.2.0"},
		{name: "local build without git", build: "(devel)", want: "dev"},
		{name: "commit after a tag", build: "v1.2.1-0.20261209201500-abcdef123456", want: "dev"},
		{name: "uncommitted changes", build: "v1.2.0+dirty", want: "dev"},
		{name: "no build info", build: "", want: "dev"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := releaseVersion(test.build); got != test.want {
				t.Errorf("releaseVersion(%q) = %q, want %q", test.build, got, test.want)
			}
		})
	}
}
