package execx

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCredentialAudit(t *testing.T) {
	for _, config := range []string{
		"[remote \"origin\"]\nurl = https://github.com/riidii-md/fixture.git\n",
		"[http \"https://github.com/\"]\nextraheader = AUTHORIZATION: sentinel\n",
		"[credential]\nhelper = store\n",
		"[include]\npath = /outside/sentinel\n",
	} {
		root, home, temp := t.TempDir(), t.TempDir(), t.TempDir()
		if err := os.Mkdir(filepath.Join(root, ".git"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		err := CheckCredentials(context.Background(), root, temp, home)
		if (err == nil) != (config[1:7] == "remote") {
			t.Fatalf("wrong audit outcome: %v", err)
		}
	}
}

func TestCredentialFiles(t *testing.T) {
	for _, location := range []string{"home", "temp"} {
		root, home, temp := t.TempDir(), t.TempDir(), t.TempDir()
		if err := os.Mkdir(filepath.Join(root, ".git"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ".git", "config"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		filename := filepath.Join(home, ".netrc")
		if location == "temp" {
			filename = filepath.Join(temp, "git-credentials-sentinel.config")
		}
		if err := os.WriteFile(filename, []byte("sentinel"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := CheckCredentials(context.Background(), root, temp, home); err == nil {
			t.Fatal("accepted persisted credential file")
		}
	}
}

func TestRemoteCredentialURLs(t *testing.T) {
	for _, scenario := range []struct {
		name, config string
		allowed      bool
	}{
		{"https", "[remote \"origin\"]\nurl = https://github.com/owner/repo.git\n", true},
		{"ssh", "[remote \"origin\"]\nurl = git@github.com:owner/repo.git\n", true},
		{"fetch-token", "[remote \"origin\"]\nurl = https://synthetic-token@github.com/owner/repo.git\n", false},
		{"push-password", "[remote \"origin\"]\npushurl = https://user:synthetic-password@github.com/owner/repo.git\n", false},
		{"rewrite-value", "[url \"https://github.com/\"]\ninsteadOf = https://synthetic-token@github.com/\n", false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			root, home, temp := t.TempDir(), t.TempDir(), t.TempDir()
			if err := os.Mkdir(filepath.Join(root, ".git"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte(scenario.config), 0600); err != nil {
				t.Fatal(err)
			}
			if err := CheckCredentials(context.Background(), root, temp, home); (err == nil) != scenario.allowed {
				t.Fatalf("credential URL acceptance differs: %v", err)
			}
		})
	}
}
