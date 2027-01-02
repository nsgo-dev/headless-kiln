package cadcore

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// Span records a 1-based source location in a *.cad.yaml file.
type Span struct {
	Line int
	Col  int
}

// Expr is a numeric scalar or arithmetic expression with its source location.
type Expr struct {
	Raw  string
	Set  bool
	Span Span
}

// Vec2Expr is a 2D point of expressions.
type Vec2Expr struct {
	X, Y Expr
	Span Span
}

// Vec3Expr is a 3D point/vector of expressions.
type Vec3Expr struct {
	X, Y, Z Expr
	Set     bool
	Span    Span
}

// ParamDecl is a named parameter expression in declaration order.
type ParamDecl struct {
	Name string
	Expr Expr
	Span Span
}

// MaterialDecl is a named PBR material in a CAD document.
type MaterialDecl struct {
	Name              string
	Color             string
	Roughness         *float64
	Metallic          *float64
	Emissive          string
	EmissiveIntensity *float64
	Alpha             *float64
	Transmission      *float64
	// IOR is the index of refraction of glass and ColorDepth how far light goes through it, in the file's units, before it has the color.
	IOR, ColorDepth    *float64
	Clearcoat          *float64
	ClearcoatRoughness *float64
	Sheen              *SheenDecl
	Subsurface         *SubsurfaceDecl
	Texture            *TextureDecl
	Coats              []CoatDecl
	Span               Span
}

// CoatDecl is one coat of a material, as a sculpt's: a named one or one with a color, laid where its mask lets it settle. Reach is in the file's units and From names the materials or parts whose patina or rust runs down on this one.
type CoatDecl struct {
	Name, Color, Where, Film           string
	Roughness, Metallic, Amount, Reach *float64
	From                               []string
	Span                               Span
}

// TextureDecl attaches a deterministic procedural PBR surface preset to a CAD material.
type TextureDecl struct {
	Preset       string
	WearColor    string
	GrimeColor   string
	Scale        *float64
	Size         *int
	Seed         *int64
	Bump         *float64
	EdgeWear     *float64
	CreviceGrime *float64
	Span         Span
}

// SheenDecl is a material's sheen block, the grazing-angle glow of cloth, felt and feathers.
type SheenDecl struct {
	Color     string
	Strength  *float64
	Roughness *float64
	Span      Span
}

// SubsurfaceDecl is a material's subsurface block, the light skin, wax and leaves scatter under their surface; Radius is in the file's units.
type SubsurfaceDecl struct {
	Amount *float64
	Color  string
	Radius *float64
	Span   Span
}

// TemplateDecl is a reusable parameterized part group macro.
type TemplateDecl struct {
	Name   string
	Params []ParamDecl
	Parts  []PartDecl
	Span   Span
}

// OnSpec describes flush face-to-face placement on another part.
type OnSpec struct {
	Set    bool
	Target string
	Face   string // top, bottom, left, right, front, back, +x, -x, +y, -y, +z, -z
	Offset Expr
	Span   Span
}

// OntoSpec lays a flat part on the side Face of Target, At right and up of its middle and turned by TurnDeg.
type OntoSpec struct {
	Set     bool
	Target  string
	Face    string
	At      Vec2Expr
	TurnDeg Expr
	Span    Span
}

// AxisAlignSpec describes alignment along a single axis (X, Y, or Z).
type AxisAlignSpec struct {
	Set       bool
	Target    string
	Anchor    string // "min", "center", "max" (default "center")
	ToKeyword string // "min", "center", "max" (when aligning to target)
	ToValue   Expr   // numeric coordinate (when aligning to a constant)
	Offset    Expr
	Span      Span
}

// AlignSpec describes relational or absolute alignment on X, Y, and/or Z.
type AlignSpec struct {
	Set    bool
	Target string // default target for axes that don't specify their own
	X      AxisAlignSpec
	Y      AxisAlignSpec
	Z      AxisAlignSpec
	Span   Span
}

// PatternSpec describes one repetition of a part or group.
type PatternSpec struct {
	Kind          string // linear, radial, grid, points, along or mirror
	Count         Expr
	Counts        Vec3Expr // grid: copies along x, y and z
	Points        []Vec3Expr
	PointScales   []Expr // points: each one's scale, unset for 1
	Path          []Vec3Expr
	PathCurve     CurveSpec
	Step          Vec3Expr
	CenterLinear  bool
	CenterPoint   Vec3Expr
	Axis          string // "x", "y", "z" (default "y")
	Radius        Expr
	StartAngle    Expr
	StartAngleDeg Expr
	Angle         Expr
	AngleDeg      Expr
	Rotate        *bool
	Scale         Expr
	Jitter        JitterSpec
	Materials     []string
	Skip          []SkipSpec
	With          []CopyParam
	Span          Span
}

// CoverSpec lays pieces over the surface of an earlier part (package cadlay).
type CoverSpec struct {
	Set                              bool
	On, Form, Face, Bond, Along      string
	Size                             Vec2Expr // Y unset for a length alone
	Gap, Thickness, Jitter, From, To Expr
	Materials, Except                []string
	Seed                             int
	Span                             Span
}

// HeapSpec piles loose pieces on an earlier part (package cadlay).
type HeapSpec struct {
	Set                  bool
	On, Form, Order      string
	Size, Height, Jitter Expr
	Width, At            Vec2Expr // Width.Y unset for a round one, At along the ground
	Materials            []string
	Seed                 int
	Span                 Span
}

// JitterSpec is how far each copy of a pattern may stray from its place, turn and size, either way.
type JitterSpec struct {
	Set                        bool
	Offset, Rot, RotDeg, Scale Vec3Expr
	Seed                       int
	Span                       Span
}

// SkipSpec names a copy a pattern leaves out, by its number from 0 or its cell in a grid.
type SkipSpec struct {
	Index Expr
	Cell  Vec3Expr
}

// CopyParam is a parameter whose value differs from copy to copy: an expression over i, n and t, or a list of values, one per copy and begun again when it ends.
type CopyParam struct {
	Name string
	Expr Expr
	List []Expr
	Span Span
}

// EdgesDecl is an edges entry: whether, and how wide, the real edges of a part or of every part are bevelled once it is built (Finish).
type EdgesDecl struct {
	Set, Off bool
	// Share is the bevel's width as a share of the part's size and Width the width itself, at most one of them set.
	Share, Width Expr
	// Bare is whether Share is the whole entry, as in edges: 0.02.
	Bare     bool
	Segments Expr
	Span     Span
}

// FastenDecl is a fasten entry: what holds a part on the ones it bears on (package cadjoin).
type FastenDecl struct {
	Set, Off bool
	// Kind is one of JoinKinds, empty for the one that suits the materials, and To the parts it is joined to, none for all it bears on.
	Kind        string
	To          []string
	Size, Count Expr
	Material    string
	// Along is one of coverFaces when a row of heads goes along the edges of that face, Gap apart.
	Along string
	Gap   Expr
	Span  Span
}

// HandDecl is a handmade entry: how far parts are out of true (package cadhand).
type HandDecl struct {
	Set, Off bool
	Amount   Expr
	Seed     int
	Span     Span
}

// FoldsDecl is a folds entry: how a thin sheet falls as cloth.
type FoldsDecl struct {
	Set, Off     bool
	Count, Depth Expr
	Along        string
	Seed         int
	Span         Span
}

// HemDecl is a hem entry: the turned edge of a cloth.
type HemDecl struct {
	Set, Off bool
	Width    Expr
	Material string
	Span     Span
}

// PartDecl is one solid primitive, template instantiation, or nested group.
type PartDecl struct {
	Name     string
	Material string
	Span     Span

	// Primitive / builder kind (mutually exclusive with Use and Parts).
	Primitive string
	// Template instantiation.
	Use  string
	With []ParamDecl
	// Nested group children.
	Parts []PartDecl
	// Cover makes the part the pieces that cover another.
	Cover CoverSpec
	// Heap makes the part a heap of loose pieces on another.
	Heap HeapSpec

	// Primitive / builder parameters.
	Size             Vec3Expr
	Width            Expr
	Height           Expr
	Depth            Expr
	Radius           Expr
	RadiusBottom     Expr
	RadiusTop        Expr
	MajorRadius      Expr
	MinorRadius      Expr
	OuterRadius      Expr
	InnerRadius      Expr
	Segments         Expr
	Rings            Expr
	MajorSegments    Expr
	MinorSegments    Expr
	Profile          ProfileDecl
	Holes            []ProfileDecl
	Sections         [][]Vec3Expr
	Path             []Vec3Expr
	PathCurve        CurveSpec
	Sag              Expr
	Closed           bool
	Angle            Expr
	AngleDeg         Expr
	EndScale         Expr
	PathScales       []Vec2Expr
	ProfileAxis      Vec3Expr
	Twist            Expr
	TwistDeg         Expr
	Teeth            Expr
	Module           Expr
	Thickness        Expr
	PressureAngle    Expr
	PressureAngleDeg Expr
	BoreRadius       Expr
	BoreSegments     Expr
	RootFillet       Expr
	FlankSegments    Expr
	Pitch            Expr
	Turns            Expr
	// Axis turns a cylinder, cone or pipe from Y onto x or z.
	Axis string
	// Text is a text primitive's string, Font its typeface and TextAlign where the line sits on the origin.
	Text string
	Font string
	// FontFile is the font file that Font names, or with BrushFont the one for letters the brush does not know; as written, relative to the document.
	FontFile  string
	TextAlign string
	Vertical  bool
	// Length, Internal, LeftHand and Chamfer shape an ISO thread.
	Length   Expr
	Internal bool
	LeftHand bool
	// Chamfer turns the chamfer of an ISO thread or a gear on or off, and ChamferWidth is a gear's own width of it.
	Chamfer      *bool
	ChamferWidth Expr
	// File and Repair are a mesh part's model file, relative to the CAD file, and whether to repair it first.
	File   string
	Repair bool

	// From, To and Dir stand the part between two points or along a direction instead of upright.
	From, To, Dir Vec3Expr

	// Pivot is the origin of the part's node, in the part's own coordinates.
	Pivot Vec3Expr

	// Warp bends the part, and a group as one, before it is moved into place; a Rigid part keeps its shape in the warps of the groups it is in.
	Warp  []WarpDecl
	Rigid bool

	// Transforms.
	Move   Vec3Expr
	Rot    Vec3Expr
	RotDeg Vec3Expr
	Scale  Vec3Expr
	Mirror [3]bool

	// Relational placement & repetition.
	On       OnSpec
	Onto     OntoSpec
	Align    AlignSpec
	Patterns []PatternSpec

	// Sequential hard-surface modifiers & manifold booleans.
	Ops []OpDecl

	// Edges overrides the file's edges for this part and those below it.
	Edges EdgesDecl
	// Fasten says what holds the part, or each of those below it.
	Fasten FastenDecl
	// Handmade overrides the entry of the file for this part and those below it, and Folds and Hem make cloth of them.
	Handmade HandDecl
	Folds    FoldsDecl
	Hem      HemDecl
}

// ProfileDecl is a 2D profile: a list of points, arcs, fillets and smooth stretches, or one shape.
type ProfileDecl struct {
	Set     bool
	Entries []ProfileEntry
	// Shape is one of profileShapes when the profile is one shape mapping.
	Shape     string
	Points    []Vec2Expr // the points a smooth profile runs through
	Size      Vec2Expr   // rect, oval and arch [w, h], slot [length, radius], polygon [corners, radius] or spiral [inner, outer radius]
	Turns     Expr       // of a spiral
	Width     Expr       // of a spiral's strip
	Radius    Expr       // circle radius, or the rect's corner radius
	Center    Vec2Expr
	HasCenter bool
	Segments  Expr // per full turn, or per span of a smooth profile
	Span      Span
}

// ProfileEntry is one step of a profile list: a point, an arc from the previous point, a fillet rounding the previous point, or a smooth stretch.
type ProfileEntry struct {
	Kind       string     // point, arc, fillet or smooth
	Point      Vec2Expr   // the point, or the arc's end
	Points     []Vec2Expr // the points a smooth stretch runs through
	Radius     Expr       // arc or fillet radius
	Through    Vec2Expr
	HasThrough bool
	CW         bool
	Segments   Expr // per full turn, or per span of a smooth stretch
	Span       Span
}

// CurveSpec is a sweep path given as a circular or elliptical arc, a helix or a smooth curve through points instead of a list of points joined by straight lines.
type CurveSpec struct {
	Set      bool
	Smooth   []Vec3Expr // points the curve runs through
	Helix    bool       // Radius is a helix's
	Turns    Expr       // helix
	Height   Expr       // helix
	Radius   Expr       // arc
	Radii    Vec2Expr   // ellipse
	Ellipse  bool
	Center   Vec3Expr
	Plane    string // xy, xz or yz (default xy)
	Start    Expr
	StartDeg Expr
	Angle    Expr
	AngleDeg Expr
	Segments Expr
	Span     Span
}

// RegionSpec describes optional coordinate bounds for a semantic selector.
type RegionSpec struct {
	Set  bool
	Min  Vec3Expr
	Max  Vec3Expr
	MinX Expr
	MaxX Expr
	MinY Expr
	MaxY Expr
	MinZ Expr
	MaxZ Expr
	Span Span
}

// EdgeSelectorDecl is a parsed YAML edge selector (scalar, sequence union, or filter mapping).
type EdgeSelectorDecl struct {
	Set         bool
	Kind        string
	Axis        string
	MinAngleDeg Expr
	MaxAngleDeg Expr
	Material    string
	Tag         string
	Region      RegionSpec
	Invert      bool
	Union       []EdgeSelectorDecl
	Span        Span
}

// FaceSelectorDecl is a parsed YAML face selector (scalar, sequence union, or filter mapping).
type FaceSelectorDecl struct {
	Set      bool
	Kind     string
	Axis     string
	Normal   Vec3Expr
	Material string
	Tag      string
	Region   RegionSpec
	Invert   bool
	Union    []FaceSelectorDecl
	Span     Span
}

// OpDecl is one sequential modifier or CSG boolean in a part's ops: pipeline.
type OpDecl struct {
	Op   string // bevel, shell, solidify, inset, extrude, subsurf, union, subtract, intersect
	Span Span
	// World places the part before this op, so this op and every later one run in the space the part is placed in.
	World bool
	// localAt is the value of a frame: local the op writes out, which is an error after an op with World set.
	localAt *yaml.Node

	// bevel
	Edges    EdgeSelectorDecl
	Width    Expr
	Segments Expr
	Clamp    *bool

	// shell / solidify
	Thickness     Expr
	OpenTop       bool
	OpenFaces     FaceSelectorDecl
	InnerMaterial string

	// inset / extrude
	Faces        FaceSelectorDecl
	Amount       Expr
	Depth        Expr
	Distance     Expr
	Scale        Expr
	Material     string
	SideMaterial string

	// subsurf
	Levels Expr
	Crease *bool
	Smooth *bool

	// remesh
	Resolution Expr

	// draft / deform
	Angle    Expr
	AngleDeg Expr
	Neutral  Expr
	Axis     string
	Dir      string
	Factor   Expr

	// flutes, with Depth, Axis and Angle or AngleDeg
	Count   Expr
	Between *Vec2Expr
	Fan     Expr
	TurnDeg Expr
	Radial  bool

	// boolean (union, subtract, intersect) and hull tools; Clearance grows boolean tools.
	Parts     []PartDecl
	Clearance Expr
}

