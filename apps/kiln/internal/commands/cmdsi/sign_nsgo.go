package cmdsi

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// SignEngineNSGo is the -engine value that writes the sign's text as NSGo Game label3d objects.
	SignEngineNSGo = "nsgo"
	// SignObjectID is the ID of the object drawing the sign's model in the scene -engine nsgo writes; its labels are its children, SignLabelID and, for each further display face, SignLabelID with "_2", "_3" and so on appended.
	SignObjectID = "sign"
	// SignLabelID is the ID of the label3d object on the sign's first display face.
	SignLabelID = "sign_text"
	// SignLabelLift is how far, in metres, a label sits in front of its display face along the face's normal, so the text never fights the face for depth.
	SignLabelLift = 0.004
	// signTextFillX and signTextFillY are the shares of the text box's width and height the baked text grows to at most (drawSignText's caps), which the label's ink fills the same way.
	signTextFillX = 0.85
	signTextFillY = 0.82
)

// SignBlankText draws nothing into the sign face, so the texture keeps the text's place free (the icon stays where it would sit beside text) for the label3d drawn over it.
func SignBlankText(_, _ *image.NRGBA, _ image.Rectangle, _, _ color.NRGBA) {}

// SignNSGoScenePath returns the scene -engine nsgo writes beside the .glb out: <stem>.scene.yaml.
func SignNSGoScenePath(out string) string {
	return strings.TrimSuffix(out, filepath.Ext(out)) + ".scene.yaml"
}

// signLabelText is the text as the baked texture lays it out: trimmed, and each line trimmed. The case is kept, where the bitmap font draws capitals only.
func signLabelText(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, "\n")
}

// signNSGo is what writeSignNSGo writes: the scene at Scene drawing the blank-faced model at Model (both inside one NSGo Game project), with the text Text on every face of Stats in the sRGB colour Color and the font Font (empty for Go Regular).
type signNSGo struct {
	Scene string
	Model string
	Text  string
	Font  string
	Color string
	Stats sceneprop.SignStats
}

// writeSignNSGo writes the NSGo Game scene of n and returns the em size of its labels. The scene is a prefab: one object drawing the model, with a label3d child per display face centred on the box the baked text is laid out in, lifted SignLabelLift along the face's normal, its em size fitted so its glyphs' ink fills that box as the baked text's does, measured with the very font NSGo Game builds for it, and its colour the object's selfModulate (label3d has no colour of its own).
func writeSignNSGo(n signNSGo) (float64, error) {
	root, err := signProjectRoot(filepath.Dir(n.Scene))
	if err != nil {
		return 0, err
	}
	model, err := signProjectRel(root, "model", n.Model)
	if err != nil {
		return 0, err
	}
	font := ""
	if n.Font != "" {
		if font, err = signProjectRel(root, "-font", n.Font); err != nil {
			return 0, err
		}
	}
	box := n.Stats.TextBox
	if len(n.Stats.Faces) == 0 || !(box[2] > box[0]) || !(box[3] > box[1]) {
		return 0, fmt.Errorf("sign: the %s sign has no text box to place a label on", n.Stats.Type)
	}
	ink, err := signMeasureLabel(root, n.Text, font)
	if err != nil {
		return 0, err
	}
	// The baked text grows, centred, to at most signTextFillX of the box's width and signTextFillY of its height; the label's ink does the same.
	size := math.Inf(1)
	for _, f := range n.Stats.Faces {
		size = min(size, signLen(f.U)*(box[2]-box[0])*signTextFillX/ink.W, signLen(f.V)*(box[3]-box[1])*signTextFillY/ink.H)
	}
	size = signRound6(size)
	sign := sceneformat.ObjectDoc{ID: SignObjectID, Model: model}
	for i, f := range n.Stats.Faces {
		id := SignLabelID
		if i > 0 {
			id = fmt.Sprintf("%s_%d", SignLabelID, i+1)
		}
		// The node sits so the ink's centre, not the laid-out box's, lands on the box's centre; the label's +X runs along the face's U and its +Y against V.
		c := f.Point((box[0]+box[2])/2, (box[1]+box[3])/2)
		nl, ul, vl := signLen(f.Normal), signLen(f.U), signLen(f.V)
		for k := range c {
			c[k] += f.Normal[k]/nl*SignLabelLift - f.U[k]/ul*ink.CX*size + f.V[k]/vl*ink.CY*size
		}
		// Every display face is upright, so turning the label's +Z to the face's normal about Y is enough.
		sign.Children = append(sign.Children, sceneformat.ObjectDoc{
			ID:           id,
			X:            float32(signRound6(c[0])),
			Y:            float32(signRound6(c[1])),
			PosZ:         float32(signRound6(c[2])),
			RotY:         float32(signRound6(math.Atan2(f.Normal[0], f.Normal[2]))),
			SelfModulate: n.Color,
			Label3D:      &sceneformat.Label3DDoc{Text: n.Text, Font: font, Size: float32(size)},
		})
	}
	stem := strings.TrimSuffix(filepath.Base(n.Scene), ".scene.yaml")
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    stem,
		Layers:  []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{sign}}},
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return 0, fmt.Errorf("sign: NSGo Game scene: %w", err)
	}
	if _, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: filepath.Base(n.Scene)}); err != nil {
		return 0, fmt.Errorf("sign: the written NSGo Game scene does not load: %w", err)
	}
	if err := mediaexr.WriteFile(n.Scene, data); err != nil {
		return 0, err
	}
	return size, nil
}

