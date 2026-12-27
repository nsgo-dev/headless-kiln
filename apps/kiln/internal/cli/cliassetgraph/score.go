package cliassetgraph

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/faceart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
)

// scoreCommand measures a character's face against the concept it was built from.
var scoreCommand = &cliassemble2.Command{
	Name:    "facescore",
	Args:    "<character.glb>",
	Summary: "Score a character's face against its concept's front view: face decals, iris sharpness, a clean blink, VRM presets bound and where the eyes and mouth sit",
	Define:  defineScore,
}

func defineScore(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		concept, vrmPath, out, dir, device string
		asJSON                             bool
	)
	fs.StringVar(&concept, "concept", "", "the concept's front view `image` the face is scored against (required)")
	fs.StringVar(&vrmPath, "vrm", "", "count the VRM presets bound in this .vrm `file`, the character's export, rather than the shapes the model carries")
	fs.StringVar(&out, "o", "", "write the score to this JSON `file`, such as review/score.json")
	fs.StringVar(&dir, "renders-dir", "", "keep the renders the score is measured on in this `dir`")
	fs.StringVar(&device, "device", "auto", "render `device`, as kiln render takes it")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("facescore takes one model, a .glb, got %d arguments", len(args))
		}
		if concept == "" {
			return clicore.Usagef("facescore needs -concept, the front view the face is scored against")
		}
		model := args[0]
		doc := clitintmask.ScoreResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "facescore"}, Model: model, Concept: concept}
		cimg, err := clibakemaps.ReadImage(concept)
		if err != nil {
			return clicore.Usagef("-concept: %v", err)
		}
		glb, err := os.ReadFile(model)
		if err != nil {
			return err
		}
		work := dir
		if work == "" {
			if work, err = os.MkdirTemp("", "kiln-score-"); err != nil {
				return err
			}
			defer os.RemoveAll(work)
		} else if err := os.MkdirAll(work, 0o755); err != nil {
			return err
		}
		var vrm []byte
		if vrmPath != "" {
			if vrm, err = os.ReadFile(vrmPath); err != nil {
				return err
			}
		}
		s := &scorer{a: a, glb: glb, concept: cimg, dir: work, device: device}
		sc, err := s.score(vrm)
		if err != nil {
			return err
		}
		doc.Score = sc
		if out != "" {
			data, err := json.MarshalIndent(sc, "", "  ")
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
				return err
			}
			doc.File = out
		}
		if !asJSON {
			fmt.Fprintln(a.Stdout, clitintmask.ScoreLine(sc))
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// scorer renders a model's face and measures it.
type scorer struct {
	a       *cliassemble2.App
	glb     []byte
	concept image.Image
	dir     string
	device  string
}

func (s *scorer) score(vrm []byte) (*clitintmask.FaceScore, error) {
	doc, err := clitintmask.GlbDoc(s.glb)
	if err != nil {
		return nil, err
	}
	sc := &clitintmask.FaceScore{}
	targets := map[string]bool{}
	for _, n := range clitintmask.ListOf(doc["nodes"]) {
		name, _ := n["name"].(string)
		sc.FaceDecals = sc.FaceDecals || strings.HasPrefix(name, "FaceDecals")
		sc.FaceParts = sc.FaceParts || name == "FaceParts"
	}
	for _, m := range clitintmask.ListOf(doc["meshes"]) {
		ex, _ := m["extras"].(map[string]any)
		names, _ := ex["targetNames"].([]any)
		for _, n := range names {
			if s, ok := n.(string); ok {
				targets[s] = true
			}
		}
	}
	sc.Presets = clitintmask.PresetsBound(targets, vrm)

	cf, err := faceart.Detect(s.concept)
	if err != nil {
		sc.Errors = append(sc.Errors, fmt.Sprintf("the concept: %v", err))
		sc.Finish()
		return sc, nil
	}
	// The whole figure from the front at the concept's size, for where the face's features sit.
	cb := s.concept.Bounds()
	full, err := s.Render("full", nil, cb.Dx(), cb.Dy(), nil)
	if err != nil {
		return nil, err
	}
	mf, err := faceart.Detect(full)
	if err != nil {
		sc.Errors = append(sc.Errors, fmt.Sprintf("the model's front view: %v", err))
		sc.Finish()
		return sc, nil
	}
	sc.Positions = clitintmask.Positions(s.concept, full, cf, mf)

	// The close-up: the same view k times larger, cropped to the head. The head's height is the concept's scaled by the eyes' spacing, not the model's own chin, which a neck lit as flat as the face hides.
	hh := cf.HeadHeight() * clitintmask.EyeSpacing(mf) / clitintmask.EyeSpacing(cf)
	k := float64(clitintmask.ScoreCloseUp) / (1.5 * hh)
	ec := clitintmask.MidPt(mf.Eyes[0].Center(), mf.Eyes[1].Center())
	cc := clitintmask.MidPt(cf.Eyes[0].Center(), cf.Eyes[1].Center())
	cy := ec.Y + (cf.Top.Y+0.62*cf.HeadHeight()-cc.Y)*hh/cf.HeadHeight()
	x0, y0 := int(ec.X*k)-clitintmask.ScoreCloseUp/2, int(cy*k)-clitintmask.ScoreCloseUp/2
	region := image.Rect(x0, y0, x0+clitintmask.ScoreCloseUp, y0+clitintmask.ScoreCloseUp)
	W, H := int(math.Round(float64(cb.Dx())*k)), int(math.Round(float64(cb.Dy())*k))
	toClose := func(p faceart.Pt) faceart.Pt {
		return faceart.Pt{X: p.X*k - float64(region.Min.X), Y: p.Y*k - float64(region.Min.Y)}
	}
	neutral, err := s.Render("neutral", nil, W, H, &region)
	if err != nil {
		return nil, err
	}

	// The irises' edges, at the concept's scale.
	down := cf.HeadHeight() / (hh * k)
	small := clitintmask.ScaleImage(neutral, down)
	if err := climesh.WritePNGFile(filepath.Join(s.dir, "neutral-concept-scale.png"), small); err != nil {
		return nil, err
	}
	var boxes []image.Rectangle
	for e := range 2 {
		boxes = append(boxes, clitintmask.EyeBox(mf.Eyes[e], toClose, k))
	}
	var em, ec2 float64
	for e := range 2 {
		// The iris found again in the close-up, where its blue is many pixels wide; its top may hide under the lashes, so its height follows its width as the concept's does.
		ci := cf.Eyes[e].Iris
		ir, ok := clitintmask.CloseIris(neutral, boxes[e], ci.RY/ci.RX)
		if !ok {
			sc.Errors = append(sc.Errors, fmt.Sprintf("found no iris in the close-up's eye %d", e))
			continue
		}
		mi := faceart.Ellipse{C: faceart.Pt{X: ir.C.X * down, Y: ir.C.Y * down}, RX: ir.RX * down, RY: ir.RY * down}
		em += clitintmask.RingEnergy(small, mi)
		ec2 += clitintmask.RingEnergy(s.concept, ci)
	}
	sc.IrisEdge = &clitintmask.IrisEdgeScore{Model: clitintmask.R4(em / 2), Concept: clitintmask.R4(ec2 / 2)}
	if ec2 > 0 {
		sc.IrisEdge.Ratio = clitintmask.R4(em / ec2)
	}
	sc.IrisEdge.Pass = sc.IrisEdge.Ratio >= clitintmask.ScoreIrisEdge

	// The blink.
	if !targets["blink"] {
		sc.Errors = append(sc.Errors, "the model has no blink shape")
		sc.Finish()
		return sc, nil
	}
	blink, err := s.Render("blink", map[string]float64{"blink": 1}, W, H, &region)
	if err != nil {
		return nil, err
	}
	in := func(x, y int) bool {
		for _, b := range boxes {
			if image.Pt(x, y).In(b) {
				return true
			}
		}
		return false
	}
	changed, outside := 0, 0
	for y := range clitintmask.ScoreCloseUp {
		for x := range clitintmask.ScoreCloseUp {
			if in(x, y) {
				continue
			}
			outside++
			if clitintmask.Differs(neutral.At(x, y), blink.At(x, y)) {
				changed++
			}
		}
	}
	bs := &clitintmask.BlinkScore{Outside: clispatial.R6(float64(changed) / float64(max(outside, 1)))}
	if sc.FaceParts {
		// Drawn black, the irises change every pixel they show in.
		dark, err := s.Render("blink-iris", map[string]float64{"blink": 1}, W, H, &region, "FacePartsIris")
		if err != nil {
			return nil, err
		}
		bs.Method = "recolour"
		for y := range clitintmask.ScoreCloseUp {
			for x := range clitintmask.ScoreCloseUp {
				if clitintmask.Differs(blink.At(x, y), dark.At(x, y)) {
					bs.IrisPixels++
				}
			}
		}
	} else {
		bs.Method = "colour"
		for _, b := range boxes {
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					if clitintmask.IrisBlue(blink.At(x, y)) {
						bs.IrisPixels++
					}
				}
			}
		}
	}
	bs.Pass = bs.IrisPixels == 0 && bs.Outside < clitintmask.ScoreBlinkOutside
	sc.Blink = bs
	sc.Finish()
	return sc, nil
}

