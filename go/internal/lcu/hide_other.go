//go:build !windows

package lcu

import "os/exec"

func hideWindow(*exec.Cmd) {}