// WarpDecl is an entry of a warp: one of cadwarp's kinds of steps and by how much.
type WarpDecl struct {
	Kind   string
	Amount Expr
	// Line is the centre line of a bend, in place of an amount.
	Line []Vec3Expr
	// Axis is the line the step works along, or the span that hangs, and Dir where a bend leans to, with a minus for the other way.
	Axis, Dir string
	Whole     bool
	Span      Span
}

// Doc is a parsed *.cad.yaml document.
type Doc struct {
	File    string
	Version int
	Name    string
	Units   string // "", "m", "mm", "cm", "in"
	// ZUp reads every coordinate in the file with +Z up; kiln turns the result to its own +Y up.
	ZUp bool
	// Palette is a .hex palette file, relative to this file, holding every colour the file may write; kiln check and kiln cad enforce it (scene.LintPalette).
	Palette string
	// Edges finishes the edges of every part that does not say otherwise.
	Edges EdgesDecl
	// BareEdges leaves every edge sharp whatever Edges and the parts' own entries say, for a drawing, whose sizes are those of the part before its edges are broken.
	BareEdges bool
	// Joints holds together all parts that bear on each other, and JointsSet says the file has an opinion on it.
	Joints, JointsSet bool
	// Handmade puts every part that does not say otherwise out of true.
	Handmade  HandDecl
	Params    []ParamDecl
	Materials []MaterialDecl
	Templates []TemplateDecl
	Parts     []PartDecl
	// Warp bends the whole model as one.
	Warp []WarpDecl
	// Motions are the clips of the model.
	Motions []MotionDecl
}

// UnitScale returns the multiplier converting document units to metres.
func UnitScale(units string) (float64, bool) {
	switch strings.ToLower(strings.TrimSpace(units)) {
	case "", "m", "meter", "meters", "metre", "metres":
		return 1.0, true
	case "mm", "millimeter", "millimeters", "millimetre", "millimetres":
		return 0.001, true
	case "cm", "centimeter", "centimeters", "centimetre", "centimetres":
		return 0.01, true
	case "in", "inch", "inches":
		return 0.0254, true
	default:
		return 0, false
	}
}

// maxAliased is how many values the anchors of one file may stand for, all their repeats counted.
const maxAliased = 1 << 18

// inlineAliases puts what each *name below root stands for in its place, and the keys a mapping takes over with <<: into the mapping. It returns the alias that holds itself or passes maxAliased, nil when there is none.
func inlineAliases(root *yaml.Node) *yaml.Node {
	var bad *yaml.Node
	count := 0
	open := map[*yaml.Node]bool{}
	var inline func(n, by *yaml.Node)
	inline = func(n, by *yaml.Node) {
		if by != nil {
			if count++; count > maxAliased || open[n] {
				bad = by
			}
		}
		if bad != nil {
			return
		}
		open[n] = true
		defer delete(open, n)
		for i, c := range n.Content {
			from := by
			if c.Kind == yaml.AliasNode {
				from, c = c, c.Alias
				n.Content[i] = c
			}
			if inline(c, from); bad != nil {
				return
			}
		}
		if n.Kind == yaml.MappingNode {
			mergeKeys(n)
		}
	}
	inline(root, nil)
	return bad
}

// mergeKeys replaces the << keys of a mapping by the keys of the mappings they name that it does not set itself, the first of several winning.
func mergeKeys(n *yaml.Node) {
	has := map[string]bool{}
	merges := false
	for i := 0; i+1 < len(n.Content); i += 2 {
		if merge := n.Content[i].Value == "<<" && n.Content[i].ShortTag() == "!!merge"; merge {
			merges = true
		} else {
			has[n.Content[i].Value] = true
		}
	}
	if !merges {
		return
	}
	var out []*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Value != "<<" || k.ShortTag() != "!!merge" {
			out = append(out, k, v)
			continue
		}
		from := []*yaml.Node{v}
		if v.Kind == yaml.SequenceNode {
			from = v.Content
		}
		for _, m := range from {
			if m.Kind != yaml.MappingNode {
				// Left where it is, it is reported as the unknown key it then is.
				out = append(out, k, v)
				break
			}
			for j := 0; j+1 < len(m.Content); j += 2 {
				if name := m.Content[j].Value; !has[name] {
					has[name] = true
					out = append(out, m.Content[j], m.Content[j+1])
				}
			}
		}
	}
	n.Content = out
}

// Parse strictly decodes a *.cad.yaml file and returns line-accurate diagnostics on any schema or syntax error.
func Parse(file string, data []byte) (*Doc, []diag.Diagnostic) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, []diag.Diagnostic{yamlErrDiag(file, err)}
	}
	if root.Kind == 0 || len(root.Content) == 0 {
		return nil, []diag.Diagnostic{{
			Severity: diag.Error,
			Code:     diag.CodeSchema,
			Stage:    diag.StageSchema,
			File:     file,
			Line:     1,
			Column:   1,
			Message:  "empty CAD document",
			Fix:      "declare version: 1 and at least one part under parts:",
		}}
	}
	if at := inlineAliases(&root); at != nil {
		return nil, []diag.Diagnostic{{
			Severity: diag.Error,
			Code:     diag.CodeSchema,
			Stage:    diag.StageSchema,
			File:     file,
			Line:     at.Line,
			Column:   at.Column,
			Message:  fmt.Sprintf("the anchors of this file repeat more than it can hold, %d values, at *%s", maxAliased, at.Value),
			Fix:      "name the repeated part a template, under templates:, and use it with use:",
		}}
	}
	top := root.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, []diag.Diagnostic{{
			Severity: diag.Error,
			Code:     diag.CodeSchema,
			Stage:    diag.StageSchema,
			File:     file,
			Line:     top.Line,
			Column:   top.Column,
			Message:  "CAD document root must be a YAML mapping",
		}}
	}

	p := &yamlParser{file: file}
	doc := &Doc{File: file}
	hasVersion := false

	for i := 0; i+1 < len(top.Content); i += 2 {
		kNode, vNode := top.Content[i], top.Content[i+1]
		key := kNode.Value
		if !cadDocObj.Has(key) {
			p.schemaErr(kNode, key, fmt.Sprintf("unknown top-level key %q", key), "allowed keys: version, name, units, up, edges, palette, params, materials, templates, parts, warp, motion")
			continue
		}
		if cadDocObj.Off(key, vNode) {
			continue
		}
		switch key {
		case "version":
			v, ok := p.parseInt(vNode, "version")
			if ok {
				hasVersion = true
				doc.Version = v
				if v != 1 {
					p.schemaErr(vNode, "version", fmt.Sprintf("unsupported CAD version %d; expected 1", v), "set version: 1")
				}
			}
		case "name":
			doc.Name, _ = p.parseString(vNode, "name")
		case "units":
			u, ok := p.parseString(vNode, "units")
			if ok {
				if _, valid := UnitScale(u); !valid {
					p.schemaErr(vNode, "units", fmt.Sprintf("unknown units %q", u), "use m, mm, cm or in")
				} else {
					doc.Units = u
				}
			}
		case "up":
			u, ok := p.parseString(vNode, "up")
			switch {
			case !ok:
			case u == "z":
				doc.ZUp = true
			case u != "y":
				p.schemaErr(vNode, "up", fmt.Sprintf("up must be y or z, got %q", u), "use up: z for a file written with +Z up")
			}
		case "edges":
			doc.Edges = p.parseEdges(vNode, "edges")
		case "joints":
			doc.Joints, doc.JointsSet = p.parseBool(vNode, "joints")
		case "handmade":
			doc.Handmade = p.parseHand(vNode, "handmade")
		case "palette":
			doc.Palette, _ = p.parseString(vNode, "palette")
		case "params":
			doc.Params = p.parseParamsMap(vNode, "params")
		case "materials":
			doc.Materials = p.parseMaterials(vNode, "materials")
		case "templates":
			doc.Templates = p.parseTemplates(vNode, "templates")
		case "parts":
			doc.Parts = p.parseParts(vNode, "parts")
		case "warp":
			doc.Warp = p.parseWarp(vNode, "warp")
		case "motion":
			doc.Motions = p.parseMotions(vNode, "motion")
		}
	}

	if !hasVersion {
		p.schemaErr(top, "version", "missing required field version", "add version: 1 at the top of the file")
	}
	if len(doc.Parts) == 0 && len(p.diags) == 0 {
		p.schemaErr(top, "parts", "CAD document must declare at least one part under parts:", "add a parts: list with at least one primitive or template")
	}

	if len(p.diags) > 0 {
		diag.Sort(p.diags)
		return nil, p.diags
	}
	return doc, nil
}

// OverrideParams replaces the values of doc's top-level params named in values, in the document's units, before Compile evaluates them, so params computed from an overridden one follow it. A name doc does not declare is a schema error in file, at field.<name> when field is set (an assembly part's params), else unlocated (a command-line flag).
func OverrideParams(doc *Doc, values map[string]float64, file, field string) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, name := range slices.Sorted(maps.Keys(values)) {
		i := slices.IndexFunc(doc.Params, func(pd ParamDecl) bool { return pd.Name == name })
		if i >= 0 {
			doc.Params[i].Expr.Raw = strconv.FormatFloat(values[name], 'f', -1, 64)
			continue
		}
		d := diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodeSchema,
			Stage:    diag.StageSchema,
			File:     file,
			Message:  fmt.Sprintf("unknown CAD parameter %q", name),
			Fix:      "this CAD file declares no params",
		}
		if field != "" {
			d.Field = loaderr.Join(field, name)
		}
		if len(doc.Params) > 0 {
			names := make([]string, len(doc.Params))
			for j, pd := range doc.Params {
				names[j] = pd.Name
			}
			d.Fix = "declared params: " + strings.Join(names, ", ")
		}
		ds = append(ds, d)
	}
	return ds
}

type yamlParser struct {
	file  string
	diags []diag.Diagnostic
}

func (p *yamlParser) schemaErr(n *yaml.Node, field, msg, fix string) {
	line, col := 0, 0
	if n != nil {
		line, col = n.Line, n.Column
	}
	p.diags = append(p.diags, diag.Diagnostic{
		Severity: diag.Error,
		Code:     diag.CodeSchema,
		Stage:    diag.StageSchema,
		File:     p.file,
		Line:     line,
		Column:   col,
		Field:    field,
		Message:  msg,
		Fix:      fix,
	})
}

func (p *yamlParser) parseString(n *yaml.Node, field string) (string, bool) {
	if n.Kind != yaml.ScalarNode {
		p.schemaErr(n, field, "expected a string", "")
		return "", false
	}
	return n.Value, true
}

func (p *yamlParser) parseInt(n *yaml.Node, field string) (int, bool) {
	if n.Kind != yaml.ScalarNode {
		p.schemaErr(n, field, "expected an integer", "")
		return 0, false
	}
	v, err := strconv.Atoi(strings.TrimSpace(n.Value))
	if err != nil {
		p.schemaErr(n, field, fmt.Sprintf("expected an integer, got %q", n.Value), "")
		return 0, false
	}
	return v, true
}

func (p *yamlParser) parseFloat(n *yaml.Node, field string) (float64, bool) {
	if n.Kind != yaml.ScalarNode {
		p.schemaErr(n, field, "expected a number", "")
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(n.Value), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		p.schemaErr(n, field, fmt.Sprintf("expected a finite number, got %q", n.Value), "")
		return 0, false
	}
	return v, true
}

func (p *yamlParser) parseBool(n *yaml.Node, field string) (bool, bool) {
	if n.Kind != yaml.ScalarNode {
		p.schemaErr(n, field, "expected a boolean", "")
		return false, false
	}
	v, err := strconv.ParseBool(strings.TrimSpace(n.Value))
	if err != nil {
		p.schemaErr(n, field, fmt.Sprintf("expected true or false, got %q", n.Value), "")
		return false, false
	}
	return v, true
}

func (p *yamlParser) parseExpr(n *yaml.Node, field string) Expr {
	if n.Kind != yaml.ScalarNode {
		p.schemaErr(n, field, "expected a number or arithmetic expression", "")
		return Expr{}
	}
	raw := strings.TrimSpace(n.Value)
	if raw == "" {
		p.schemaErr(n, field, "empty numeric expression", "")
		return Expr{}
	}
	return Expr{
		Raw:  raw,
		Set:  true,
		Span: Span{Line: n.Line, Col: n.Column},
	}
}

func (p *yamlParser) parseVec2Expr(n *yaml.Node, field string) (Vec2Expr, bool) {
	if n.Kind != yaml.SequenceNode || len(n.Content) != 2 {
		p.schemaErr(n, field, "expected a 2-element sequence [x, y]", formspec.VectorFix(n, field, 2))
		return Vec2Expr{}, false
	}
	x := p.parseExpr(n.Content[0], loaderr.Join(field, 0))
	y := p.parseExpr(n.Content[1], loaderr.Join(field, 1))
	return Vec2Expr{X: x, Y: y, Span: Span{Line: n.Line, Col: n.Column}}, x.Set && y.Set
}

func (p *yamlParser) parseVec3Expr(n *yaml.Node, field string) (Vec3Expr, bool) {
	if n.Kind != yaml.SequenceNode || len(n.Content) != 3 {
		p.schemaErr(n, field, "expected a 3-element sequence [x, y, z]", formspec.VectorFix(n, field, 3))
		return Vec3Expr{}, false
	}
	x := p.parseExpr(n.Content[0], loaderr.Join(field, 0))
	y := p.parseExpr(n.Content[1], loaderr.Join(field, 1))
	z := p.parseExpr(n.Content[2], loaderr.Join(field, 2))
	return Vec3Expr{X: x, Y: y, Z: z, Set: true, Span: Span{Line: n.Line, Col: n.Column}}, x.Set && y.Set && z.Set
}

func (p *yamlParser) parseProfile2D(n *yaml.Node, field string) ProfileDecl {
	prof := ProfileDecl{Set: true, Span: Span{Line: n.Line, Col: n.Column}}
	if n.Kind == yaml.MappingNode {
		p.parseProfileShape(n, field, &prof)
		return prof
	}
	if n.Kind != yaml.SequenceNode {
		p.schemaErr(n, field, "expected a sequence of [x, y] points, arcs, fillets and smooth stretches, or one shape: "+strings.Join(profileShapes, ", "), "")
		return prof
	}
	prof.Entries = make([]ProfileEntry, 0, len(n.Content))
	for i, elem := range n.Content {
		ef := loaderr.Join(field, i)
		if elem.Kind == yaml.MappingNode {
			if e, ok := p.parseProfileEntry(elem, ef); ok {
				prof.Entries = append(prof.Entries, e)
			}
			continue
		}
		if pt, ok := p.parseVec2Expr(elem, ef); ok {
			prof.Entries = append(prof.Entries, ProfileEntry{Kind: "point", Point: pt, Span: pt.Span})
		}
	}
	return prof
}

