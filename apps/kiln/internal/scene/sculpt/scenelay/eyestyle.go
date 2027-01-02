package scenelay

// EyeSpec is the eye key of an eye: what it changes of its style. Sizes are times the style's own.
type EyeSpec struct {
	// White, Line and Pupil are the sRGB #rrggbb colours of the white, the lid line and the pupil; the primitive's color is the iris's.
	White string `yaml:"white"`
	Line  string `yaml:"line"`
	Pupil string `yaml:"pupil"`
	// IrisSize, PupilSize and LineWidth scale the iris, the pupil and the lid line.
	IrisSize  *float64 `yaml:"irisSize"`
	PupilSize *float64 `yaml:"pupilSize"`
	LineWidth *float64 `yaml:"lineWidth"`
	// Highlights is how many highlights there are: 0, 1 or 2.
	Highlights *int `yaml:"highlights"`
	// Aspect is the eye's width over its height, and Bulge how far a lens stands out, in half-heights.
	Aspect *float64 `yaml:"aspect"`
	Bulge  *float64 `yaml:"bulge"`
	// Look moves the iris, in half-heights: to the viewer's right in both eyes, and up. Tilt lifts the eye's outer corner, in radians.
	Look [2]float64 `yaml:"look"`
	Tilt float64    `yaml:"tilt"`
	// Blink is whether the eye closes and looks about in the morph targets kiln sculpt gives every model with eyes, which it does when absent.
	Blink *bool `yaml:"blink"`
}

// Blinks reports whether an eye with the key o, nil for none, closes and looks about.
func (o *EyeSpec) Blinks() bool { return o == nil || o.Blink == nil || *o.Blink }

// EyeStyle is a drawing to start from and its colours, sRGB #rrggbb.
type EyeStyle struct {
	Art                      EyeArt
	Color, White, Line, Dark string
	// Bulge is how far a lens of the style stands out, in half-heights.
	Bulge float64
}

// EyeStyleNames are the styles in the order the spec lists them.
var EyeStyleNames = []string{"cartoon", "anime", "natural", "slit", "button"}

// EyeStyles are the styles by name.
var EyeStyles = map[string]EyeStyle{
	"cartoon": {Color: "#8a4a22", White: "#fffaf0", Line: "#1e0f0c", Bulge: .34, Art: EyeArt{
		Aspect: .84, Up: 1, Top: .13, Bottom: .055, Iris: .72, Tall: 1, IrisX: -.05, IrisY: -.07, Pupil: .50, Shine: 1, Lights: 2, Shade: .45}},
	// A drawn anime eye has lashes past its outline; a lens of one has a lid line instead.
	"anime": {Color: "#3f9a58", White: "#fdfbff", Line: "#2b1714", Bulge: .20, Art: EyeArt{
		Aspect: .98, Up: .78, Square: .22, Lash: 1, Iris: .66, Tall: 1.26, IrisX: -.06, IrisY: -.06, Pupil: .46, Shine: 1, Lights: 2, Shade: .5}},
	"natural": {Color: "#5f86a0", White: "#f1ebe4", Line: "#33201a", Bulge: .30, Art: EyeArt{
		Aspect: 2.05, Almond: .75, Up: 1, Top: .17, Bottom: .05, Iris: 1.08, Tall: 1, IrisX: -.04, IrisY: .10, Pupil: .40, Fibres: true, Shine: .8, Lights: 2, Shade: .6}},
	"slit": {Color: "#eab325", White: "#fffaf0", Line: "#17100c", Bulge: .38, Art: EyeArt{
		Aspect: 1.12, Almond: .45, Up: 1, Top: .15, Bottom: .09, Iris: 1.5, Tall: 1, Pupil: .17, Slit: true, Fill: FillAll, Fibres: true, Shine: .85, Lights: 2, Shade: .35}},
	"button": {Color: "#1d1411", White: "#fffaf0", Line: "#1e0f0c", Bulge: .62, Art: EyeArt{
		Aspect: .9, Up: 1, Iris: 3, Tall: 1, IrisX: -.05, IrisY: -.07, Pupil: .5, Fill: FillBead, Shine: 1, Lights: 2}},
}

// Lidded is the style's drawing for a lens, whose outline its lashes cannot leave.
func (s EyeStyle) Lidded() EyeArt {
	a := s.Art
	if a.Lash > 0 {
		a.Lash, a.Top, a.Bottom = 0, .17, .03
	}
	return a
}
