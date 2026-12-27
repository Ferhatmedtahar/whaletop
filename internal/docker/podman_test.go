package docker

import "testing"

func TestShortImage(t *testing.T) {
	for in, want := range map[string]string{
		"docker.io/library/nginx:alpine": "nginx:alpine",
		"docker.io/grafana/grafana":      "grafana/grafana",
		"ghcr.io/owner/app:1":            "ghcr.io/owner/app:1",
		"nginx":                          "nginx",
	} {
		if got := ShortImage(in); got != want {
			t.Errorf("ShortImage(%q) = %q, want %q", in, got, want)
		}
	}
}
