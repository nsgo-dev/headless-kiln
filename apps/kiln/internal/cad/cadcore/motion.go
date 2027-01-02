package cadcore

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// MotionDecl is a clip that the file gives its model.
type MotionDecl struct {
	Name    string
	Seconds Expr
	// Once says that the clip does not loop.
	Once   bool
	Tracks []TrackDecl
	Span   Span
}

// TrackDecl moves the parts that a name or a pattern such as wheel_* gives.
type TrackDecl struct {
	Part string
	// Kind is spin, swing, bob, turn or slide, and Axis one of the part's own axes, as in y or -y.
	Kind, Axis string
	// Turns is how often a spin goes round, and By how far the others go: degrees of a swing or a turn, lengths of a bob or a slide.
	Turns, By Expr
	Times     Expr
	Phase     Expr
	// Each spreads the phases of several parts evenly.
	Each     bool
	From, To Expr
	Ease     string
	Span     Span
}

// motionKinds are the keys of a track that say how it moves, each with an axis.
var motionKinds = []string{"spin", "swing", "bob", "turn", "slide"}

var signedAxes = []string{"x", "y", "z", "-x", "-y", "-z"}

var cadMotionObj, cadTrackObj *formspec.Object

func (p *yamlParser) parseMotions(n *yaml.Node, field string) []MotionDecl {
	if n.Kind != yaml.SequenceNode {
		return []MotionDecl{p.parseMotion(n, field)}
	}
	var out []MotionDecl
	for i, en := range n.Content {
		out = append(out, p.parseMotion(en, loaderr.Join(field, i)))
	}
	return out
}

func (p *yamlParser) parseMotion(n *yaml.Node, field string) MotionDecl {
	m := MotionDecl{Name: "play", Span: Span{Line: n.Line, Col: n.Column}}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "motion must be a YAML mapping, or a list of them", "as in motion: {seconds: 4, tracks: [{part: wheel, spin: x, turns: 2}]}")
		return m
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadMotionObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown motion key %q", key), formspec.UnknownKeyFix(key, cadMotionObj.Keys(), "cad"))
			continue
		}
		if cadMotionObj.Off(key, vn) {
			continue
		}
		switch key {
		case "name":
			m.Name, _ = p.parseString(vn, kf)
		case "seconds":
			m.Seconds = p.parseExpr(vn, kf)
		case "loop":
			loop, ok := p.parseBool(vn, kf)
			m.Once = ok && !loop
		case "tracks":
			if vn.Kind != yaml.SequenceNode {
				p.schemaErr(vn, kf, "tracks must be a list", "as in tracks: [{part: wheel, spin: x, turns: 2}]")
				continue
			}
			for k, en := range vn.Content {
				m.Tracks = append(m.Tracks, p.parseTrack(en, loaderr.Join(kf, k)))
			}
		}
	}
	if len(m.Tracks) == 0 && len(p.diags) == 0 {
		p.schemaErr(n, loaderr.Join(field, "tracks"), "motion needs tracks: what moves and how", "as in tracks: [{part: wheel, spin: x, turns: 2}]")
	}
	return m
}

func (p *yamlParser) parseTrack(n *yaml.Node, field string) TrackDecl {
	t := TrackDecl{Span: Span{Line: n.Line, Col: n.Column}}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "a track must be a YAML mapping", "as in {part: wheel, spin: x, turns: 2}")
		return t
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadTrackObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown track key %q", key), formspec.UnknownKeyFix(key, cadTrackObj.Keys(), "cad"))
			continue
		}
		if cadTrackObj.Off(key, vn) {
			continue
		}
		switch key {
		case "part":
			t.Part, _ = p.parseString(vn, kf)
		case "spin", "swing", "bob", "turn", "slide":
			if t.Kind != "" {
				p.schemaErr(kn, kf, fmt.Sprintf("a track has one of %s, and this has %s as well", strings.Join(motionKinds, ", "), t.Kind), "write two tracks")
				continue
			}
			a, ok := p.parseString(vn, kf)
			a = strings.ToLower(strings.TrimSpace(a))
			if ok && !slices.Contains(signedAxes, a) {
				p.schemaErr(vn, kf, fmt.Sprintf("%s takes an axis of the part, x, y or z, or -x, -y or -z the other way; got %q", key, a), "")
			}
			t.Kind, t.Axis = key, a
		case "turns":
			t.Turns = p.parseExpr(vn, kf)
		case "by":
			t.By = p.parseExpr(vn, kf)
		case "times":
			t.Times = p.parseExpr(vn, kf)
		case "phase":
			if vn.Kind == yaml.ScalarNode && vn.Value == "each" {
				t.Each = true
			} else {
				t.Phase = p.parseExpr(vn, kf)
			}
		case "at":
			if v, ok := p.parseVec2Expr(vn, kf); ok {
				t.From, t.To = v.X, v.Y
			}
		case "ease":
			t.Ease, _ = p.parseString(vn, kf)
		}
	}
	switch {
	case t.Part == "":
		p.schemaErr(n, loaderr.Join(field, "part"), "a track needs part: the name of a part, or a pattern such as wheel_* for each copy", "")
	case t.Kind == "":
		p.schemaErr(n, field, "a track needs how the part moves: one of "+strings.Join(motionKinds, ", ")+", with an axis", "as in {part: "+t.Part+", spin: y}")
	case t.Kind == "spin" && t.By.Set:
		p.schemaErr(n, loaderr.Join(field, "by"), "a spin takes turns, not by", "write turns: 1 for once round, or turn: "+t.Axis+" with by: in degrees to go to an angle")
	case t.Kind != "spin" && t.Turns.Set:
		p.schemaErr(n, loaderr.Join(field, "turns"), "only a spin takes turns", "write by: in degrees")
	case t.Kind != "spin" && !t.By.Set:
		what := "degrees"
		if t.Kind == "bob" || t.Kind == "slide" {
			what = "the file's units"
		}
		p.schemaErr(n, loaderr.Join(field, "by"), fmt.Sprintf("a %s needs by: how far, in %s", t.Kind, what), "")
	}
	return t
}