// parseSmooth2D reads the points of a smooth profile or a smooth stretch of one.
func (p *yamlParser) parseSmooth2D(n *yaml.Node, field string) []Vec2Expr {
	if n.Kind != yaml.SequenceNode || len(n.Content) < 2 {
		p.schemaErr(n, field, "smooth needs a sequence of at least two [x, y] points", "")
		return nil
	}
	out := make([]Vec2Expr, 0, len(n.Content))
	for i, pn := range n.Content {
		if pt, ok := p.parseVec2Expr(pn, loaderr.Join(field, i)); ok {
			out = append(out, pt)
		}
	}
	return out
}

// parseProfileEntry reads {arc: [x, y], radius: r | through: [x, y], cw: b}, {fillet: r} or {smooth: [[x, y], ...]} in a profile list.
func (p *yamlParser) parseProfileEntry(n *yaml.Node, field string) (ProfileEntry, bool) {
	e := ProfileEntry{Span: Span{Line: n.Line, Col: n.Column}}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadSegObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown profile entry key %q", key), formspec.UnknownKeyFix(key, cadSegObj.Keys(), "cad"))
			continue
		}
		if cadSegObj.Off(key, vn) {
			continue
		}
		switch key {
		case "arc":
			if e.Kind != "" {
				p.schemaErr(kn, kf, "a profile entry is one of arc, fillet or smooth", "")
			}
			e.Kind = "arc"
			e.Point, _ = p.parseVec2Expr(vn, kf)
		case "fillet":
			if e.Kind != "" {
				p.schemaErr(kn, kf, "a profile entry is one of arc, fillet or smooth", "")
			}
			e.Kind = "fillet"
			e.Radius = p.parseExpr(vn, kf)
		case "smooth":
			if e.Kind != "" {
				p.schemaErr(kn, kf, "a profile entry is one of arc, fillet or smooth", "")
			}
			e.Kind = "smooth"
			e.Points = p.parseSmooth2D(vn, kf)
		case "radius":
			if e.Kind == "fillet" {
				p.schemaErr(kn, kf, "fillet takes its radius as fillet: r", "")
			}
			e.Radius = p.parseExpr(vn, kf)
		case "through":
			e.HasThrough = true
			e.Through, _ = p.parseVec2Expr(vn, kf)
		case "cw":
			e.CW, _ = p.parseBool(vn, kf)
		case "segments":
			e.Segments = p.parseExpr(vn, kf)
		}
	}
	switch e.Kind {
	case "arc":
		if e.Radius.Set == e.HasThrough {
			p.schemaErr(n, field, "arc needs exactly one of radius or through", "give radius: r for the short arc to the point, or through: [x, y] for a point on the arc")
			return e, false
		}
		if e.HasThrough && e.CW {
			p.schemaErr(n, field, "cw only applies to an arc given by radius; through already picks the side", "")
		}
	case "fillet":
		if e.HasThrough || e.CW {
			p.schemaErr(n, field, "fillet takes only fillet: r and segments", "")
		}
	case "smooth":
		if e.Radius.Set || e.HasThrough || e.CW {
			p.schemaErr(n, field, "smooth takes only smooth: [[x, y], ...] and segments", "")
		}
		return e, len(e.Points) >= 2
	default:
		p.schemaErr(n, field, "profile entry mapping needs arc: [x, y], fillet: r or smooth: [[x, y], ...]", "points are [x, y]; {arc: [x, y], radius: r} draws an arc from the previous point, {fillet: r} rounds the previous point, {smooth: [[x, y], ...]} runs through its points without a corner")
		return e, false
	}
	return e, true
}

// parseProfileShape reads a whole profile given as {rect: [w, h], radius: r}, {circle: r}, {slot: [length, r]}, {oval: [w, h]}, {arch: [w, h]}, {polygon: [corners, r]} or {spiral: [r0, r1], turns: n, width: w}, centred on center, or {smooth: [[x, y], ...]}.
func (p *yamlParser) parseProfileShape(n *yaml.Node, field string, prof *ProfileDecl) {
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadShapeObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown profile shape key %q", key), formspec.UnknownKeyFix(key, cadShapeObj.Keys(), "cad"))
			continue
		}
		if cadShapeObj.Off(key, vn) {
			continue
		}
		if slices.Contains(profileShapes, key) {
			if prof.Shape != "" {
				p.schemaErr(kn, kf, "a profile shape is one of "+strings.Join(profileShapes, ", "), "")
			}
			prof.Shape = key
		}
		switch key {
		case "rect", "slot", "oval", "arch", "polygon", "spiral":
			prof.Size, _ = p.parseVec2Expr(vn, kf)
		case "circle":
			prof.Radius = p.parseExpr(vn, kf)
		case "turns":
			prof.Turns = p.parseExpr(vn, kf)
		case "width":
			prof.Width = p.parseExpr(vn, kf)
		case "smooth":
			prof.Points = p.parseSmooth2D(vn, kf)
		case "radius":
			if prof.Shape == "circle" {
				p.schemaErr(kn, kf, "circle takes its radius as circle: r", "")
				continue
			}
			prof.Radius = p.parseExpr(vn, kf)
		case "center":
			prof.HasCenter = true
			prof.Center, _ = p.parseVec2Expr(vn, kf)
		case "segments":
			prof.Segments = p.parseExpr(vn, kf)
		}
	}
	switch prof.Shape {
	case "":
		p.schemaErr(n, field, "profile mapping needs rect: [w, h], circle: r, slot: [length, r], oval: [w, h], arch: [w, h], polygon: [corners, r], spiral: [r0, r1] or smooth: [[x, y], ...]", "or give the profile as a list of [x, y] points")
	case "smooth":
		if prof.Radius.Set || prof.HasCenter {
			p.schemaErr(n, field, "smooth takes only smooth: [[x, y], ...] and segments", "")
		}
	case "slot":
		if prof.Radius.Set {
			p.schemaErr(n, loaderr.Join(field, "radius"), "slot takes its radius as slot: [length, r]", "")
		}
	case "oval", "arch", "polygon", "spiral":
		if prof.Radius.Set {
			p.schemaErr(n, loaderr.Join(field, "radius"), "only a rect has rounded corners, not a "+prof.Shape, "drop radius")
		}
	}
	switch strip := prof.Turns.Set || prof.Width.Set; {
	case prof.Shape == "spiral" && !(prof.Turns.Set && prof.Width.Set):
		p.schemaErr(n, field, "a spiral needs turns, how often it goes round, and width, how wide its strip is", "")
	case prof.Shape != "spiral" && strip:
		p.schemaErr(n, field, "turns and width are a spiral's", "")
	}
}

func (p *yamlParser) parseParamsMap(n *yaml.Node, field string) []ParamDecl {
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "expected a mapping of parameter names to numbers or expressions", "")
		return nil
	}
	out := make([]ParamDecl, 0, len(n.Content)/2)
	seen := make(map[string]bool)
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		name := strings.TrimSpace(kn.Value)
		if name == "" {
			p.schemaErr(kn, field, "parameter name cannot be empty", "")
			continue
		}
		if seen[name] {
			p.schemaErr(kn, loaderr.Join(field, name), fmt.Sprintf("duplicate parameter %q", name), "")
			continue
		}
		seen[name] = true
		e := p.parseExpr(vn, loaderr.Join(field, name))
		if e.Set {
			out = append(out, ParamDecl{Name: name, Expr: e, Span: Span{Line: kn.Line, Col: kn.Column}})
		}
	}
	return out
}

func (p *yamlParser) parseMaterials(n *yaml.Node, field string) []MaterialDecl {
	var out []MaterialDecl
	seen := make(map[string]bool)

	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			kn, vn := n.Content[i], n.Content[i+1]
			name := strings.TrimSpace(kn.Value)
			mf := loaderr.Join(field, name)
			if name == "" {
				p.schemaErr(kn, field, "material name cannot be empty", "")
				continue
			}
			if seen[name] {
				p.schemaErr(kn, mf, fmt.Sprintf("duplicate material %q", name), "")
				continue
			}
			seen[name] = true
			if m, ok := p.parseMaterialBody(vn, mf, name); ok {
				out = append(out, m)
			}
		}
	case yaml.SequenceNode:
		for i, elem := range n.Content {
			mf := loaderr.Join(field, i)
			if m, ok := p.parseMaterialBody(elem, mf, ""); ok {
				if m.Name == "" {
					p.schemaErr(elem, loaderr.Join(mf, "name"), "material needs a name", "")
					continue
				}
				if seen[m.Name] {
					p.schemaErr(elem, loaderr.Join(mf, "name"), fmt.Sprintf("duplicate material %q", m.Name), "")
					continue
				}
				seen[m.Name] = true
				out = append(out, m)
			}
		}
	default:
		p.schemaErr(n, field, "materials must be a mapping or sequence", "")
	}
	return out
}

func (p *yamlParser) parseMaterialBody(n *yaml.Node, field, mapName string) (MaterialDecl, bool) {
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "material must be a YAML mapping", "")
		return MaterialDecl{}, false
	}
	m := MaterialDecl{Name: mapName, Span: Span{Line: n.Line, Col: n.Column}}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadMaterialObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown material key %q", key), "allowed keys: color, roughness, metallic, emissive, emissiveIntensity, alpha, transmission, ior, colorDepth, clearcoat, clearcoatRoughness, sheen, subsurface, texture, coats")
			continue
		}
		if cadMaterialObj.Off(key, vn) {
			continue
		}
		switch key {
		case "name":
			if mapName != "" {
				p.schemaErr(kn, kf, "name is already given by the mapping key", "")
				continue
			}
			m.Name, _ = p.parseString(vn, kf)
		case "color":
			m.Color, _ = p.parseString(vn, kf)
		case "roughness":
			if v, ok := p.parseFloat(vn, kf); ok {
				if v < 0 || v > 1 {
					p.schemaErr(vn, kf, fmt.Sprintf("roughness must be in [0, 1], got %g", v), "")
				} else {
					m.Roughness = &v
				}
			}
		case "metallic":
			if v, ok := p.parseFloat(vn, kf); ok {
				if v < 0 || v > 1 {
					p.schemaErr(vn, kf, fmt.Sprintf("metallic must be in [0, 1], got %g", v), "")
				} else {
					m.Metallic = &v
				}
			}
		case "emissive":
			m.Emissive, _ = p.parseString(vn, kf)
		case "emissiveIntensity":
			if v, ok := p.parseFloat(vn, kf); ok {
				if v < 0 {
					p.schemaErr(vn, kf, fmt.Sprintf("emissiveIntensity must be >= 0, got %g", v), "")
				} else {
					m.EmissiveIntensity = &v
				}
			}
		case "alpha":
			if v, ok := p.parseFloat(vn, kf); ok {
				if v < 0 || v > 1 {
					p.schemaErr(vn, kf, fmt.Sprintf("alpha must be in [0, 1], got %g", v), "")
				} else {
					m.Alpha = &v
				}
			}
		case "transmission":
			if v, ok := p.parseFloat(vn, kf); ok {
				if v < 0 || v > 1 {
					p.schemaErr(vn, kf, fmt.Sprintf("transmission must be in [0, 1], got %g", v), "")
				} else {
					m.Transmission = &v
				}
			}
		case "ior":
			if v, ok := p.parseFloat(vn, kf); ok {
				if v < 1 || v > 4 {
					p.schemaErr(vn, kf, fmt.Sprintf("ior must be in [1, 4], got %g", v), "window glass is 1.5, water 1.33, sapphire 1.77, diamond 2.42")
				} else {
					m.IOR = &v
				}
			}
		case "colorDepth":
			if v, ok := p.parseFloat(vn, kf); ok {
				if !(v > 0) {
					p.schemaErr(vn, kf, fmt.Sprintf("colorDepth must be above 0, got %g", v), "")
				} else {
					m.ColorDepth = &v
				}
			}
		case "clearcoat":
			m.Clearcoat = p.parseUnit(vn, kf, "clearcoat")
		case "clearcoatRoughness":
			m.ClearcoatRoughness = p.parseUnit(vn, kf, "clearcoatRoughness")
		case "sheen":
			m.Sheen = p.parseSheen(vn, kf)
		case "subsurface":
			m.Subsurface = p.parseSubsurface(vn, kf)
		case "texture":
			m.Texture = p.parseTexture(vn, kf)
		case "coats":
			m.Coats = p.parseCoats(vn, kf)
		}
	}
	if _, glass := glassvolume.Named(m.Name); (m.IOR != nil || m.ColorDepth != nil) && (m.Transmission == nil && !glass || m.Transmission != nil && *m.Transmission == 0) {
		p.schemaErr(n, field, "ior and colorDepth say how light goes through the material, which lets none through", "add transmission: 1, or drop them")
	}
	return m, true
}

// parseUnit parses a number in [0, 1], reporting one outside it; it returns nil on any error.
func (p *yamlParser) parseUnit(n *yaml.Node, field, name string) *float64 {
	v, ok := p.parseFloat(n, field)
	if !ok {
		return nil
	}
	if v < 0 || v > 1 {
		p.schemaErr(n, field, fmt.Sprintf("%s must be in [0, 1], got %g", name, v), "")
		return nil
	}
	return &v
}

func (p *yamlParser) parseSheen(n *yaml.Node, field string) *SheenDecl {
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "sheen must be a mapping {color, strength, roughness}", "")
		return nil
	}
	sh := &SheenDecl{Span: Span{Line: n.Line, Col: n.Column}}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadSheenObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown sheen key %q", key), "allowed keys: color, strength, roughness")
			continue
		}
		if cadSheenObj.Off(key, vn) {
			continue
		}
		switch key {
		case "color":
			sh.Color, _ = p.parseString(vn, kf)
		case "strength":
			sh.Strength = p.parseUnit(vn, kf, "sheen strength")
		case "roughness":
			sh.Roughness = p.parseUnit(vn, kf, "sheen roughness")
		}
	}
	return sh
}

func (p *yamlParser) parseSubsurface(n *yaml.Node, field string) *SubsurfaceDecl {
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "subsurface must be a mapping {amount, color, radius}", "")
		return nil
	}
	ss := &SubsurfaceDecl{Span: Span{Line: n.Line, Col: n.Column}}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadSubsurfaceObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown subsurface key %q", key), "allowed keys: amount, color, radius")
			continue
		}
		if cadSubsurfaceObj.Off(key, vn) {
			continue
		}
		switch key {
		case "amount":
			ss.Amount = p.parseUnit(vn, kf, "subsurface amount")
		case "color":
			ss.Color, _ = p.parseString(vn, kf)
		case "radius":
			if v, ok := p.parseFloat(vn, kf); ok {
				if v < 0 {
					p.schemaErr(vn, kf, fmt.Sprintf("subsurface radius must be >= 0, got %g", v), "")
				} else {
					ss.Radius = &v
				}
			}
		}
	}
	return ss
}

