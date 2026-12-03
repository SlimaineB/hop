//go:build windows

package web

import (
	"os/exec"
	"time"
)

func configureAppCommand(cmd *exec.Cmd) {
	cmd.WaitDelay = 2 * time.Second
}