// render renders the model from the front, its shapes at weights and the materials named black drawn black, at w x h or the region of it, and keeps it in the scorer's dir as name.png.
func (s *scorer) Render(name string, weights map[string]float64, w, h int, region *image.Rectangle, black ...string) (image.Image, error) {
	glb, err := clitintmask.EditGLB(s.glb, func(doc map[string]any) error {
		clitintmask.FinestLevel(doc)
		if err := clitintmask.SetWeights(doc, weights); err != nil {
			return err
		}
		return clitintmask.Blacken(doc, black)
	})
	if err != nil {
		return nil, err
	}
	model := filepath.Join(s.dir, name+".glb")
	if err := os.WriteFile(model, glb, 0o644); err != nil {
		return nil, err
	}
	defer os.Remove(model)
	out := filepath.Join(s.dir, name+".png")
	args := []string{"render", model, "-view", "front", "-size", fmt.Sprintf("%dx%d", w, h), "-bg-color", "#ffffff", "-studio", "-msaa", "4", "-device", s.device, "-o", out}
	if region != nil {
		r := *region
		args = append(args, "-region", fmt.Sprintf("%d,%d,%d,%d", r.Min.X, r.Min.Y, r.Dx(), r.Dy()))
	}
	sa := *s.a
	var stdout, stderr bytes.Buffer
	sa.Stdin, sa.Stdout, sa.Stderr = strings.NewReader(""), &stdout, &stderr
	if code := runSub(append(args, "-json"), &sa); code != clicore.ExitOK {
		var doc clicore.JSONResult
		if json.Unmarshal(stdout.Bytes(), &doc) == nil && doc.Error != "" {
			return nil, fmt.Errorf("kiln render: %s", doc.Error)
		}
		return nil, fmt.Errorf("kiln render failed: %s %s", strings.TrimSpace(stdout.String()), strings.TrimSpace(stderr.String()))
	}
	return clibakemaps.ReadImage(out)
}
