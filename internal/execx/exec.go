package execx

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const MaxOutput = 64 * 1024

type Command struct {
	Path    string
	Args    []string
	Dir     string
	Env     []string
	Timeout time.Duration
}

type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

type ToolError struct{ Kind string }

func (e *ToolError) Error() string { return "tool execution failed: " + e.Kind }

type boundedBuffer struct {
	buffer   bytes.Buffer
	overflow bool
}

func (b *boundedBuffer) String() string { return b.buffer.String() }

func (b *boundedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	available := MaxOutput - b.buffer.Len()
	if len(p) > available {
		b.overflow = true
		p = p[:available]
	}
	_, _ = b.buffer.Write(p)
	return n, nil
}

func Run(ctx context.Context, command Command) (Result, error) {
	if command.Timeout <= 0 {
		command.Timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, command.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command.Path, command.Args...)
	cmd.Dir = command.Dir
	cmd.Env = append([]string{}, command.Env...)
	cmd.WaitDelay = 2 * time.Second
	configureProcess(cmd)
	defer cleanupProcess(cmd)
	var stdout, stderr boundedBuffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result := Result{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: -1}
	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	}
	if ctx.Err() != nil {
		return result, &ToolError{Kind: "deadline or cancellation"}
	}
	if stdout.overflow || stderr.overflow {
		return result, &ToolError{Kind: "output limit exceeded"}
	}
	if err != nil {
		return result, &ToolError{Kind: "nonzero exit or unavailable executable"}
	}
	return result, nil
}

// Environment supplies only engine-owned configuration and selected cache/path
// settings. A fresh home prevents tools from loading user credentials or profiles.
func Environment(home string, toolDirs []string) []string {
	values := map[string]string{
		"HOME": home, "USERPROFILE": home, "GOPATH": filepath.Join(home, "go"),
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"), "XDG_CACHE_HOME": filepath.Join(home, ".cache"), "XDG_STATE_HOME": filepath.Join(home, ".state"),
		"GOENV": "off", "GOWORK": "off", "GOTOOLCHAIN": "auto", "GOPROXY": "https://proxy.golang.org", "GOSUMDB": "sum.golang.org",
		"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": filepath.Join(home, ".gitconfig"), "GIT_OPTIONAL_LOCKS": "0", "GIT_TERMINAL_PROMPT": "0", "GCM_INTERACTIVE": "Never",
		"LANG": "C", "LC_ALL": "C", "TZ": "UTC", "SYFT_CHECK_FOR_APP_UPDATE": "false",
	}
	for _, key := range []string{"TMPDIR", "TMP", "TEMP", "SystemRoot", "SYSTEMROOT", "SystemDrive", "PATHEXT", "COMSPEC", "GOCACHE", "GOMODCACHE"} {
		if value, ok := os.LookupEnv(key); ok {
			values[key] = value
		}
	}
	if values["GOCACHE"] == "" {
		if cache, err := os.UserCacheDir(); err == nil {
			values["GOCACHE"] = filepath.Join(cache, "go-build")
		}
	}
	if values["GOMODCACHE"] == "" {
		goPath := os.Getenv("GOPATH")
		if goPath == "" {
			if userHome, err := os.UserHomeDir(); err == nil {
				goPath = filepath.Join(userHome, "go")
			}
		}
		if paths := filepath.SplitList(goPath); len(paths) > 0 {
			values["GOMODCACHE"] = filepath.Join(paths[0], "pkg", "mod")
		}
	}
	var paths []string
	for _, path := range append(append([]string{}, toolDirs...), filepath.SplitList(os.Getenv("PATH"))...) {
		if filepath.IsAbs(path) {
			paths = append(paths, path)
		}
	}
	values["PATH"] = strings.Join(paths, string(os.PathListSeparator))
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	env := make([]string, 0, len(keys))
	for _, key := range keys {
		env = append(env, key+"="+values[key])
	}
	return env
}