func isValidTextureSize(v int) bool {
	return v >= 64 && v <= 4096 && (v&(v-1)) == 0
}

func (p *yamlParser) parseCoats(n *yaml.Node, field string) []CoatDecl {
	if n.Kind != yaml.SequenceNode {
		p.schemaErr(n, field, "coats must be a list of names such as moss, or of mappings", "[{where: patina}]")
		return nil
	}
	var out []CoatDecl
	for i, e := range n.Content {
		cf := loaderr.Join(field, i)
		c := CoatDecl{Span: Span{Line: e.Line, Col: e.Column}}
		if e.Kind != yaml.MappingNode {
			if name, ok := p.parseString(e, cf); ok {
				c.Name = name
				out = append(out, c)
			}
			continue
		}
		for j := 0; j+1 < len(e.Content); j += 2 {
			kn, vn := e.Content[j], e.Content[j+1]
			key := kn.Value
			kf := loaderr.Join(cf, key)
			if !cadCoatObj.Has(key) {
				p.schemaErr(kn, kf, fmt.Sprintf("unknown coat key %q", key), "allowed keys: name, color, roughness, metallic, where, amount, reach, film, from")
				continue
			}
			switch key {
			case "name":
				c.Name, _ = p.parseString(vn, kf)
			case "color":
				c.Color, _ = p.parseString(vn, kf)
			case "where":
				c.Where, _ = p.parseString(vn, kf)
			case "film":
				c.Film, _ = p.parseString(vn, kf)
			case "roughness":
				c.Roughness = p.parseUnit(vn, kf, "coat roughness")
			case "metallic":
				c.Metallic = p.parseUnit(vn, kf, "coat metallic")
			case "amount":
				c.Amount = p.parseUnit(vn, kf, "coat amount")
			case "reach":
				if v, ok := p.parseFloat(vn, kf); ok {
					c.Reach = &v
				}
			case "from":
				if vn.Kind == yaml.ScalarNode {
					if name, ok := p.parseString(vn, kf); ok {
						c.From = []string{name}
					}
				} else {
					c.From = p.stringList(vn, kf)
				}
			}
		}
		out = append(out, c)
	}
	return out
}

func (p *yamlParser) parseTexture(n *yaml.Node, field string) *TextureDecl {
	span := Span{Line: n.Line, Col: n.Column}
	if n.Kind == yaml.ScalarNode {
		preset, ok := p.parseString(n, field)
		if !ok {
			return nil
		}
		preset = strings.ToLower(strings.TrimSpace(preset))
		if !slices.Contains(texturePresets, preset) {
			p.schemaErr(n, field, fmt.Sprintf("unknown texture preset %q", preset), "allowed presets: "+strings.Join(texturePresets, ", "))
			return nil
		}
		return &TextureDecl{Preset: preset, Span: span}
	}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "texture must be a preset name or a mapping {preset, wearColor, grimeColor, scale, size, seed, bump, edgeWear, creviceGrime}", "")
		return nil
	}
	td := &TextureDecl{Span: span}
	hasPreset := false
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadTextureObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown texture key %q", key), "allowed keys: preset, wearColor, grimeColor, scale, size, seed, bump, edgeWear, creviceGrime")
			continue
		}
		if cadTextureObj.Off(key, vn) {
			continue
		}
		switch key {
		case "preset":
			hasPreset = true
			if s, ok := p.parseString(vn, kf); ok {
				s = strings.ToLower(strings.TrimSpace(s))
				if !slices.Contains(texturePresets, s) {
					p.schemaErr(vn, kf, fmt.Sprintf("unknown texture preset %q", s), "allowed presets: "+strings.Join(texturePresets, ", "))
				} else {
					td.Preset = s
				}
			}
		case "wearColor":
			td.WearColor, _ = p.parseString(vn, kf)
		case "grimeColor":
			td.GrimeColor, _ = p.parseString(vn, kf)
		case "scale":
			if v, ok := p.parseFloat(vn, kf); ok {
				if v <= 0 {
					p.schemaErr(vn, kf, fmt.Sprintf("texture scale must be > 0, got %g", v), "")
				} else {
					td.Scale = &v
				}
			}
		case "size":
			if v, ok := p.parseInt(vn, kf); ok {
				if !isValidTextureSize(v) {
					p.schemaErr(vn, kf, fmt.Sprintf("texture size must be a power of two in 64..4096, got %d", v), "")
				} else {
					td.Size = &v
				}
			}
		case "seed":
			if v, ok := p.parseInt(vn, kf); ok {
				s64 := int64(v)
				td.Seed = &s64
			}
		case "bump":
			if v, ok := p.parseFloat(vn, kf); ok {
				if v < 0 {
					p.schemaErr(vn, kf, fmt.Sprintf("texture bump must be >= 0, got %g", v), "")
				} else {
					td.Bump = &v
				}
			}
		case "edgeWear":
			td.EdgeWear = p.parseUnit(vn, kf, "texture edgeWear")
		case "creviceGrime":
			td.CreviceGrime = p.parseUnit(vn, kf, "texture creviceGrime")
		}
	}
	if !hasPreset {
		p.schemaErr(n, field, "texture requires a preset", "allowed presets: "+strings.Join(texturePresets, ", "))
		return nil
	}
	if td.Preset == "" {
		return nil
	}
	return td
}

func (p *yamlParser) parseTemplates(n *yaml.Node, field string) []TemplateDecl {
	var out []TemplateDecl
	seen := make(map[string]bool)

	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			kn, vn := n.Content[i], n.Content[i+1]
			name := strings.TrimSpace(kn.Value)
			tf := loaderr.Join(field, name)
			if name == "" {
				p.schemaErr(kn, field, "template name cannot be empty", "")
				continue
			}
			if seen[name] {
				p.schemaErr(kn, tf, fmt.Sprintf("duplicate template %q", name), "")
				continue
			}
			seen[name] = true
			if tmpl, ok := p.parseTemplateBody(vn, tf, name); ok {
				out = append(out, tmpl)
			}
		}
	case yaml.SequenceNode:
		for i, elem := range n.Content {
			tf := loaderr.Join(field, i)
			if tmpl, ok := p.parseTemplateBody(elem, tf, ""); ok {
				if tmpl.Name == "" {
					p.schemaErr(elem, loaderr.Join(tf, "name"), "template needs a name", "")
					continue
				}
				if seen[tmpl.Name] {
					p.schemaErr(elem, loaderr.Join(tf, "name"), fmt.Sprintf("duplicate template %q", tmpl.Name), "")
					continue
				}
				seen[tmpl.Name] = true
				out = append(out, tmpl)
			}
		}
	default:
		p.schemaErr(n, field, "templates must be a mapping or sequence", "")
	}
	return out
}

func (p *yamlParser) parseTemplateBody(n *yaml.Node, field, mapName string) (TemplateDecl, bool) {
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "template must be a YAML mapping", "")
		return TemplateDecl{}, false
	}
	t := TemplateDecl{Name: mapName, Span: Span{Line: n.Line, Col: n.Column}}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadTemplateObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown template key %q", key), "allowed keys: params, parts")
			continue
		}
		if cadTemplateObj.Off(key, vn) {
			continue
		}
		switch key {
		case "name":
			if mapName != "" {
				p.schemaErr(kn, kf, "name is already given by the mapping key", "")
				continue
			}
			t.Name, _ = p.parseString(vn, kf)
		case "params":
			t.Params = p.parseParamsMap(vn, kf)
		case "parts":
			t.Parts = p.parseParts(vn, kf)
		}
	}
	if len(t.Parts) == 0 {
		p.schemaErr(n, loaderr.Join(field, "parts"), "template must declare at least one part", "")
	}
	return t, true
}

func (p *yamlParser) parseParts(n *yaml.Node, field string) []PartDecl {
	if n.Kind != yaml.SequenceNode {
		p.schemaErr(n, field, "parts must be a YAML sequence", "")
		return nil
	}
	out := make([]PartDecl, 0, len(n.Content))
	for i, elem := range n.Content {
		if part, ok := p.parsePart(elem, loaderr.Join(field, i)); ok {
			out = append(out, part)
		}
	}
	return out
}

// cadOpNames are the names of the ops a part's ops list takes.
var cadOpNames = []string{"bevel", "shell", "solidify", "inset", "extrude", "subsurf", "remesh", "draft", "bend", "twist", "taper", "shear", "flutes", "wireframe", "hull", "union", "subtract", "intersect"}

func (p *yamlParser) parsePart(n *yaml.Node, field string) (PartDecl, bool) {
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "part must be a YAML mapping", "write a part in place, as in part: {primitive: cylinder, radius: 2, height: 9}")
		return PartDecl{}, false
	}
	part := PartDecl{Span: Span{Line: n.Line, Col: n.Column}}
	hasMove, hasPos := false, false

	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !CadPartObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown part key %q", key), formspec.UnknownKeyFix(key, CadPartObj.Keys(), "cad"))
			continue
		}
		if CadPartObj.Off(key, vn) {
			continue
		}
		switch key {
		case "name":
			part.Name, _ = p.parseString(vn, kf)
		case "material":
			part.Material, _ = p.parseString(vn, kf)
		case "primitive", "shape":
			if part.Primitive != "" {
				p.schemaErr(kn, kf, "primitive/shape specified twice", "")
				continue
			}
			part.Primitive, _ = p.parseString(vn, kf)
		case "use":
			part.Use, _ = p.parseString(vn, kf)
		case "with":
			part.With = p.parseParamsMap(vn, kf)
		case "parts", "children":
			part.Parts = p.parseParts(vn, kf)
		case "size":
			if vn.Kind == yaml.ScalarNode {
				// One size for every axis: a cube, a text's em or a thread's nominal diameter.
				if e := p.parseExpr(vn, kf); e.Set {
					part.Size = Vec3Expr{X: e, Y: e, Z: e, Set: true, Span: e.Span}
				}
			} else {
				part.Size, _ = p.parseVec3Expr(vn, kf)
			}
		case "width":
			part.Width = p.parseExpr(vn, kf)
		case "height":
			part.Height = p.parseExpr(vn, kf)
		case "depth":
			part.Depth = p.parseExpr(vn, kf)
		case "radius":
			part.Radius = p.parseExpr(vn, kf)
		case "radiusBottom":
			part.RadiusBottom = p.parseExpr(vn, kf)
		case "radiusTop":
			part.RadiusTop = p.parseExpr(vn, kf)
		case "majorRadius":
			part.MajorRadius = p.parseExpr(vn, kf)
		case "minorRadius":
			part.MinorRadius = p.parseExpr(vn, kf)
		case "outerRadius":
			part.OuterRadius = p.parseExpr(vn, kf)
		case "innerRadius":
			part.InnerRadius = p.parseExpr(vn, kf)
		case "segments":
			part.Segments = p.parseExpr(vn, kf)
		case "rings":
			part.Rings = p.parseExpr(vn, kf)
		case "majorSegments":
			part.MajorSegments = p.parseExpr(vn, kf)
		case "minorSegments":
			part.MinorSegments = p.parseExpr(vn, kf)
		case "profile", "points":
			part.Profile = p.parseProfile2D(vn, kf)
		case "holes":
			if vn.Kind != yaml.SequenceNode {
				p.schemaErr(vn, kf, "holes must be a sequence of 2D polygons", "")
			} else {
				for hi, hn := range vn.Content {
					part.Holes = append(part.Holes, p.parseProfile2D(hn, loaderr.Join(kf, hi)))
				}
			}
		case "sections":
			if vn.Kind != yaml.SequenceNode {
				p.schemaErr(vn, kf, "sections must be a sequence of 3D point loops", "")
			} else {
				for si, sn := range vn.Content {
					sf := loaderr.Join(kf, si)
					if sn.Kind != yaml.SequenceNode {
						p.schemaErr(sn, sf, "section must be a sequence of [x, y, z] points", "")
						continue
					}
					var sec []Vec3Expr
					for pi, pn := range sn.Content {
						if pt, ok := p.parseVec3Expr(pn, loaderr.Join(sf, pi)); ok {
							sec = append(sec, pt)
						}
					}
					part.Sections = append(part.Sections, sec)
				}
			}
		case "path":
			part.Path, part.PathCurve = p.parsePath(vn, kf)
		case "closed":
			part.Closed, _ = p.parseBool(vn, kf)
		case "angle":
			part.Angle = p.parseExpr(vn, kf)
		case "angleDeg":
			part.AngleDeg = p.parseExpr(vn, kf)
		case "profileAxis":
			part.ProfileAxis, _ = p.parseVec3Expr(vn, kf)
		case "sag":
			part.Sag = p.parseExpr(vn, kf)
		case "pathScales":
			if vn.Kind != yaml.SequenceNode || len(vn.Content) == 0 {
				p.schemaErr(vn, kf, "pathScales needs one [width, height] multiplier per path point", "")
				continue
			}
			for i, n := range vn.Content {
				if v, ok := p.parseVec2Expr(n, loaderr.Join(kf, i)); ok {
					part.PathScales = append(part.PathScales, v)
				}
			}
		case "endScale":
			part.EndScale = p.parseExpr(vn, kf)
		case "twist":
			part.Twist = p.parseExpr(vn, kf)
		case "twistDeg":
			part.TwistDeg = p.parseExpr(vn, kf)
		case "teeth":
			part.Teeth = p.parseExpr(vn, kf)
		case "module":
			part.Module = p.parseExpr(vn, kf)
		case "thickness":
			part.Thickness = p.parseExpr(vn, kf)
		case "pressureAngle":
			part.PressureAngle = p.parseExpr(vn, kf)
		case "pressureAngleDeg":
			part.PressureAngleDeg = p.parseExpr(vn, kf)
		case "boreRadius", "bore":
			part.BoreRadius = p.parseExpr(vn, kf)
		case "boreSegments":
			part.BoreSegments = p.parseExpr(vn, kf)
		case "rootFillet":
			part.RootFillet = p.parseExpr(vn, kf)
		case "flankSegments":
			part.FlankSegments = p.parseExpr(vn, kf)
		case "edges":
			part.Edges = p.parseEdges(vn, kf)
		case "fasten":
			part.Fasten = p.parseFasten(vn, kf)
		case "handmade":
			part.Handmade = p.parseHand(vn, kf)
		case "folds":
			part.Folds = p.parseFolds(vn, kf)
		case "hem":
			part.Hem = p.parseHem(vn, kf)
		case "pitch":
			part.Pitch = p.parseExpr(vn, kf)
		case "turns":
			part.Turns = p.parseExpr(vn, kf)
		case "text":
			part.Text, _ = p.parseString(vn, kf)
		case "font":
			if vn.Kind == yaml.MappingNode {
				if len(vn.Content) == 2 && vn.Content[0].Value == BrushFont {
					part.Font = BrushFont
					part.FontFile, _ = p.parseString(vn.Content[1], kf)
				} else {
					p.schemaErr(vn, kf, "font takes one key here, brush: the font file for letters the brush does not know", "")
				}
			} else if f, ok := p.parseString(vn, kf); ok {
				if part.Font, part.FontFile, ok = ParseFont(f); !ok {
					p.schemaErr(vn, kf, fmt.Sprintf("unknown font %q", f), "use "+strings.Join(fontNames, ", ")+", a .ttf, .otf or .ttc file, or "+BrushFont+" for lettering painted by hand")
				}
			}
		case "vertical":
			part.Vertical, _ = p.parseBool(vn, kf)
		case "textAlign":
			if a, ok := p.parseString(vn, kf); ok {
				if slices.Contains(textAligns, a) {
					part.TextAlign = a
				} else {
					p.schemaErr(vn, kf, fmt.Sprintf("textAlign must be left, center or right, got %q", a), "")
				}
			}
		case "length":
			part.Length = p.parseExpr(vn, kf)
		case "internal":
			part.Internal, _ = p.parseBool(vn, kf)
		case "hand":
			if h, ok := p.parseString(vn, kf); ok {
				switch h {
				case "left":
					part.LeftHand = true
				case "right":
				default:
					p.schemaErr(vn, kf, fmt.Sprintf("hand must be right or left, got %q", h), "")
				}
			}
		case "chamfer":
			if b, err := strconv.ParseBool(vn.Value); err == nil && vn.Tag == "!!bool" {
				part.Chamfer = &b
			} else {
				part.ChamferWidth = p.parseExpr(vn, kf)
			}
		case "axis":
			if ax, ok := p.parseString(vn, kf); ok {
				if l := strings.ToLower(strings.TrimSpace(ax)); slices.Contains(axisNames, l) {
					part.Axis = l
				} else {
					p.schemaErr(vn, kf, fmt.Sprintf("axis must be x, y or z, got %q", ax), "")
				}
			}
		case "file":
			part.File, _ = p.parseString(vn, kf)
		case "repair":
			part.Repair, _ = p.parseBool(vn, kf)
		case "pivot":
			part.Pivot, _ = p.parseVec3Expr(vn, kf)
		case "warp":
			part.Warp = p.parseWarp(vn, kf)
		case "rigid":
			part.Rigid, _ = p.parseBool(vn, kf)
		case "move":
			hasMove = true
			part.Move, _ = p.parseVec3Expr(vn, kf)
		case "pos":
			hasPos = true
			part.Move, _ = p.parseVec3Expr(vn, kf)
		case "rot":
			part.Rot, _ = p.parseVec3Expr(vn, kf)
		case "rotDeg":
			part.RotDeg, _ = p.parseVec3Expr(vn, kf)
		case "from":
			part.From, _ = p.parseVec3Expr(vn, kf)
		case "to":
			part.To, _ = p.parseVec3Expr(vn, kf)
		case "dir":
			part.Dir, _ = p.parseVec3Expr(vn, kf)
		case "scale":
			part.Scale = p.parseScale(vn, kf)
		case "mirror":
			part.Mirror = p.parseMirror(vn, kf)
		case "on":
			part.On = p.parseOn(vn, kf)
		case "onto":
			part.Onto = p.parseOnto(vn, kf)
		case "align":
			part.Align = p.parseAlign(vn, kf)
		case "pattern":
			if vn.Kind != yaml.SequenceNode {
				part.Patterns = []PatternSpec{p.parsePattern(vn, kf)}
				continue
			}
			for pi, pn := range vn.Content {
				part.Patterns = append(part.Patterns, p.parsePattern(pn, loaderr.Join(kf, pi)))
			}
		case "cover":
			part.Cover = p.parseCover(vn, kf)
		case "heap":
			part.Heap = p.parseHeap(vn, kf)
		case "ops", "modifiers":
			part.Ops = p.parseOps(vn, kf)
		}
	}

	if hasMove && hasPos {
		p.schemaErr(n, field, "cannot set both move and pos on the same part", "keep either move or pos")
	}
	if part.Rot.Set && part.RotDeg.Set {
		p.schemaErr(n, field, "cannot set both rot and rotDeg on the same part", "use rot (radians) or rotDeg (degrees)")
	}
	if part.Angle.Set && part.AngleDeg.Set {
		p.schemaErr(n, field, "cannot set both angle and angleDeg", "")
	}
	if part.Twist.Set && part.TwistDeg.Set {
		p.schemaErr(n, field, "cannot set both twist and twistDeg", "")
	}
	if part.PressureAngle.Set && part.PressureAngleDeg.Set {
		p.schemaErr(n, field, "cannot set both pressureAngle and pressureAngleDeg", "")
	}

	if part.Sag.Set && !strings.EqualFold(strings.TrimSpace(part.Primitive), "sweep") {
		p.schemaErr(n, field, "sag requires a sweep", "")
	}
	kinds := 0
	if part.Primitive != "" {
		kinds++
	}
	if part.Use != "" {
		kinds++
	}
	if len(part.Parts) > 0 {
		kinds++
	}
	if part.Cover.Set {
		kinds++
	}
	if part.Heap.Set {
		kinds++
	}
	if kinds == 0 {
		p.schemaErr(n, field, "part must specify primitive (or shape), use (template), cover, heap, or nested parts", "write what the part is, as in primitive: box, size: [4, 2, 1]")
	} else if kinds > 1 {
		p.schemaErr(n, field, "part may only specify one of primitive, use, cover, heap, or nested parts", "")
	}
	return part, true
}

