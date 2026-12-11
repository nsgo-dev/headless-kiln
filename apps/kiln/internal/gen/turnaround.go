package gen

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Turnaround describes the views of one character drawn for a mesh reconstruction.
type Turnaround struct {
	Subject string
	Pose    string
	Avoid   []string
	// Views to draw; front is always drawn first.
	Views                []string
	Model, Size, Quality string
	// Front is an existing front image to draw the other views from instead of generating one.
	Front string
	// Refs are extra reference images (style, face) the front is edited from; without them the front is generated from the prompt alone.
	Refs []Input
	// Keep keeps a view image already in the directory, such as one fixed by hand, instead of drawing it again; the views drawn after a kept front are edited from it.
	Keep bool
}

// ViewOutput is one drawn view.
type ViewOutput struct {
	View string `json:"view"`
	Output
	Prompt string `json:"prompt"`
}

// ViewPath is where a view's image goes in dir.
func ViewPath(dir, view string) string { return filepath.Join(dir, view+".png") }

// Requests returns the image request of each view in order; the views after the front reference the front image's bytes, so with front nil they carry a placeholder input standing for the front not yet drawn.
func (t *Turnaround) Requests(front []byte) []*ImageRequest {
	views := t.orderedViews()
	var out []*ImageRequest
	for _, v := range views {
		req := &ImageRequest{Model: t.Model, Size: t.Size, Quality: t.Quality, Prompt: ViewPrompt(t.Subject, v, t.Pose, t.Avoid)}
		if v == "front" {
			req.Refs = slices.Clone(t.Refs)
		} else {
			in := Input{Name: "front.png", Role: "front", MIME: "image/png", Data: front}
			if front != nil {
				in.SHA256 = SHA256Hex(front)
			} else {
				in.SHA256 = "(front image)"
			}
			req.Refs = []Input{in}
		}
		out = append(out, req)
	}
	return out
}

// Pending returns the requests Turnaround sends to fill dir, for -dry-run: it leaves out a front copied from Front and, with Keep, the views dir already has.
func (t *Turnaround) Pending(dir string) []*ImageRequest {
	views := t.orderedViews()
	var front []byte
	if t.Keep && t.Front == "" {
		front, _ = os.ReadFile(ViewPath(dir, "front"))
	}
	var out []*ImageRequest
	for i, req := range t.Requests(front) {
		if i == 0 && t.Front != "" || t.kept(dir, views[i]) {
			continue
		}
		out = append(out, req)
	}
	return out
}

// kept says whether Turnaround keeps view's existing image in dir rather than drawing it.
func (t *Turnaround) kept(dir, view string) bool {
	if !t.Keep || view == "front" && t.Front != "" {
		return false
	}
	_, err := os.Stat(ViewPath(dir, view))
	return err == nil
}

func (t *Turnaround) orderedViews() []string {
	views := []string{"front"}
	for _, v := range t.Views {
		if v != "front" && !slices.Contains(views, v) {
			views = append(views, v)
		}
	}
	return views
}

// Turnaround makes every view in dir: the front first (generated, edited from Refs, or copied from Front), then each other view edited from it, so all show the same character.
func (r *Runner) Turnaround(ctx context.Context, t *Turnaround, dir string) ([]ViewOutput, error) {
	views := t.orderedViews()
	for _, v := range views {
		if viewText[v] == "" {
			return nil, fmt.Errorf("unknown view %q: want %v", v, CharacterViews)
		}
	}
	reqs := t.Requests(nil)
	var outs []ViewOutput
	var front []byte
	for i, v := range views {
		req := reqs[i]
		path := ViewPath(dir, v)
		if v == "front" && t.Front != "" {
			in, err := ReadInput(t.Front, "front")
			if err != nil {
				return outs, err
			}
			// The edits send the front as front.png, so a JPEG or WebP front is stored as the PNG it claims to be.
			if front, err = asPNG(path, in.Data); err != nil {
				return outs, fmt.Errorf("-front %s: %w", t.Front, err)
			}
			if abs(t.Front) != abs(path) || !bytes.Equal(front, in.Data) {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return outs, err
				}
				if err := writeOutput(path, front); err != nil {
					return outs, err
				}
				// A sidecar left by a generated front would describe an image that is gone.
				if err := os.Remove(path + ProvenanceSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return outs, err
				}
			}
			outs = append(outs, ViewOutput{View: v, Output: Output{Path: path, SHA256: SHA256Hex(front), State: StateReused}})
			continue
		}
		if t.kept(dir, v) {
			data, err := os.ReadFile(path)
			if err != nil {
				return outs, err
			}
			if v == "front" {
				front = data
			}
			outs = append(outs, ViewOutput{View: v, Output: Output{Path: path, SHA256: SHA256Hex(data), State: StateReused}, Prompt: req.Prompt})
			continue
		}
		if v != "front" {
			req.Refs[0].Data, req.Refs[0].SHA256 = front, SHA256Hex(front)
		}
		o, err := r.Image(ctx, req, path)
		if err != nil {
			return outs, fmt.Errorf("%s view: %w", v, err)
		}
		if v == "front" {
			if front, err = os.ReadFile(path); err != nil {
				return outs, err
			}
		}
		outs = append(outs, ViewOutput{View: v, Output: *o, Prompt: req.Prompt})
	}
	return outs, nil
}

func abs(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}
