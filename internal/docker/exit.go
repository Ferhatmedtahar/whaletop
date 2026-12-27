package docker

import "fmt"

var exitCodes = map[int][2]string{
	1:   {"error", "the app exited with an error"},
	125: {"run failed", "the engine couldn't start it"},
	126: {"can't run", "the command can't be run"},
	127: {"not found", "command not found"},
	130: {"interrupted", "interrupted"},
	134: {"aborted", "aborted"},
	137: {"killed", "killed, often out of memory"},
	139: {"segfault", "segfault"},
	143: {"stopped", "stopped"},
}

// ExitTag is a word or two on what an exit code means, for tight spaces.
func ExitTag(code int, oom bool) string {
	if oom {
		return "out of mem"
	}
	if e, ok := exitCodes[code]; ok {
		return e[0]
	}
	if code > 128 && code < 160 {
		return fmt.Sprintf("signal %d", code-128)
	}
	return ""
}

// ExitText is "exit N" with a short explanation when one is known.
func ExitText(code int, oom bool) string {
	s := fmt.Sprintf("exit %d", code)
	switch e, ok := exitCodes[code]; {
	case oom:
		return s + ": out of memory"
	case ok:
		return s + ": " + e[1]
	case code > 128 && code < 160:
		return fmt.Sprintf("%s: killed by signal %d", s, code-128)
	}
	return s
}