func (p *yamlParser) parseMirror(n *yaml.Node, field string) [3]bool {
	var out [3]bool
	applyAxis := func(s string, node *yaml.Node) {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "x":
			out[0] = true
		case "y":
			out[1] = true
		case "z":
			out[2] = true
		default:
			p.schemaErr(node, field, fmt.Sprintf("invalid mirror axis %q; expected x, y or z", s), "mirror: x puts the part on the other side of x = 0; pattern: {kind: mirror, axis: x} keeps both sides")
		}
	}
	switch n.Kind {
	case yaml.ScalarNode:
		applyAxis(n.Value, n)
	case yaml.SequenceNode:
		if len(n.Content) == 3 {
			allBool := true
			var bs [3]bool
			for i, elem := range n.Content {
				if elem.Kind != yaml.ScalarNode {
					allBool = false
					break
				}
				b, err := strconv.ParseBool(strings.TrimSpace(elem.Value))
				if err != nil {
					allBool = false
					break
				}
				bs[i] = b
			}
			if allBool {
				return bs
			}
		}
		for _, elem := range n.Content {
			if elem.Kind != yaml.ScalarNode {
				p.schemaErr(elem, field, "mirror axis must be x, y or z", "")
				continue
			}
			applyAxis(elem.Value, elem)
		}
	default:
		p.schemaErr(n, field, "mirror must be an axis ('x', 'y', 'z'), list of axes, or [bool, bool, bool]", "")
	}
	return out
}

func (p *yamlParser) parseOn(n *yaml.Node, field string) OnSpec {
	spec := OnSpec{Set: true, Face: "top", Span: Span{Line: n.Line, Col: n.Column}}
	switch n.Kind {
	case yaml.ScalarNode:
		spec.Target = strings.TrimSpace(n.Value)
		if spec.Target == "" {
			p.schemaErr(n, field, "on target part name cannot be empty", "")
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			kn, vn := n.Content[i], n.Content[i+1]
			key := kn.Value
			kf := loaderr.Join(field, key)
			if !cadOnObj.Has(key) {
				p.schemaErr(kn, kf, fmt.Sprintf("unknown on key %q", key), "allowed keys: target, face, offset")
				continue
			}
			if cadOnObj.Off(key, vn) {
				continue
			}
			switch key {
			case "target", "part":
				spec.Target, _ = p.parseString(vn, kf)
			case "face":
				spec.Face, _ = p.parseString(vn, kf)
			case "offset":
				spec.Offset = p.parseExpr(vn, kf)
			}
		}
		if strings.TrimSpace(spec.Target) == "" {
			p.schemaErr(n, loaderr.Join(field, "target"), "on placement requires target", "")
		}
		if !validFaceName(spec.Face) {
			p.schemaErr(n, loaderr.Join(field, "face"), fmt.Sprintf("unknown face %q", spec.Face), "use top, bottom, left, right, front, back, +x, -x, +y, -y, +z or -z")
		}
	default:
		p.schemaErr(n, field, "on must be a target part name or mapping {target, face, offset}", "")
	}
	return spec
}

func (p *yamlParser) parseOnto(n *yaml.Node, field string) OntoSpec {
	spec := OntoSpec{Set: true, Face: "front", Span: Span{Line: n.Line, Col: n.Column}}
	switch n.Kind {
	case yaml.ScalarNode:
		spec.Target = strings.TrimSpace(n.Value)
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			kn, vn := n.Content[i], n.Content[i+1]
			key := kn.Value
			kf := loaderr.Join(field, key)
			if !cadOntoObj.Has(key) {
				p.schemaErr(kn, kf, fmt.Sprintf("unknown onto key %q", key), "allowed keys: target, face, at, turnDeg")
				continue
			}
			if cadOntoObj.Off(key, vn) {
				continue
			}
			switch key {
			case "target", "part":
				spec.Target, _ = p.parseString(vn, kf)
			case "face":
				spec.Face, _ = p.parseString(vn, kf)
			case "at":
				spec.At, _ = p.parseVec2Expr(vn, kf)
			case "turnDeg":
				spec.TurnDeg = p.parseExpr(vn, kf)
			}
		}
	default:
		p.schemaErr(n, field, "onto must be the name of a part beside it, or a mapping {target, face, at, turnDeg}", "")
		return spec
	}
	if spec.Target == "" {
		p.schemaErr(n, loaderr.Join(field, "target"), "onto names the part to lie on", "")
	}
	if !validFaceName(spec.Face) {
		p.schemaErr(n, loaderr.Join(field, "face"), fmt.Sprintf("unknown face %q", spec.Face), "use front, back, left, right, top or bottom")
	}
	return spec
}

func (p *yamlParser) parseAlign(n *yaml.Node, field string) AlignSpec {
	spec := AlignSpec{Set: true, Span: Span{Line: n.Line, Col: n.Column}}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "align must be a YAML mapping with x, y, z and optional target", "")
		return spec
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadAlignObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown align key %q", key), "allowed keys: target, x, y, z")
			continue
		}
		if cadAlignObj.Off(key, vn) {
			continue
		}
		switch key {
		case "target", "part":
			spec.Target, _ = p.parseString(vn, kf)
		case "x":
			spec.X = p.parseAxisAlign(vn, kf)
		case "y":
			spec.Y = p.parseAxisAlign(vn, kf)
		case "z":
			spec.Z = p.parseAxisAlign(vn, kf)
		}
	}
	return spec
}

func (p *yamlParser) parseAxisAlign(n *yaml.Node, field string) AxisAlignSpec {
	ax := AxisAlignSpec{Set: true, Anchor: "center", Span: Span{Line: n.Line, Col: n.Column}}
	switch n.Kind {
	case yaml.ScalarNode:
		val := strings.TrimSpace(n.Value)
		lower := strings.ToLower(val)
		if slices.Contains(anchorNames, lower) {
			ax.Anchor = lower
			ax.ToKeyword = lower
		} else {
			ax.ToValue = p.parseExpr(n, field)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			kn, vn := n.Content[i], n.Content[i+1]
			key := kn.Value
			kf := loaderr.Join(field, key)
			if !cadAxisAlignObj.Has(key) {
				p.schemaErr(kn, kf, fmt.Sprintf("unknown axis align key %q", key), "allowed keys: target, anchor, to, offset")
				continue
			}
			if cadAxisAlignObj.Off(key, vn) {
				continue
			}
			switch key {
			case "target", "part":
				ax.Target, _ = p.parseString(vn, kf)
			case "anchor", "from":
				v, ok := p.parseString(vn, kf)
				if ok {
					l := strings.ToLower(strings.TrimSpace(v))
					if !slices.Contains(anchorNames, l) {
						p.schemaErr(vn, kf, fmt.Sprintf("anchor must be min, center or max, got %q", v), "")
					} else {
						ax.Anchor = l
					}
				}
			case "to":
				if vn.Kind != yaml.ScalarNode {
					p.schemaErr(vn, kf, "to must be min, center, max, or a number/expression", "")
					continue
				}
				l := strings.ToLower(strings.TrimSpace(vn.Value))
				if slices.Contains(anchorNames, l) {
					ax.ToKeyword = l
				} else {
					ax.ToValue = p.parseExpr(vn, kf)
				}
			case "offset":
				ax.Offset = p.parseExpr(vn, kf)
			}
		}
		if ax.ToKeyword == "" && !ax.ToValue.Set {
			// Default to matching anchor on target.
			ax.ToKeyword = ax.Anchor
		}
	default:
		p.schemaErr(n, field, "axis align must be min/center/max, a number/expression, or {target, anchor, to, offset}", "")
	}
	return ax
}

// parseScale reads one factor or one per axis.
func (p *yamlParser) parseScale(n *yaml.Node, field string) Vec3Expr {
	if n.Kind != yaml.ScalarNode {
		v, _ := p.parseVec3Expr(n, field)
		return v
	}
	e := p.parseExpr(n, field)
	return Vec3Expr{X: e, Y: e, Z: e, Set: e.Set, Span: e.Span}
}

// parsePath reads a path: points joined by straight lines, or a curve.
func (p *yamlParser) parsePath(n *yaml.Node, field string) (pts []Vec3Expr, curve CurveSpec) {
	switch n.Kind {
	case yaml.MappingNode:
		curve = p.parseCurve(n, field)
	case yaml.SequenceNode:
		for i, pn := range n.Content {
			if pt, ok := p.parseVec3Expr(pn, loaderr.Join(field, i)); ok {
				pts = append(pts, pt)
			}
		}
	default:
		p.schemaErr(n, field, "path must be a sequence of [x, y, z] points or a smooth, arc, ellipse or helix mapping", "")
	}
	return pts, curve
}

