package execx

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestHelperProcess(t *testing.T) {
	if os.Getenv("PAKUVALNIA_EXEC_HELPER") != "1" {
		return
	}
	switch os.Getenv("PAKUVALNIA_EXEC_CASE") {
	case "env":
		_, _ = os.Stdout.WriteString(os.Getenv("GITHUB_TOKEN") + "|" + os.Getenv("HOME"))
	case "large":
		_, _ = os.Stdout.WriteString(strings.Repeat("x", MaxOutput+1))
	case "sleep":
		time.Sleep(10 * time.Second)
	case "failure":
		_, _ = os.Stderr.WriteString("unsafe-secret")
		os.Exit(12)
	}
	os.Exit(0)
}

func TestRunner(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_TOKEN", "unsafe-secret")
	home := t.TempDir()
	env := Environment(home, nil)
	env = append(env, "PAKUVALNIA_EXEC_HELPER=1", "PAKUVALNIA_EXEC_CASE=env", "GORACE=atexit_sleep_ms=0")
	result, err := Run(context.Background(), Command{Path: exe, Args: []string{"-test.run=^TestHelperProcess$"}, Env: env, Timeout: 3 * time.Second})
	if err != nil || result.Stdout != "|"+home {
		t.Fatalf("environment leak: %q %v", result.Stdout, err)
	}
	for _, name := range []string{"large", "sleep", "failure"} {
		t.Run(name, func(t *testing.T) {
			env := []string{"PAKUVALNIA_EXEC_HELPER=1", "PAKUVALNIA_EXEC_CASE=" + name, "GORACE=atexit_sleep_ms=0"}
			timeout := 3 * time.Second
			if name == "sleep" {
				timeout = 100 * time.Millisecond
			}
			_, err := Run(context.Background(), Command{Path: exe, Args: []string{"-test.run=^TestHelperProcess$"}, Env: env, Timeout: timeout})
			if err == nil || strings.Contains(err.Error(), "unsafe-secret") {
				t.Fatalf("expected bounded safe failure: %v", err)
			}
			if name == "large" {
				failure, ok := err.(*ToolError)
				if !ok || failure.Kind != "output limit exceeded" {
					t.Fatalf("output bound was not reached: %v", err)
				}
			}
		})
	}
	if _, err := Run(context.Background(), Command{Path: "/no/such/tool", Env: []string{}}); err == nil {
		t.Fatal("accepted missing tool")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatal("Go missing from test environment")
	}
}

func TestEnvironmentDropsRelativePaths(t *testing.T) {
	t.Setenv("PATH", ".:relative:"+os.TempDir())
	t.Setenv("GIT_CONFIG_COUNT", "1")
	for _, item := range Environment(t.TempDir(), nil) {
		if strings.HasPrefix(item, "PATH=") && strings.Contains(item, "relative") {
			t.Fatal(item)
		}
		if strings.HasPrefix(item, "GIT_CONFIG_COUNT=") {
			t.Fatal(item)
		}
	}
}
