package movelist

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/fighting"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// Report is what CrossCheck reads of the report kiln framedata writes. It is not framedata.Report, whose package reaches this one through kiln spec's formats.
type Report struct {
	Moves []Frames `json:"moves"`
}

// ReadFramedata reads the JSON report kiln framedata writes with -o.
func ReadFramedata(data []byte) (*Report, error) {
	var r Report
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("not a kiln framedata report: %w", err)
	}
	return &r, nil
}

// ClipKey is how a move's clip and a framedata clip are compared: in lower case, with every run of characters other than letters and digits one _, so Heavy Punch, heavy-punch and heavy_punch match.
func ClipKey(s string) string {
	var b strings.Builder
	under := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			under = false
		} else if !under && b.Len() > 0 {
			b.WriteByte('_')
			under = true
		}
	}
	return strings.TrimSuffix(b.String(), "_")
}

// Frames is a move's frame data, from the framedata clip it matched.
type Frames struct {
	Clip     string `json:"clip"`
	Startup  int    `json:"startup"`
	Active   int    `json:"active"`
	Recovery int    `json:"recovery"`
}

// CrossCheck matches the moves to the framedata report's clips by ClipKey and reports a move with no clip as movelist-no-framedata and a clip no move plays as movelist-framedata-unused, both warnings. listFile and listData locate the moves, reportFile and reportData the clips. It returns each move's frames, nil where none matched.
func (f *File) CrossCheck(rep *Report, listFile string, listData []byte, reportFile string, reportData []byte) ([]*Frames, []diag.Diagnostic) {
	clips := map[string]int{}
	for i, m := range rep.Moves {
		if _, dup := clips[ClipKey(m.Clip)]; !dup {
			clips[ClipKey(m.Clip)] = i
		}
	}
	used := make([]bool, len(rep.Moves))
	frames := make([]*Frames, len(f.Moves))
	var out []diag.Diagnostic
	for i := range f.Moves {
		m := &f.Moves[i]
		if k, ok := clips[ClipKey(m.ClipName())]; ok {
			used[k] = true
			c := rep.Moves[k]
			frames[i] = &c
			continue
		}
		d := diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeMovelistNoFramedata, Stage: diag.StageLint, File: listFile, Object: m.Name,
			Message: fmt.Sprintf("move %q has no frame data: %s holds no clip %q", m.Name, reportFile, m.ClipName()),
			Fix:     "set the move's clip to the clip it plays, or add hit events to that clip and rerun kiln framedata",
		}
		f.locate(&d, "moves", i, m.line, listData)
		out = append(out, d)
	}
	for k, c := range rep.Moves {
		if used[k] {
			continue
		}
		d := diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeMovelistFramedataUnused, Stage: diag.StageLint, File: reportFile, Object: c.Clip, Field: loaderr.Path("moves", k),
			Message: fmt.Sprintf("frame data clip %q is no move of %s", c.Clip, listFile),
			Fix:     "add the move to the list, or set clip on the move that plays it",
		}
		d.Locate(reportData)
		out = append(out, d)
	}
	return frames, out
}

// locate points d at a move or combo: its YAML field, or its line in a text file.
func (f *File) locate(d *diag.Diagnostic, list string, i, line int, data []byte) {
	if f.text {
		d.Line = line
		return
	}
	d.Field = loaderr.Path(list, i)
	d.Locate(data)
}

// Shadowed reports, as movelist-shadowed warnings, each move of set whose input and timing equal an earlier move's of at least its priority: NSGo Game's Recognizer completes both on the same steps and ranks the earlier first, so a game never performs the later one.
func (f *File) Shadowed(set *fighting.MoveSet, movesFile string, data []byte) []diag.Diagnostic {
	same := func(a, b fighting.Move) bool {
		a.Name, a.Priority, b.Name, b.Priority = "", 0, "", 0
		return reflect.DeepEqual(a, b)
	}
	var out []diag.Diagnostic
	for i := range set.Moves {
		for j := range i {
			if !same(set.Moves[i], set.Moves[j]) || set.Moves[j].Priority < set.Moves[i].Priority {
				continue
			}
			d := diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeMovelistShadowed, Stage: diag.StageLint, File: movesFile, Object: f.Moves[i].Name,
				Message: fmt.Sprintf("move %q has the same input %s and timing as %q, which ranks first, so it never comes out", f.Moves[i].Name, f.Moves[i].notation, f.Moves[j].Name),
				Fix:     "give the move its own input, or a higher priority if it should win",
			}
			f.locate(&d, "moves", i, f.Moves[i].line, data)
			out = append(out, d)
			break
		}
	}
	return out
}
