package execx

import "os/exec"

func configureProcess(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return cmd.Process.Kill() }
}

func cleanupProcess(_ *exec.Cmd) {}
