package workflow

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/riidii-md/pakuvalnia-go/internal/toolchain"
	"go.yaml.in/yaml/v3"
)

func TestWorkflowAuthorityAndPins(t *testing.T) {
	files, err := filepath.Glob("../../.github/workflows/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatal("workflow files missing")
	}
	sha := regexp.MustCompile(`^[^@]+@[0-9a-f]{40}$`)
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var workflow struct {
				Permissions map[string]string `yaml:"permissions"`
				Jobs        map[string]struct {
					Permissions map[string]string `yaml:"permissions"`
					Steps       []struct {
						Uses string         `yaml:"uses"`
						Run  string         `yaml:"run"`
						With map[string]any `yaml:"with"`
					} `yaml:"steps"`
				} `yaml:"jobs"`
			}
			if err := yaml.Unmarshal(data, &workflow); err != nil {
				t.Fatal(err)
			}
			if len(workflow.Permissions) != 1 || workflow.Permissions["contents"] != "read" {
				t.Fatal("secretless workflows must have contents:read only")
			}
			for _, job := range workflow.Jobs {
				if len(job.Permissions) != 0 {
					t.Fatal("job permission override is not allowed in secretless workflows")
				}
				for _, step := range job.Steps {
					if strings.Contains(step.Run, "${{") {
						t.Fatal("untrusted expressions must pass through quoted environment variables, not shell source")
					}
					if step.Uses == "" || strings.HasPrefix(step.Uses, "./") {
						continue
					}
					if strings.HasPrefix(step.Uses, "riidii-md/pakuvalnia-go/") {
						if !strings.HasSuffix(step.Uses, "@"+toolchain.SourceTag) {
							t.Fatal("engine action ref differs from exact source pin")
						}
					} else if !sha.MatchString(step.Uses) {
						t.Fatal("third-party action is not pinned to an immutable commit")
					}
					if strings.HasPrefix(step.Uses, "actions/checkout@") {
						if value, ok := step.With["persist-credentials"].(bool); !ok || value {
							t.Fatal("checkout can persist credentials")
						}
						if step.With["fetch-depth"] != 0 {
							t.Fatal("source history is incomplete")
						}
					}
				}
			}
			if strings.Contains(string(data), "secrets.") {
				t.Fatal("secretless workflow references secrets")
			}
		})
	}
}
