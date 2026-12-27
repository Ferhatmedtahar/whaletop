package docker

import "testing"

func TestExitText(t *testing.T) {
	for _, c := range []struct {
		code int
		oom  bool
		tag  string
		text string
	}{
		{137, false, "killed", "exit 137: killed, often out of memory"},
		{137, true, "out of mem", "exit 137: out of memory"},
		{139, false, "segfault", "exit 139: segfault"},
		{127, false, "not found", "exit 127: command not found"},
		{129, false, "signal 1", "exit 129: killed by signal 1"},
		{3, false, "", "exit 3"},
	} {
		if got := ExitTag(c.code, c.oom); got != c.tag {
			t.Errorf("ExitTag(%d, %v) = %q, want %q", c.code, c.oom, got, c.tag)
		}
		if got := ExitText(c.code, c.oom); got != c.text {
			t.Errorf("ExitText(%d, %v) = %q, want %q", c.code, c.oom, got, c.text)
		}
	}
}
