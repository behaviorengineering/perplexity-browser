//go:build windows

package cdp

import "os/exec"

// ownProcessGroup does nothing on Windows. Process groups there do not carry stop signals the way they do
// on macOS and Linux, and a supervisor's Job Object allows no breakaway, so Chrome stays wherever its parent is.
func ownProcessGroup(_ *exec.Cmd) {}
