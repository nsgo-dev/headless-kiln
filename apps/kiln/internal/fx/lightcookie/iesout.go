package lightcookie

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// What texies can write.
const (
	OutProfile = "profile"
	OutLatLong = "latlong"
	OutSpot    = "spot"
	OutCube    = "cube"
	OutPreview = "preview"
)

// IESOutputs lists every output kind in the order they are written.
var IESOutputs = []string{OutProfile, OutLatLong, OutSpot, OutCube, OutPreview}

// Spot cookie cone limits: a perspective projection cannot reach 90 degrees.
const (
	MinSpotAngle = 1.0
	MaxSpotAngle = 85.0
)

// IESOptions configures WriteIES.
type IESOptions struct {
	OutDir  string
	Name    string
	Outputs []string
	// ProfileWidth is the width of the 1D profile.
	ProfileWidth int
	// LatLongWidth and LatLongHeight size the 2D profile.
	LatLongWidth, LatLongHeight int
	SpotSize                    int
	// SpotAngle is the spot cookie's half angle in degrees; 0 takes the cutoff angle, kept within 5..80.
	SpotAngle float64
	// SpotRoll is the horizontal angle in degrees the spot cookie's right edge points along; SpotCookieRoll gives the one a scene spot light projects with.
	SpotRoll float64
	Border   int
	CubeSize int
	Layout   string
	// PreviewWidth and PreviewHeight size the preview image.
	PreviewWidth, PreviewHeight int
	// Linear writes the cookies' transmittance as is rather than sRGB-encoded; the profiles are always linear.
	Linear bool
}

