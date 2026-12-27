// Package config reads whaletop's optional settings file.
package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Crew    string
	View    string
	Project string
	Nap     time.Duration
	Notify  bool
}

// Path is where whaletop looks for its settings, such as ~/.config/whaletop/config.toml.
func Path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "whaletop", "config.toml")
}

// Load reads the file at path. A missing file is not an error.
func Load(path string) (Config, error) {
	var c Config
	if path == "" {
		return c, nil
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		line = stripComment(line)
		if line == "" || strings.HasPrefix(line, "[") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return c, fmt.Errorf("%s line %d: expected key = value", path, n)
		}
		key, val = strings.TrimSpace(key), strings.Trim(strings.TrimSpace(val), `"'`)
		switch key {
		case "crew":
			c.Crew = val
		case "view":
			c.View = val
		case "project":
			c.Project = val
		case "nap":
			d, err := time.ParseDuration(val)
			if err != nil {
				return c, fmt.Errorf("%s line %d: nap should look like 3m or 90s", path, n)
			}
			c.Nap = d
		case "notify":
			b, err := strconv.ParseBool(val)
			if err != nil {
				return c, fmt.Errorf("%s line %d: notify should be true or false", path, n)
			}
			c.Notify = b
		default:
			return c, fmt.Errorf("%s line %d: unknown setting %q", path, n, key)
		}
	}
	return c, sc.Err()
}

func stripComment(line string) string {
	quoted := false
	for i, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
		case r == '#' && !quoted:
			return strings.TrimSpace(line[:i])
		}
	}
	return line
}