func (p *yamlParser) parseJitter(n *yaml.Node, field string) JitterSpec {
	spec := JitterSpec{Set: true, Span: Span{Line: n.Line, Col: n.Column}}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "jitter must be a YAML mapping", "write how far each copy may stray, as in jitter: {offset: [.01, 0, .01], rotDeg: [0, 5, 0], scale: .1}")
		return spec
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadJitterObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown jitter key %q", key), formspec.UnknownKeyFix(key, cadJitterObj.Keys(), "cad"))
			continue
		}
		if cadJitterObj.Off(key, vn) {
			continue
		}
		switch key {
		case "offset":
			spec.Offset, _ = p.parseVec3Expr(vn, kf)
		case "rot":
			spec.Rot, _ = p.parseVec3Expr(vn, kf)
		case "rotDeg":
			spec.RotDeg, _ = p.parseVec3Expr(vn, kf)
		case "scale":
			spec.Scale = p.parseScale(vn, kf)
		case "seed":
			spec.Seed, _ = p.parseInt(vn, kf)
		}
	}
	if spec.Rot.Set && spec.RotDeg.Set {
		p.schemaErr(n, field, "cannot set both rot and rotDeg in jitter", "use rot (radians) or rotDeg (degrees)")
	}
	return spec
}

func (p *yamlParser) parseWarp(n *yaml.Node, field string) []WarpDecl {
	const how = "as in warp: [{taper: 1.2}, {sag: .3, axis: x}, {bend: 8, dir: x}]"
	if n.Kind != yaml.SequenceNode {
		p.schemaErr(n, field, "warp must be a list, whose steps are taken in order", how)
		return nil
	}
	var out []WarpDecl
	for i, en := range n.Content {
		ef := loaderr.Join(field, i)
		if en.Kind != yaml.MappingNode {
			p.schemaErr(en, ef, "a step of a warp must be a YAML mapping", how)
			continue
		}
		w := WarpDecl{Span: Span{Line: en.Line, Col: en.Column}}
		for k := 0; k+1 < len(en.Content); k += 2 {
			kn, vn := en.Content[k], en.Content[k+1]
			key := kn.Value
			kf := loaderr.Join(ef, key)
			if !cadWarpObj.Has(key) {
				p.schemaErr(kn, kf, fmt.Sprintf("unknown warp key %q", key), formspec.UnknownKeyFix(key, cadWarpObj.Keys(), "cad"))
				continue
			}
			if cadWarpObj.Off(key, vn) {
				continue
			}
			switch key {
			case "axis":
				w.Axis, _ = p.parseString(vn, kf)
				if !slices.Contains(axisNames, w.Axis) {
					p.schemaErr(vn, kf, fmt.Sprintf("axis must be x, y or z, got %q", w.Axis), "")
				}
			case "dir":
				w.Dir, _ = p.parseString(vn, kf)
				if !slices.Contains(axisNames, strings.TrimLeft(w.Dir, "+-")) {
					p.schemaErr(vn, kf, fmt.Sprintf("dir must be x, y or z, or -x, -y or -z for the other way, got %q", w.Dir), "")
				}
			case "whole":
				w.Whole, _ = p.parseBool(vn, kf)
			default:
				if w.Kind != "" {
					p.schemaErr(kn, kf, fmt.Sprintf("a step of a warp is one thing, not %s and %s", w.Kind, key), "give each an entry of its own, "+how)
					continue
				}
				if w.Kind = key; key == "bend" && vn.Kind == yaml.SequenceNode {
					for j, pn := range vn.Content {
						v, _ := p.parseVec3Expr(pn, loaderr.Join(kf, j))
						w.Line = append(w.Line, v)
					}
					if len(w.Line) < 2 {
						p.schemaErr(vn, kf, "a centre line needs at least two points", "")
					}
				} else {
					w.Amount = p.parseExpr(vn, kf)
				}
			}
		}
		if w.Kind == "" {
			p.schemaErr(en, ef, "a step of a warp needs bend, taper, swell, sag or twist", how)
			continue
		}
		if w.Dir != "" && (w.Kind != "bend" || w.Line != nil) {
			p.schemaErr(en, ef, "dir is for a bend by an angle", "")
		}
		if w.Whole && w.Kind != "sag" {
			p.schemaErr(en, ef, "whole is for a sag", "")
		}
		out = append(out, w)
	}
	return out
}

func (p *yamlParser) parseHeap(n *yaml.Node, field string) HeapSpec {
	spec := HeapSpec{Set: true, Form: "chunk", Order: "mixed", Span: Span{Line: n.Line, Col: n.Column}}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "heap must be a YAML mapping", "as in heap: {on: tray, size: .04, materials: [coal, ash]}")
		return spec
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadHeapObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown heap key %q", key), formspec.UnknownKeyFix(key, cadHeapObj.Keys(), "cad"))
			continue
		}
		if cadHeapObj.Off(key, vn) {
			continue
		}
		name := func(known []string) string {
			s, ok := p.parseString(vn, kf)
			s = strings.ToLower(strings.TrimSpace(s))
			if ok && !slices.Contains(known, s) {
				p.schemaErr(vn, kf, fmt.Sprintf("%s must be one of %s, got %q", key, strings.Join(known, ", "), s), formspec.ValueFix(key, s, known, ""))
			}
			return s
		}
		switch key {
		case "on":
			spec.On, _ = p.parseString(vn, kf)
		case "form":
			spec.Form = name(heapForms)
		case "order":
			spec.Order = name(heapOrders)
		case "size":
			spec.Size = p.parseExpr(vn, kf)
		case "height":
			spec.Height = p.parseExpr(vn, kf)
		case "jitter":
			spec.Jitter = p.parseExpr(vn, kf)
		case "width":
			if vn.Kind == yaml.ScalarNode {
				spec.Width.X = p.parseExpr(vn, kf)
			} else {
				spec.Width, _ = p.parseVec2Expr(vn, kf)
			}
		case "at":
			spec.At, _ = p.parseVec2Expr(vn, kf)
		case "materials":
			spec.Materials = p.stringList(vn, kf)
		case "seed":
			spec.Seed, _ = p.parseInt(vn, kf)
		}
	}
	if spec.On == "" {
		p.schemaErr(n, loaderr.Join(field, "on"), "heap needs on: the name of an earlier part to lie on or in", "")
	}
	if !spec.Size.Set {
		p.schemaErr(n, loaderr.Join(field, "size"), "heap needs size: how long a piece is", "")
	}
	return spec
}

func (p *yamlParser) parseCover(n *yaml.Node, field string) CoverSpec {
	spec := CoverSpec{Set: true, Form: "brick", Span: Span{Line: n.Line, Col: n.Column}}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "cover must be a YAML mapping", "as in cover: {on: wall, form: brick, size: [22, 7]}")
		return spec
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadCoverObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown cover key %q", key), formspec.UnknownKeyFix(key, cadCoverObj.Keys(), "cad"))
			continue
		}
		if cadCoverObj.Off(key, vn) {
			continue
		}
		name := func(known []string) string {
			s, ok := p.parseString(vn, kf)
			s = strings.ToLower(strings.TrimSpace(s))
			if ok && !slices.Contains(known, s) {
				p.schemaErr(vn, kf, fmt.Sprintf("%s must be one of %s, got %q", key, strings.Join(known, ", "), s), formspec.ValueFix(key, s, known, ""))
			}
			return s
		}
		switch key {
		case "on":
			spec.On, _ = p.parseString(vn, kf)
		case "form":
			spec.Form = name(coverForms)
		case "face":
			spec.Face = name(coverFaces)
		case "bond":
			spec.Bond = name(coverBonds)
		case "along":
			spec.Along = name([]string{"x", "y", "z", "-x", "-y", "-z"})
		case "size":
			if vn.Kind == yaml.ScalarNode {
				spec.Size.X = p.parseExpr(vn, kf)
			} else {
				spec.Size, _ = p.parseVec2Expr(vn, kf)
			}
		case "gap":
			spec.Gap = p.parseExpr(vn, kf)
		case "thickness":
			spec.Thickness = p.parseExpr(vn, kf)
		case "jitter":
			spec.Jitter = p.parseExpr(vn, kf)
		case "from":
			spec.From = p.parseExpr(vn, kf)
		case "to":
			spec.To = p.parseExpr(vn, kf)
		case "materials":
			spec.Materials = p.stringList(vn, kf)
		case "except":
			spec.Except = p.stringList(vn, kf)
		case "seed":
			spec.Seed, _ = p.parseInt(vn, kf)
		}
	}
	if spec.On == "" {
		p.schemaErr(n, loaderr.Join(field, "on"), "cover needs on: the name of an earlier part to lie on", "")
	}
	return spec
}

// parseCopyParams reads the parameters a pattern gives each copy.
func (p *yamlParser) parseCopyParams(n *yaml.Node, field string) []CopyParam {
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "expected a mapping of parameter names to expressions or lists of values", "as in with: {h: [3, 5, 4], r: 1 + i * .2}")
		return nil
	}
	var out []CopyParam
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		kf := loaderr.Join(field, kn.Value)
		cp := CopyParam{Name: strings.TrimSpace(kn.Value), Span: Span{Line: kn.Line, Col: kn.Column}}
		if vn.Kind == yaml.SequenceNode {
			for k, en := range vn.Content {
				if e := p.parseExpr(en, loaderr.Join(kf, k)); e.Set {
					cp.List = append(cp.List, e)
				}
			}
		} else {
			cp.Expr = p.parseExpr(vn, kf)
		}
		if cp.Name == "" || len(cp.List) == 0 && !cp.Expr.Set {
			p.schemaErr(kn, kf, "a parameter needs a name and a value", "")
			continue
		}
		out = append(out, cp)
	}
	return out
}

// stringList reads a list of names.
func (p *yamlParser) stringList(n *yaml.Node, field string) []string {
	if n.Kind != yaml.SequenceNode || len(n.Content) == 0 {
		p.schemaErr(n, field, "expected a list of names", "as in [brick_a, brick_b]")
		return nil
	}
	var out []string
	for i, en := range n.Content {
		if s, ok := p.parseString(en, loaderr.Join(field, i)); ok {
			out = append(out, s)
		}
	}
	return out
}

func (p *yamlParser) parsePattern(n *yaml.Node, field string) PatternSpec {
	spec := PatternSpec{Span: Span{Line: n.Line, Col: n.Column}}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "pattern must be a YAML mapping", "")
		return spec
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadPatternObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown pattern key %q", key), "allowed keys: "+strings.Join(cadPatternObj.Keys(), ", "))
			continue
		}
		if cadPatternObj.Off(key, vn) {
			continue
		}
		switch key {
		case "kind", "type":
			spec.Kind, _ = p.parseString(vn, kf)
		case "count":
			if vn.Kind == yaml.SequenceNode {
				spec.Counts, _ = p.parseVec3Expr(vn, kf)
			} else {
				spec.Count = p.parseExpr(vn, kf)
			}
		case "points":
			if vn.Kind != yaml.SequenceNode {
				p.schemaErr(vn, kf, "pattern points must be a sequence of [x, y, z] offsets", "")
				continue
			}
			for pi, pn := range vn.Content {
				var size Expr
				if pn.Kind == yaml.SequenceNode && len(pn.Content) == 4 {
					size = p.parseExpr(pn.Content[3], loaderr.Join(loaderr.Join(kf, pi), 3))
					pn = &yaml.Node{Kind: yaml.SequenceNode, Content: pn.Content[:3], Line: pn.Line, Column: pn.Column}
				}
				if pt, ok := p.parseVec3Expr(pn, loaderr.Join(kf, pi)); ok {
					spec.Points, spec.PointScales = append(spec.Points, pt), append(spec.PointScales, size)
				}
			}
		case "along":
			spec.Path, spec.PathCurve = p.parsePath(vn, kf)
		case "step", "offset":
			spec.Step, _ = p.parseVec3Expr(vn, kf)
		case "center":
			if vn.Kind == yaml.ScalarNode {
				spec.CenterLinear, _ = p.parseBool(vn, kf)
			} else {
				spec.CenterPoint, _ = p.parseVec3Expr(vn, kf)
			}
		case "axis":
			ax, ok := p.parseString(vn, kf)
			if ok {
				l := strings.ToLower(strings.TrimSpace(ax))
				if !slices.Contains(axisNames, l) {
					p.schemaErr(vn, kf, fmt.Sprintf("pattern axis must be x, y or z, got %q", ax), "")
				} else {
					spec.Axis = l
				}
			}
		case "radius":
			spec.Radius = p.parseExpr(vn, kf)
		case "startAngle":
			spec.StartAngle = p.parseExpr(vn, kf)
		case "startAngleDeg":
			spec.StartAngleDeg = p.parseExpr(vn, kf)
		case "angle":
			spec.Angle = p.parseExpr(vn, kf)
		case "angleDeg":
			spec.AngleDeg = p.parseExpr(vn, kf)
		case "rotate":
			if b, ok := p.parseBool(vn, kf); ok {
				spec.Rotate = &b
			}
		case "scale":
			spec.Scale = p.parseExpr(vn, kf)
		case "jitter":
			spec.Jitter = p.parseJitter(vn, kf)
		case "materials":
			spec.Materials = p.stringList(vn, kf)
		case "skip":
			if vn.Kind != yaml.SequenceNode {
				p.schemaErr(vn, kf, "skip must be a list of the copies to leave out", "as in skip: [0, 3]")
				continue
			}
			for si, sn := range vn.Content {
				var sk SkipSpec
				if sn.Kind == yaml.SequenceNode {
					sk.Cell, _ = p.parseVec3Expr(sn, loaderr.Join(kf, si))
				} else {
					sk.Index = p.parseExpr(sn, loaderr.Join(kf, si))
				}
				spec.Skip = append(spec.Skip, sk)
			}
		case "with":
			spec.With = p.parseCopyParams(vn, kf)
		}
	}
	kind := strings.ToLower(strings.TrimSpace(spec.Kind))
	along := len(spec.Path) > 0 || spec.PathCurve.Set
	switch {
	case kind != "":
	case along:
		kind = "along"
	case len(spec.Points) > 0:
		kind = "points"
	}
	if kind == "circular" || kind == "polar" {
		kind = "radial"
	}
	if !slices.Contains(patternKinds, kind) {
		p.schemaErr(n, loaderr.Join(field, "kind"), fmt.Sprintf("pattern kind must be linear, radial, grid, points, along or mirror, got %q", spec.Kind), "")
	} else {
		spec.Kind = kind
	}
	switch {
	case spec.Kind == "points":
		if len(spec.Points) == 0 {
			p.schemaErr(n, loaderr.Join(field, "points"), "pattern kind points requires points: a list of [x, y, z] offsets", "")
		}
		if spec.Count.Set || spec.Counts.Set {
			p.schemaErr(n, loaderr.Join(field, "count"), "pattern kind points takes one copy per point, not count", "remove count")
		}
	case spec.Kind == "grid":
		if !spec.Counts.Set {
			p.schemaErr(n, loaderr.Join(field, "count"), "pattern kind grid requires count: [nx, ny, nz]", "")
		}
	case spec.Kind == "mirror":
		if spec.Count.Set || spec.Counts.Set {
			p.schemaErr(n, loaderr.Join(field, "count"), "pattern kind mirror makes one copy on the other side, not count", "remove count")
		}
	case spec.Counts.Set:
		p.schemaErr(n, loaderr.Join(field, "count"), "a count list is for kind: grid", "use a single count, or kind: grid")
	case !spec.Count.Set:
		p.schemaErr(n, loaderr.Join(field, "count"), "pattern requires count", "")
	}
	if len(spec.Points) > 0 && spec.Kind != "points" {
		p.schemaErr(n, loaderr.Join(field, "points"), "points is for kind: points", "")
	}
	if along != (spec.Kind == "along") {
		p.schemaErr(n, loaderr.Join(field, "along"), "pattern kind along goes with along: the points or the curve to follow", "as in along: {smooth: [[0, 0, 0], [5, 2, 0], [9, 0, 0]]}, count: 8")
	}
	if spec.StartAngle.Set && spec.StartAngleDeg.Set {
		p.schemaErr(n, field, "cannot set both startAngle and startAngleDeg", "")
	}
	if spec.Angle.Set && spec.AngleDeg.Set {
		p.schemaErr(n, field, "cannot set both angle and angleDeg", "")
	}
	return spec
}

