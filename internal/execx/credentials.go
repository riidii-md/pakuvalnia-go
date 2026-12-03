package execx

import (
	"context"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func CheckCredentials(ctx context.Context, repository, temp, home string) error {
	gitDir := filepath.Join(repository, ".git")
	info, err := os.Lstat(gitDir)
	if err != nil || !info.IsDir() {
		return errors.New("credential audit requires an ordinary disposable Git checkout")
	}
	privateHome, err := os.MkdirTemp(temp, "pakuvalnia-audit-home-")
	if err != nil {
		return errors.New("cannot create credential audit workspace")
	}
	defer os.RemoveAll(privateHome)
	for _, file := range []string{filepath.Join(gitDir, "config"), filepath.Join(gitDir, "config.worktree"), filepath.Join(home, ".gitconfig"), filepath.Join(home, ".config", "git", "config")} {
		info, err := os.Lstat(file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || info.Size() > 1024*1024 {
			return errors.New("unsafe or unreadable Git credential configuration")
		}
		result, err := Run(ctx, Command{Path: "git", Args: []string{"config", "--file", file, "--no-includes", "--null", "--list"}, Dir: repository, Env: Environment(privateHome, nil), Timeout: 10 * time.Second})
		if err != nil {
			return errors.New("cannot audit Git configuration")
		}
		for _, row := range strings.Split(result.Stdout, "\x00") {
			key, value, _ := strings.Cut(row, "\n")
			key = strings.ToLower(key)
			parsed, parseErr := url.Parse(strings.TrimSpace(value))
			if parseErr == nil && parsed.User != nil {
				return errors.New("credential-bearing Git URL is present")
			}
			if strings.HasPrefix(key, "credential.") || strings.HasSuffix(key, ".extraheader") || strings.HasPrefix(key, "include.") || strings.HasPrefix(key, "includeif.") || key == "core.sshcommand" || strings.HasPrefix(key, "filter.") || key == "core.fsmonitor" && value != "false" || strings.HasPrefix(key, "url.") && strings.Contains(key, "@") {
				return errors.New("persisted authentication or executable Git configuration is present")
			}
		}
	}
	for _, relative := range []string{".git-credentials", ".netrc", "_netrc", ".npmrc", ".pypirc", filepath.Join(".config", "git", "credentials"), filepath.Join(".config", "gh", "hosts.yml"), filepath.Join("AppData", "Roaming", "GitHub CLI", "hosts.yml")} {
		if _, err := os.Lstat(filepath.Join(home, relative)); !os.IsNotExist(err) {
			return errors.New("persisted credential file is present")
		}
	}
	ssh := filepath.Join(home, ".ssh")
	if info, err := os.Lstat(ssh); err == nil {
		if !info.IsDir() {
			return errors.New("unsafe SSH configuration directory")
		}
		entries, err := os.ReadDir(ssh)
		if err != nil {
			return errors.New("cannot audit SSH configuration")
		}
		for _, entry := range entries {
			if entry.Name() != "known_hosts" && entry.Name() != "known_hosts.old" && !strings.HasSuffix(entry.Name(), ".pub") {
				return errors.New("SSH credentials or configuration are present")
			}
		}
	} else if !os.IsNotExist(err) {
		return errors.New("cannot audit SSH configuration")
	}
	return filepath.WalkDir(temp, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return errors.New("cannot audit runner temporary credentials")
		}
		base := strings.ToLower(entry.Name())
		if strings.HasPrefix(base, "git-credentials-") || base == ".git-credentials" || base == ".netrc" || base == "_netrc" {
			return errors.New("runner temporary credential file is present")
		}
		return nil
	})
}