// IESOutput is one texture written from a profile.
type IESOutput struct {
	Kind       string   `json:"kind"`
	Files      []string `json:"files"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	ColorSpace string   `json:"colorSpace"`
	Layout     string   `json:"layout,omitempty"`
}

// EngineNote says how one engine takes the profile.
type EngineNote struct {
	Engine string `json:"engine"`
	Note   string `json:"note"`
}

// IESReport describes a parsed profile and what was written from it.
type IESReport struct {
	Input           string            `json:"input"`
	Format          string            `json:"format"`
	Keywords        map[string]string `json:"keywords"`
	Tilt            string            `json:"tilt"`
	PhotometricType string            `json:"photometricType"`
	Symmetry        string            `json:"symmetry"`
	Lamps           int               `json:"lamps"`
	LumensPerLamp   float64           `json:"lumensPerLamp"`
	Multiplier      float64           `json:"multiplier"`
	VerticalAngles  int               `json:"verticalAngles"`
	HorizontalAngle int               `json:"horizontalAngles"`
	Units           string            `json:"units"`
	Width           float64           `json:"width"`
	Length          float64           `json:"length"`
	Height          float64           `json:"height"`
	InputWatts      float64           `json:"inputWatts"`
	Analysis
	SpotAngle float64 `json:"spotAngle,omitempty"`
	// SpotRoll is the horizontal angle at the spot cookie's right edge, when it was turned to a scene spot light's frame.
	SpotRoll float64      `json:"spotRoll,omitempty"`
	Outputs  []IESOutput  `json:"outputs"`
	Engines  []EngineNote `json:"engines"`
}

// ParseOutputs checks a comma-separated list of output kinds; "all" or empty means every kind.
func ParseOutputs(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "all") {
		return slices.Clone(IESOutputs), nil
	}
	var out []string
	for _, f := range strings.Split(raw, ",") {
		f = strings.ToLower(strings.TrimSpace(f))
		if !slices.Contains(IESOutputs, f) {
			return nil, fmt.Errorf("unknown output %q (want %s or all)", f, strings.Join(IESOutputs, ", "))
		}
		if !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out, nil
}

// IESFile is the path WriteIES writes the output kind to: <outDir>/<name>_<kind>.png.
func IESFile(outDir, name, kind string) string {
	return filepath.Join(outDir, name+"_"+kind+".png")
}

// WriteIES reads the IES file at path and writes the textures opts asks for into opts.OutDir as <name>_<kind>.png.
func WriteIES(path string, opts IESOptions) (IESReport, error) {
	f, err := os.Open(path)
	if err != nil {
		return IESReport{}, err
	}
	p, err := ParseIES(f)
	f.Close()
	if err != nil {
		return IESReport{}, fmt.Errorf("%s: %w", path, err)
	}
	a, err := p.Analyze()
	if err != nil {
		return IESReport{}, fmt.Errorf("%s: %w", path, err)
	}
	rep := IESReport{
		Input: path, Format: p.Format, Keywords: p.Keywords, Tilt: p.Tilt, PhotometricType: "C", Symmetry: p.Symmetry,
		Lamps: p.Lamps, LumensPerLamp: p.LumensPerLamp, Multiplier: p.Multiplier,
		VerticalAngles: len(p.Vertical), HorizontalAngle: len(p.Horizontal), Units: "feet",
		Width: p.Width, Length: p.Length, Height: p.Height, InputWatts: p.InputWatts, Analysis: roundAnalysis(a),
		Outputs: []IESOutput{},
	}
	if p.UnitsType == 2 {
		rep.Units = "metres"
	}
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return IESReport{}, err
	}
	file := func(kind string) string { return IESFile(opts.OutDir, opts.Name, kind) }
	peak := a.PeakCandela
	spotAngle := opts.SpotAngle
	if spotAngle == 0 {
		spotAngle = math.Round(math.Max(5, math.Min(80, a.CutoffAngle)))
	}
	for _, kind := range opts.Outputs {
		out := IESOutput{Kind: kind, ColorSpace: "linear"}
		switch kind {
		case OutProfile:
			out.Width, out.Height = opts.ProfileWidth, 1
			if err := writePNG(file(kind), Gray16(opts.ProfileWidth, 1, p.Profile1D(opts.ProfileWidth, peak))); err != nil {
				return IESReport{}, err
			}
			out.Files = []string{file(kind)}
		case OutLatLong:
			out.Width, out.Height = opts.LatLongWidth, opts.LatLongHeight
			if err := writePNG(file(kind), Gray16(opts.LatLongWidth, opts.LatLongHeight, p.LatLong(opts.LatLongWidth, opts.LatLongHeight, peak))); err != nil {
				return IESReport{}, err
			}
			out.Files = []string{file(kind)}
		case OutSpot:
			rep.SpotAngle, rep.SpotRoll = spotAngle, opts.SpotRoll
			out.Width, out.Height, out.ColorSpace = opts.SpotSize, opts.SpotSize, colorSpace(opts.Linear)
			if err := writePNG(file(kind), p.SpotCookie(opts.SpotSize, opts.Border, spotAngle, opts.SpotRoll, peak, opts.Linear)); err != nil {
				return IESReport{}, err
			}
			out.Files = []string{file(kind)}
		case OutCube:
			out.ColorSpace, out.Layout = colorSpace(opts.Linear), opts.Layout
			dst := file(kind)
			if opts.Layout == "faces" {
				dst = opts.OutDir
			}
			out.Files, out.Width, out.Height, err = WriteFaces(p.CubeCookie(opts.CubeSize, peak, opts.Linear), dst, opts.Layout, opts.Name+"_cube")
			if err != nil {
				return IESReport{}, err
			}
		case OutPreview:
			out.Width, out.Height, out.ColorSpace = opts.PreviewWidth, opts.PreviewHeight, "srgb"
			if err := writePNG(file(kind), p.Preview(opts.PreviewWidth, opts.PreviewHeight, a.CutoffAngle)); err != nil {
				return IESReport{}, err
			}
			out.Files = []string{file(kind)}
		}
		rep.Outputs = append(rep.Outputs, out)
	}
	rep.Engines = engineNotes(rep)
	return rep, nil
}

func roundAnalysis(a Analysis) Analysis {
	r := func(v float64) float64 { return math.Round(v*1000) / 1000 }
	a.PeakCandela, a.Lumens, a.RatedLumens = r(a.PeakCandela), r(a.Lumens), r(a.RatedLumens)
	a.Efficiency, a.BeamAngle, a.FieldAngle, a.CutoffAngle = r(a.Efficiency), r(a.BeamAngle), r(a.FieldAngle), r(a.CutoffAngle)
	return a
}

func engineNotes(rep IESReport) []EngineNote {
	spot := "the spot cookie"
	if rep.SpotAngle > 0 {
		spot = fmt.Sprintf("the spot cookie (half angle %g degrees)", rep.SpotAngle)
	}
	return []EngineNote{
		{Engine: "unreal", Note: "Import the .ies file itself; Unreal builds its own IES texture from it. Assign it as the light's IES Texture and keep Use IES Brightness, or set the light's intensity to peakCandela candelas."},
		{Engine: "unity-hdrp", Note: "HDRP imports the .ies file itself as an IES profile with its cookies; use the textures here only for a custom light setup."},
		{Engine: "unity-urp", Note: fmt.Sprintf("URP lights take cookies, not IES: put %s on a Spot Light whose Spot Angle is twice that half angle, or the cube cookie (imported as a Cubemap) on a Point Light, and set Intensity to peakCandela candelas. Both cookies treat nadir as the light's forward axis or -Y.", spot)},
		{Engine: "godot", Note: fmt.Sprintf("Godot reads no IES files: put %s on a SpotLight3D's light_projector with spot_angle set to that half angle, and scale light_energy from peakCandela.", spot)},
		{Engine: "kiln", Note: fmt.Sprintf("A Kiln or NSGo Game scene spot light takes %s as its projector, with the outer cone at that half angle; texies -scene and -light set both and turn the cookie to the light's frame (horizontal angle 0 along its local +X), which NSGo Game does not do from the light's rotation. NSGo Game point lights take no projector.", spot)},
		{Engine: "shader", Note: "The profile and latlong textures are linear candela / peakCandela: sample the profile at vertical angle / 180 or the latlong at (horizontal / 360, vertical / 180), nadir at v = 0, and multiply by peakCandela."},
	}
}
