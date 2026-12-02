//go:build darwin || linux

package execx

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCompletedCommandCleansDescendants(t *testing.T) {
	for _, exit := range []string{"0", "7"} {
		t.Run(exit, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "late")
			script := `( : > "$1.ready"; sleep 0.5; : > "$1" ) </dev/null >/dev/null 2>&1 &
while [ ! -f "$1.ready" ]; do sleep 0.01; done
exit "$2"`
			result, err := Run(context.Background(), Command{Path: "/bin/sh", Args: []string{"-c", script, "child-proof", marker, exit}, Env: Environment(t.TempDir(), nil), Timeout: 3 * time.Second})
			if (err == nil) != (exit == "0") || result.ExitCode < 0 {
				t.Fatalf("unexpected parent exit: %+v %v", result, err)
			}
			if _, err := os.Stat(marker + ".ready"); err != nil {
				t.Fatal("child never started", err)
			}
			time.Sleep(700 * time.Millisecond)
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatal("descendant survived command completion")
			}
		})
	}
}