func (p *yamlParser) parseOps(n *yaml.Node, field string) []OpDecl {
	if n.Kind != yaml.SequenceNode {
		p.schemaErr(n, field, "ops must be a YAML sequence of modifier/boolean steps", "")
		return nil
	}
	out := make([]OpDecl, 0, len(n.Content))
	world := false
	for i, elem := range n.Content {
		if op, ok := p.parseOp(elem, loaderr.Join(field, i)); ok {
			if world && op.localAt != nil {
				p.schemaErr(op.localAt, loaderr.Join(field, i, "frame"), "an op after a frame: world op cannot run in the local frame: the part is already placed", "move this op above the first frame: world op, or drop frame: local and give it the placed part's coordinates")
			}
			world = world || op.World
			out = append(out, op)
		}
	}
	return out
}

func (p *yamlParser) parseOp(n *yaml.Node, field string) (OpDecl, bool) {
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "op entry must be a YAML mapping", "")
		return OpDecl{}, false
	}
	op := OpDecl{Span: Span{Line: n.Line, Col: n.Column}}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadOpObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown op key %q", key), formspec.UnknownKeyFix(key, cadOpObj.Keys(), "cad"))
			continue
		}
		if cadOpObj.Off(key, vn) {
			continue
		}
		switch key {
		case "op", "type", "kind":
			s, ok := p.parseString(vn, kf)
			if ok {
				op.Op = strings.ToLower(strings.TrimSpace(s))
			}
		case "edges":
			op.Edges = p.parseEdgeSelector(vn, kf)
		case "width":
			op.Width = p.parseExpr(vn, kf)
		case "segments":
			op.Segments = p.parseExpr(vn, kf)
		case "clamp":
			if b, ok := p.parseBool(vn, kf); ok {
				op.Clamp = &b
			}
		case "thickness":
			op.Thickness = p.parseExpr(vn, kf)
		case "openTop":
			op.OpenTop, _ = p.parseBool(vn, kf)
		case "openFaces":
			op.OpenFaces = p.parseFaceSelector(vn, kf)
		case "innerMaterial":
			op.InnerMaterial, _ = p.parseString(vn, kf)
		case "faces":
			op.Faces = p.parseFaceSelector(vn, kf)
		case "amount":
			op.Amount = p.parseExpr(vn, kf)
		case "depth":
			op.Depth = p.parseExpr(vn, kf)
		case "distance":
			op.Distance = p.parseExpr(vn, kf)
		case "scale":
			op.Scale = p.parseExpr(vn, kf)
		case "material":
			op.Material, _ = p.parseString(vn, kf)
		case "sideMaterial":
			op.SideMaterial, _ = p.parseString(vn, kf)
		case "levels":
			op.Levels = p.parseExpr(vn, kf)
		case "resolution":
			op.Resolution = p.parseExpr(vn, kf)
		case "crease":
			if b, ok := p.parseBool(vn, kf); ok {
				op.Crease = &b
			}
		case "smooth":
			if b, ok := p.parseBool(vn, kf); ok {
				op.Smooth = &b
			}
		case "angle":
			op.Angle = p.parseExpr(vn, kf)
		case "angleDeg":
			op.AngleDeg = p.parseExpr(vn, kf)
		case "neutral":
			op.Neutral = p.parseExpr(vn, kf)
		case "axis":
			if s, ok := p.parseString(vn, kf); ok {
				l := strings.ToLower(strings.TrimSpace(s))
				if !slices.Contains(axisNames, l) {
					p.schemaErr(vn, kf, fmt.Sprintf("invalid axis %q; expected x, y or z", s), "")
				} else {
					op.Axis = l
				}
			}
		case "dir":
			if s, ok := p.parseString(vn, kf); ok {
				l := strings.ToLower(strings.TrimSpace(s))
				if !slices.Contains(axisNames, l) {
					p.schemaErr(vn, kf, fmt.Sprintf("invalid dir %q; expected x, y or z", s), "")
				} else {
					op.Dir = l
				}
			}
		case "factor":
			op.Factor = p.parseExpr(vn, kf)
		case "count":
			op.Count = p.parseExpr(vn, kf)
		case "between":
			if v, ok := p.parseVec2Expr(vn, kf); ok {
				op.Between = &v
			}
		case "fan":
			op.Fan = p.parseExpr(vn, kf)
		case "turnDeg":
			op.TurnDeg = p.parseExpr(vn, kf)
		case "along":
			if s, ok := p.parseString(vn, kf); ok {
				if op.Radial = s == "radius"; !op.Radial && s != "axis" {
					p.schemaErr(vn, kf, fmt.Sprintf("along must be axis or radius, got %q", s), "")
				}
			}
		case "clearance":
			op.Clearance = p.parseExpr(vn, kf)
		case "frame":
			if f, ok := p.parseString(vn, kf); ok {
				switch f {
				case "world":
					op.World = true
				case "local":
					op.localAt = vn
				default:
					p.schemaErr(vn, kf, fmt.Sprintf("frame must be local or world, got %q", f), "")
				}
			}
		case "part", "target":
			if pt, ok := p.parsePart(vn, kf); ok {
				op.Parts = append(op.Parts, pt)
			}
		case "parts", "targets":
			op.Parts = append(op.Parts, p.parseParts(vn, kf)...)
		}
	}

	switch op.Op {
	case "bevel":
		if !op.Width.Set {
			p.schemaErr(n, loaderr.Join(field, "width"), "bevel requires width", "")
		}
	case "shell", "solidify":
		if !op.Thickness.Set {
			p.schemaErr(n, loaderr.Join(field, "thickness"), op.Op+" requires thickness", "")
		}
	case "inset":
		if !op.Amount.Set {
			p.schemaErr(n, loaderr.Join(field, "amount"), "inset requires amount", "")
		}
	case "extrude":
		if !op.Distance.Set {
			p.schemaErr(n, loaderr.Join(field, "distance"), "extrude requires distance", "")
		}
	case "subsurf", "remesh":
		// levels and resolution have defaults
	case "draft":
		if op.Angle.Set == op.AngleDeg.Set {
			p.schemaErr(n, loaderr.Join(field, "angleDeg"), "draft requires one of angle or angleDeg", "")
		}
	case "bend":
		if op.Angle.Set == op.AngleDeg.Set {
			p.schemaErr(n, loaderr.Join(field, "angleDeg"), "bend requires one of angle or angleDeg", "")
		}
	case "twist":
		if op.Angle.Set == op.AngleDeg.Set {
			p.schemaErr(n, loaderr.Join(field, "angleDeg"), "twist requires one of angle or angleDeg", "")
		}
	case "taper":
		if !op.Factor.Set {
			p.schemaErr(n, loaderr.Join(field, "factor"), "taper requires factor", "")
		}
	case "shear":
		if !op.Amount.Set {
			p.schemaErr(n, loaderr.Join(field, "amount"), "shear requires amount", "")
		}
	case "flutes":
		if !op.Count.Set || !op.Depth.Set {
			p.schemaErr(n, field, "flutes requires count and depth", "")
		}
	case "wireframe":
		if !op.Thickness.Set {
			p.schemaErr(n, loaderr.Join(field, "thickness"), "wireframe requires thickness", "")
		}
	case "hull":
		// tools are optional: the part alone is hulled
	case "union", "subtract", "intersect":
		if len(op.Parts) == 0 {
			p.schemaErr(n, loaderr.Join(field, "parts"), op.Op+" requires part: or parts:", "write the tool in place, as in {op: "+op.Op+", part: {primitive: cylinder, radius: 2, height: 9}}")
		}
	case "":
		p.schemaErr(n, loaderr.Join(field, "op"), "op entry requires op: (bevel, shell, solidify, inset, extrude, subsurf, remesh, draft, bend, twist, taper, shear, flutes, wireframe, hull, union, subtract, intersect)", "")
	default:
		p.schemaErr(n, loaderr.Join(field, "op"), fmt.Sprintf("unknown op %q", op.Op), formspec.ValueFix("op", op.Op, cadOpNames, "use "+strings.Join(cadOpNames[:len(cadOpNames)-1], ", ")+" or "+cadOpNames[len(cadOpNames)-1]))
	}
	if op.Clearance.Set && op.Op != "union" && op.Op != "subtract" && op.Op != "intersect" {
		p.schemaErr(n, loaderr.Join(field, "clearance"), "clearance grows the tools of union, subtract or intersect", "")
	}
	if (op.Angle.Set || op.AngleDeg.Set) && op.Op != "draft" && op.Op != "bend" && op.Op != "twist" && op.Op != "flutes" {
		p.schemaErr(n, field, "angle and angleDeg belong to draft, bend, twist or flutes", "")
	}
	if op.Neutral.Set && op.Op != "draft" {
		p.schemaErr(n, loaderr.Join(field, "neutral"), "neutral belongs to draft", "")
	}
	if op.Factor.Set && op.Op != "taper" {
		p.schemaErr(n, loaderr.Join(field, "factor"), "factor belongs to taper", "")
	}
	if op.Axis != "" && op.Op != "bend" && op.Op != "twist" && op.Op != "taper" && op.Op != "shear" && op.Op != "flutes" {
		p.schemaErr(n, loaderr.Join(field, "axis"), "axis belongs to bend, twist, taper, shear or flutes", "")
	}
	if (op.Count.Set || op.Between != nil || op.Fan.Set || op.TurnDeg.Set || op.Radial) && op.Op != "flutes" {
		p.schemaErr(n, field, "count, between, fan, turnDeg and along belong to flutes", "")
	}
	if op.Dir != "" && op.Op != "bend" && op.Op != "shear" {
		p.schemaErr(n, loaderr.Join(field, "dir"), "dir belongs to bend or shear", "")
	}
	return op, true
}

// parseCurve reads a sweep path given as a smooth curve through points (smooth: [...]), an arc (arc: radius), an ellipse (ellipse: [rx, ry]) or a helix (helix: radius).
func (p *yamlParser) parseCurve(n *yaml.Node, field string) CurveSpec {
	c := CurveSpec{Set: true, Plane: "xy", Span: Span{Line: n.Line, Col: n.Column}}
	kinds := 0
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadCurveObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown path key %q", key), "allowed keys: smooth, arc, ellipse, helix, turns, height, center, plane, start, startDeg, angle, angleDeg, segments")
			continue
		}
		if cadCurveObj.Off(key, vn) {
			continue
		}
		switch key {
		case "smooth":
			kinds++
			if vn.Kind != yaml.SequenceNode || len(vn.Content) < 2 {
				p.schemaErr(vn, kf, "smooth needs a sequence of at least two [x, y, z] points", "")
				continue
			}
			for pi, pn := range vn.Content {
				if pt, ok := p.parseVec3Expr(pn, loaderr.Join(kf, pi)); ok {
					c.Smooth = append(c.Smooth, pt)
				}
			}
		case "helix":
			kinds++
			c.Helix = true
			c.Radius = p.parseExpr(vn, kf)
		case "turns":
			c.Turns = p.parseExpr(vn, kf)
		case "height":
			c.Height = p.parseExpr(vn, kf)
		case "arc":
			kinds++
			c.Radius = p.parseExpr(vn, kf)
		case "ellipse":
			kinds++
			c.Ellipse = true
			c.Radii, _ = p.parseVec2Expr(vn, kf)
		case "center":
			c.Center, _ = p.parseVec3Expr(vn, kf)
		case "plane":
			if s, ok := p.parseString(vn, kf); ok {
				if l := strings.ToLower(strings.TrimSpace(s)); slices.Contains(curvePlanes, l) {
					c.Plane = l
				} else {
					p.schemaErr(vn, kf, fmt.Sprintf("plane must be xy, xz or yz, got %q", s), "")
				}
			}
		case "start":
			c.Start = p.parseExpr(vn, kf)
		case "startDeg":
			c.StartDeg = p.parseExpr(vn, kf)
		case "angle":
			c.Angle = p.parseExpr(vn, kf)
		case "angleDeg":
			c.AngleDeg = p.parseExpr(vn, kf)
		case "segments":
			c.Segments = p.parseExpr(vn, kf)
		}
	}
	if kinds != 1 {
		p.schemaErr(n, field, "path mapping needs exactly one of smooth: [[x, y, z], ...], arc: radius, ellipse: [rx, ry] or helix: radius", "")
	}
	if c.Helix != (c.Turns.Set && c.Height.Set) || !c.Helix && (c.Turns.Set || c.Height.Set) {
		p.schemaErr(n, field, "a helix path needs turns and height, and only a helix takes them", "helix: 5, turns: 8, height: 40")
	}
	if len(c.Smooth) > 0 && (c.Center.Set || c.Start.Set || c.StartDeg.Set || c.Angle.Set || c.AngleDeg.Set) || c.Helix && (c.Angle.Set || c.AngleDeg.Set) {
		p.schemaErr(n, field, "center, start and angle place an arc or ellipse; a helix takes center and start, a smooth path none of them", "")
	}
	if c.Start.Set && c.StartDeg.Set {
		p.schemaErr(n, field, "cannot set both start and startDeg", "")
	}
	if c.Angle.Set && c.AngleDeg.Set {
		p.schemaErr(n, field, "cannot set both angle and angleDeg", "")
	}
	return c
}

func (p *yamlParser) parseRegion(n *yaml.Node, field string) RegionSpec {
	reg := RegionSpec{Set: true, Span: Span{Line: n.Line, Col: n.Column}}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "region must be a YAML mapping with min/max or minX/maxX/minY/maxY/minZ/maxZ", "")
		return reg
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadRegionObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown region key %q", key), "allowed keys: min, max, minX, maxX, minY, maxY, minZ, maxZ")
			continue
		}
		if cadRegionObj.Off(key, vn) {
			continue
		}
		switch key {
		case "min":
			reg.Min, _ = p.parseVec3Expr(vn, kf)
		case "max":
			reg.Max, _ = p.parseVec3Expr(vn, kf)
		case "minX":
			reg.MinX = p.parseExpr(vn, kf)
		case "maxX":
			reg.MaxX = p.parseExpr(vn, kf)
		case "minY":
			reg.MinY = p.parseExpr(vn, kf)
		case "maxY":
			reg.MaxY = p.parseExpr(vn, kf)
		case "minZ":
			reg.MinZ = p.parseExpr(vn, kf)
		case "maxZ":
			reg.MaxZ = p.parseExpr(vn, kf)
		}
	}
	return reg
}

