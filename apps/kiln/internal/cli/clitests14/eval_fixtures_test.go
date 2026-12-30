package clitests14

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// The agent eval in eval/agent builds its task inputs with kiln commands that nothing else runs, so a renamed flag or a merged generator would break it unnoticed.
func TestAgentEvalFixturesBuild(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "eval", "agent", "tasks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Fixtures map[string][]struct {
			Kiln []string `json:"kiln"`
			Move []string `json:"move"`
			Repo string   `json:"repo"`
		} `json:"fixtures"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Fixtures) == 0 {
		t.Fatal("eval/agent/tasks.json has no fixtures")
	}
	for name, steps := range doc.Fixtures {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for _, s := range steps {
				switch {
				case s.Repo != "":
					if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(s.Repo))); err != nil {
						t.Error(err)
					}
				case len(s.Move) == 2:
					if err := os.Rename(s.Move[0], s.Move[1]); err != nil {
						t.Fatal(err)
					}
				case len(s.Kiln) > 0:
					if code, _, stderr := clitest1.RunCapture(t, s.Kiln...); code != 0 {
						t.Fatalf("kiln %v: exit %d: %s", s.Kiln, code, stderr)
					}
				}
			}
		})
	}
}