// signInk is a label's ink box at an em size of 1, in its node's XY plane: its centre (CX, CY) from the node and its size W x H.
type signInk struct{ CX, CY, W, H float64 }

// signMeasureLabel returns the ink box of s drawn as NSGo Game draws a label3d in font (a project-relative path, empty for Go Regular): it builds the label with scenemodel and lays out its glyph quads with render3d, then takes their union, each quad inset by the half distance-field band it is padded with. The size is chosen here from this ink, so the label matches the baked text. label3d's fit: shrink measures the laid-out lines instead, line height included (nsgo-game pkg/scenemodel/billboards3d.go:259-265 into text.SDFOptions.FitToBox), and the line box of text whose ink fills the text box is taller than the box, so writing the box as the label's width and height would shrink it below the baked text.
func signMeasureLabel(root, s, font string) (signInk, error) {
	o := sceneformat.ObjectDoc{ID: "measure", Label3D: &sceneformat.Label3DDoc{Text: s, Font: font, Size: 1}}
	built, err := scenemodel.BuildObject(&o, scene3d.NewNode(""), scenemodel.NewAssets(os.DirFS(root)).MaxDecodedBytes(modelfile.MaxDecodedBytes))
	if err != nil {
		return signInk{}, &signUsageError{fmt.Errorf("label font: %w", err)}
	}
	if len(built.Labels3D) == 0 || built.Labels3D[0].Font == nil {
		return signInk{}, &signUsageError{errors.New("label font: NSGo Game built no label for the text")}
	}
	f := built.Labels3D[0].Font
	if missing := f.MissingRunes(s); len(missing) > 0 {
		return signInk{}, &signUsageError{fmt.Errorf("label font has no glyph for %q", string(missing))}
	}
	v, ok := built.Labels3D[0].Value()
	if !ok {
		return signInk{}, errors.New("sign: the measured label draws nothing")
	}
	inset := float64(f.DistanceRange) / 2 / float64(f.Size)
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, q := range v.AppendQuads(nil, nil) {
		// quadCenter = Center - right*(Size.X*Pivot.X) - up*(Size.Y*Pivot.Y), as text.WorldQuad documents.
		w, h := float64(q.Size.X), float64(q.Size.Y)
		cx, cy := -w*float64(q.Pivot.X), -h*float64(q.Pivot.Y)
		hw, hh := max(w/2-inset, 0), max(h/2-inset, 0)
		x0, x1 = min(x0, cx-hw), max(x1, cx+hw)
		y0, y1 = min(y0, cy-hh), max(y1, cy+hh)
	}
	if !(x1 > x0) || !(y1 > y0) {
		return signInk{}, &signUsageError{fmt.Errorf("label font lays %q out without ink", s)}
	}
	return signInk{CX: (x0 + x1) / 2, CY: (y0 + y1) / 2, W: x1 - x0, H: y1 - y0}, nil
}

// signUsageError marks an error the user's flags caused (a font that does not load or lacks the text's glyphs).
type signUsageError struct{ err error }

func (e *signUsageError) Error() string { return e.err.Error() }
func (e *signUsageError) Unwrap() error { return e.err }

// signProjectRel returns path from the project root, slash-separated, or an error naming what when it lies outside it.
func signProjectRel(root, what, path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	r, err := filepath.Rel(root, abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", &signUsageError{fmt.Errorf("the NSGo Game scene needs the %s %s inside the project root %s", what, path, root)}
	}
	return filepath.ToSlash(r), nil
}

// signProjectRoot is the nearest directory at or above dir holding game.yaml, else dir itself, absolute. It is climesh.NSGoProjectRoot, repeated here because importing climesh would pull about 190 Kiln packages into this one, as cmdsf's copy explains.
func signProjectRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := abs; ; {
		if _, err := os.Stat(filepath.Join(d, project.FileName)); err == nil {
			return d, nil
		}
		up := filepath.Dir(d)
		if up == d {
			return abs, nil
		}
		d = up
	}
}

func signLen(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }

func signRound6(v float64) float64 { return math.Round(v*1e6) / 1e6 }
