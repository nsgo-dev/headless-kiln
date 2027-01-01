package clitests14

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/skills"
)

// TestEvalHeldOut keeps the subjects of the held-out eval tasks out of the skill: once an example shows one, the task measures how well an agent copies.
func TestEvalHeldOut(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "eval", "agent", "tasks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Tasks []struct {
			ID      string   `json:"id"`
			Prompt  string   `json:"prompt"`
			HeldOut []string `json:"held_out"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	skill := map[string]string{}
	if err := fs.WalkDir(skills.Kiln(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(skills.Kiln(), p)
		skill[p] = p + "\n" + strings.ToLower(string(b))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	words := 0
	for _, task := range doc.Tasks {
		for _, w := range task.HeldOut {
			words++
			if !strings.Contains(strings.ToLower(task.Prompt), w) {
				t.Errorf("%s: %q is not in the prompt", task.ID, w)
			}
			pattern := regexp.QuoteMeta(w)
			if w[0] < 0x80 {
				pattern = `\b` + pattern + `s?\b`
			}
			re := regexp.MustCompile(pattern)
			for p, text := range skill {
				if re.MatchString(text) {
					t.Errorf("%s holds %q, the subject of the held-out task %s: pick another example or replace the task", p, w, task.ID)
				}
			}
		}
	}
	if words == 0 {
		t.Error("no task is held out")
	}
}
