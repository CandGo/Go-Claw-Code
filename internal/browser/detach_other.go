//go:build !windows

package browser

import "os/exec"

// Keep the default process attributes on non-Windows systems.
func setDetachAttr(*exec.Cmd) {}
