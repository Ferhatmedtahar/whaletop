package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(p, []byte("# whaletop\ncrew = \"whale\"\nview = \"networks\"\nnap = \"10m\"  # longer naps\nnotify = true\n"), 0o644)
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Crew != "whale" || c.View != "networks" || c.Nap != 10*time.Minute || !c.Notify {
		t.Errorf("got %+v", c)
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing.toml")); err != nil {
		t.Errorf("missing file: %v", err)
	}
	os.WriteFile(p, []byte("colour = red\n"), 0o644)
	if _, err := Load(p); err == nil {
		t.Error("unknown key should fail")
	}
}