func (p *yamlParser) parseEdgeSelector(n *yaml.Node, field string) EdgeSelectorDecl {
	sel := EdgeSelectorDecl{Set: true, Span: Span{Line: n.Line, Col: n.Column}}
	switch n.Kind {
	case yaml.ScalarNode:
		sel.Kind = strings.ToLower(strings.TrimSpace(n.Value))
		if !ValidEdgeSelectorKind(sel.Kind) {
			p.schemaErr(n, field, fmt.Sprintf("unknown edge selector %q", n.Value), "use all, sharp, vertical, horizontal, top_rim, bottom_rim or outer_rim")
		}
	case yaml.SequenceNode:
		for i, elem := range n.Content {
			sel.Union = append(sel.Union, p.parseEdgeSelector(elem, loaderr.Join(field, i)))
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			kn, vn := n.Content[i], n.Content[i+1]
			key := kn.Value
			kf := loaderr.Join(field, key)
			if !cadEdgeSelObj.Has(key) {
				p.schemaErr(kn, kf, fmt.Sprintf("unknown edge selector key %q", key), formspec.UnknownKeyFix(key, cadEdgeSelObj.Keys(), "cad"))
				continue
			}
			if cadEdgeSelObj.Off(key, vn) {
				continue
			}
			switch key {
			case "select", "kind":
				if s, ok := p.parseString(vn, kf); ok {
					sel.Kind = strings.ToLower(strings.TrimSpace(s))
					if !ValidEdgeSelectorKind(sel.Kind) {
						p.schemaErr(vn, kf, fmt.Sprintf("unknown edge selector %q", s), "use all, sharp, vertical, horizontal, top_rim, bottom_rim or outer_rim")
					}
				}
			case "axis":
				if s, ok := p.parseString(vn, kf); ok {
					l := strings.ToLower(strings.TrimSpace(s))
					if !slices.Contains(axisNames, l) {
						p.schemaErr(vn, kf, fmt.Sprintf("invalid axis %q; expected x, y or z", s), "")
					} else {
						sel.Axis = l
					}
				}
			case "minAngleDeg":
				sel.MinAngleDeg = p.parseExpr(vn, kf)
			case "maxAngleDeg":
				sel.MaxAngleDeg = p.parseExpr(vn, kf)
			case "material":
				sel.Material, _ = p.parseString(vn, kf)
			case "tag":
				sel.Tag, _ = p.parseString(vn, kf)
			case "region":
				sel.Region = p.parseRegion(vn, kf)
			case "minX":
				sel.Region.Set = true
				sel.Region.MinX = p.parseExpr(vn, kf)
			case "maxX":
				sel.Region.Set = true
				sel.Region.MaxX = p.parseExpr(vn, kf)
			case "minY":
				sel.Region.Set = true
				sel.Region.MinY = p.parseExpr(vn, kf)
			case "maxY":
				sel.Region.Set = true
				sel.Region.MaxY = p.parseExpr(vn, kf)
			case "minZ":
				sel.Region.Set = true
				sel.Region.MinZ = p.parseExpr(vn, kf)
			case "maxZ":
				sel.Region.Set = true
				sel.Region.MaxZ = p.parseExpr(vn, kf)
			case "invert":
				sel.Invert, _ = p.parseBool(vn, kf)
			}
		}
	default:
		p.schemaErr(n, field, "edge selector must be a string, list of selectors, or mapping", "")
	}
	return sel
}

func (p *yamlParser) parseFaceSelector(n *yaml.Node, field string) FaceSelectorDecl {
	sel := FaceSelectorDecl{Set: true, Span: Span{Line: n.Line, Col: n.Column}}
	switch n.Kind {
	case yaml.ScalarNode:
		sel.Kind = strings.ToLower(strings.TrimSpace(n.Value))
		if !ValidFaceSelectorKind(sel.Kind) {
			p.schemaErr(n, field, fmt.Sprintf("unknown face selector %q", n.Value), "use all, top, bottom, sides, rim, cap, planar, front, back, left, right, inner or outer")
		}
	case yaml.SequenceNode:
		for i, elem := range n.Content {
			sel.Union = append(sel.Union, p.parseFaceSelector(elem, loaderr.Join(field, i)))
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			kn, vn := n.Content[i], n.Content[i+1]
			key := kn.Value
			kf := loaderr.Join(field, key)
			if !cadFaceSelObj.Has(key) {
				p.schemaErr(kn, kf, fmt.Sprintf("unknown face selector key %q", key), formspec.UnknownKeyFix(key, cadFaceSelObj.Keys(), "cad"))
				continue
			}
			if cadFaceSelObj.Off(key, vn) {
				continue
			}
			switch key {
			case "select", "kind":
				if s, ok := p.parseString(vn, kf); ok {
					sel.Kind = strings.ToLower(strings.TrimSpace(s))
					if !ValidFaceSelectorKind(sel.Kind) {
						p.schemaErr(vn, kf, fmt.Sprintf("unknown face selector %q", s), "use all, top, bottom, sides, rim, cap, planar, front, back, left, right, inner or outer")
					}
				}
			case "axis":
				if s, ok := p.parseString(vn, kf); ok {
					sel.Axis = strings.ToLower(strings.TrimSpace(s))
				}
			case "normal":
				sel.Normal, _ = p.parseVec3Expr(vn, kf)
			case "material":
				sel.Material, _ = p.parseString(vn, kf)
			case "tag":
				sel.Tag, _ = p.parseString(vn, kf)
			case "region":
				sel.Region = p.parseRegion(vn, kf)
			case "minX":
				sel.Region.Set = true
				sel.Region.MinX = p.parseExpr(vn, kf)
			case "maxX":
				sel.Region.Set = true
				sel.Region.MaxX = p.parseExpr(vn, kf)
			case "minY":
				sel.Region.Set = true
				sel.Region.MinY = p.parseExpr(vn, kf)
			case "maxY":
				sel.Region.Set = true
				sel.Region.MaxY = p.parseExpr(vn, kf)
			case "minZ":
				sel.Region.Set = true
				sel.Region.MinZ = p.parseExpr(vn, kf)
			case "maxZ":
				sel.Region.Set = true
				sel.Region.MaxZ = p.parseExpr(vn, kf)
			case "invert":
				sel.Invert, _ = p.parseBool(vn, kf)
			}
		}
	default:
		p.schemaErr(n, field, "face selector must be a string, list of selectors, or mapping", "")
	}
	return sel
}

func yamlErrDiag(file string, err error) diag.Diagnostic {
	line := 0
	msg := err.Error()
	// go.yaml.in/yaml/v3 formats syntax errors as "yaml: line N: ...".
	if _, after, ok := strings.Cut(msg, "yaml: line "); ok {
		if numStr, _, ok2 := strings.Cut(after, ":"); ok2 {
			if n, perr := strconv.Atoi(strings.TrimSpace(numStr)); perr == nil {
				line = n
			}
		}
	}
	return diag.Diagnostic{
		Severity: diag.Error,
		Code:     diag.CodeParse,
		Stage:    diag.StageParse,
		File:     file,
		Line:     line,
		Message:  msg,
	}
}

// parseEdges reads an edges entry: true, false, a share of the part's size, or a mapping.
func (p *yamlParser) parseEdges(n *yaml.Node, field string) EdgesDecl {
	e := EdgesDecl{Set: true, Span: Span{Line: n.Line, Col: n.Column}}
	if n.Kind == yaml.ScalarNode {
		if n.Tag == "!!bool" {
			on, _ := p.parseBool(n, field)
			e.Off = !on
		} else {
			e.Share, e.Bare = p.parseExpr(n, field), true
		}
		return e
	}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "expected true, false, a share of the part's size such as 0.02, or a mapping", "")
		return EdgesDecl{}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadEdgesObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown edges key %q", key), "allowed keys: share, width, segments; to choose edges use the part's own bevel op")
			continue
		}
		if cadEdgesObj.Off(key, vn) {
			continue
		}
		switch key {
		case "share":
			e.Share = p.parseExpr(vn, kf)
		case "width":
			e.Width = p.parseExpr(vn, kf)
		case "segments":
			e.Segments = p.parseExpr(vn, kf)
		}
	}
	if e.Share.Set && e.Width.Set {
		p.schemaErr(n, field, "edges takes a share of the part's size or a width, not both", "")
	}
	return e
}

// parseFasten reads a fasten entry: true, false, a kind, or a mapping.
func (p *yamlParser) parseFasten(n *yaml.Node, field string) FastenDecl {
	e := FastenDecl{Set: true, Span: Span{Line: n.Line, Col: n.Column}}
	kind := func(n *yaml.Node, field string) {
		if k, ok := p.parseString(n, field); ok {
			if e.Kind = k; !slices.Contains(JoinKinds, k) {
				p.schemaErr(n, field, fmt.Sprintf("nothing called %q holds parts together", k), "use "+strings.Join(JoinKinds, ", ")+", or fasten: {to: "+k+"} for the part it is fastened to")
			}
		}
	}
	if n.Kind == yaml.ScalarNode {
		if n.Tag == "!!bool" {
			on, _ := p.parseBool(n, field)
			e.Off = !on
		} else {
			kind(n, field)
		}
		return e
	}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "expected true, false, a kind such as screw, or a mapping", "as in fasten: {to: case, with: screw}")
		return FastenDecl{}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		key := kn.Value
		kf := loaderr.Join(field, key)
		if !cadFastenObj.Has(key) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown fasten key %q", key), formspec.UnknownKeyFix(key, cadFastenObj.Keys(), "cad"))
			continue
		}
		if cadFastenObj.Off(key, vn) {
			continue
		}
		switch key {
		case "to":
			if vn.Kind == yaml.SequenceNode {
				e.To = p.stringList(vn, kf)
			} else if s, ok := p.parseString(vn, kf); ok {
				e.To = []string{s}
			}
		case "with":
			kind(vn, kf)
		case "size":
			e.Size = p.parseExpr(vn, kf)
		case "count":
			e.Count = p.parseExpr(vn, kf)
		case "material":
			e.Material, _ = p.parseString(vn, kf)
		case "along":
			if a, ok := p.parseString(vn, kf); ok {
				if e.Along = a; !slices.Contains(coverFaces, a) {
					p.schemaErr(vn, kf, fmt.Sprintf("along takes a face whose edges the heads follow, got %q", a), "use "+strings.Join(coverFaces, ", "))
				}
			}
		case "gap":
			e.Gap = p.parseExpr(vn, kf)
		}
	}
	switch {
	case e.Along != "" && (len(e.To) > 0 || e.Count.Set):
		p.schemaErr(n, loaderr.Join(field, "along"), "a row along an edge has no to and no count", "give gap, how far the heads stand apart")
	case e.Gap.Set && e.Along == "":
		p.schemaErr(n, loaderr.Join(field, "gap"), "gap is the space between the heads of a row along an edge", "give along, such as along: top, or count for the heads on a face")
	case e.Along != "" && (e.Kind == "collar" || e.Kind == "weld"):
		p.schemaErr(n, loaderr.Join(field, "with"), "a "+e.Kind+" goes round a rod, not along an edge", "use nail or rivet")
	}
	return e
}

// parseFinish reads an entry that is true, false, one value or a mapping of o's keys, such as handmade: bare takes the one value and key each of the others. It reports whether the entry is switched off and whether there is one.
func (p *yamlParser) parseFinish(n *yaml.Node, field string, o *formspec.Object, bare func(*yaml.Node, string), key func(key string, n *yaml.Node, field string)) (off, ok bool) {
	if n.Kind == yaml.ScalarNode {
		if n.Tag == "!!bool" {
			on, _ := p.parseBool(n, field)
			return !on, true
		}
		bare(n, field)
		return false, true
	}
	if n.Kind != yaml.MappingNode {
		p.schemaErr(n, field, "expected true, false, a number or a mapping", "")
		return false, false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		kf := loaderr.Join(field, kn.Value)
		if !o.Has(kn.Value) {
			p.schemaErr(kn, kf, fmt.Sprintf("unknown %s key %q", strings.ToLower(o.Name), kn.Value), formspec.UnknownKeyFix(kn.Value, o.Keys(), "cad"))
		} else if !o.Off(kn.Value, vn) {
			key(kn.Value, vn, kf)
		}
	}
	return false, true
}

// parseHand reads a handmade entry: true, false, an amount, or a mapping.
func (p *yamlParser) parseHand(n *yaml.Node, field string) HandDecl {
	e := HandDecl{Span: Span{Line: n.Line, Col: n.Column}}
	e.Off, e.Set = p.parseFinish(n, field, cadHandObj, func(n *yaml.Node, f string) { e.Amount = p.parseExpr(n, f) }, func(key string, n *yaml.Node, f string) {
		switch key {
		case "amount":
			e.Amount = p.parseExpr(n, f)
		case "seed":
			e.Seed, _ = p.parseInt(n, f)
		}
	})
	return e
}

// parseFolds reads a folds entry: true, false, a count, or a mapping.
func (p *yamlParser) parseFolds(n *yaml.Node, field string) FoldsDecl {
	e := FoldsDecl{Span: Span{Line: n.Line, Col: n.Column}}
	e.Off, e.Set = p.parseFinish(n, field, cadFoldsObj, func(n *yaml.Node, f string) { e.Count = p.parseExpr(n, f) }, func(key string, n *yaml.Node, f string) {
		switch key {
		case "count":
			e.Count = p.parseExpr(n, f)
		case "depth":
			e.Depth = p.parseExpr(n, f)
		case "seed":
			e.Seed, _ = p.parseInt(n, f)
		case "along":
			if s, ok := p.parseString(n, f); ok {
				if e.Along = strings.ToLower(s); !slices.Contains([]string{"x", "y", "z"}, e.Along) {
					p.schemaErr(n, f, fmt.Sprintf("folds run along an axis, not %q", s), "use x, y or z, or leave it out for down")
				}
			}
		}
	})
	return e
}

// parseHem reads a hem entry: true, false, a width, or a mapping.
func (p *yamlParser) parseHem(n *yaml.Node, field string) HemDecl {
	e := HemDecl{Span: Span{Line: n.Line, Col: n.Column}}
	e.Off, e.Set = p.parseFinish(n, field, cadHemObj, func(n *yaml.Node, f string) { e.Width = p.parseExpr(n, f) }, func(key string, n *yaml.Node, f string) {
		switch key {
		case "width":
			e.Width = p.parseExpr(n, f)
		case "material":
			e.Material, _ = p.parseString(n, f)
		}
	})
	return e
}
