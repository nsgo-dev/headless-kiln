package clitexpack

import (
	"bytes"
	"flag"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecamsolve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// refSensorWidth is the sensor width, in millimetres, the reported focal length is measured on: a full-frame 35 mm camera's, as Blender's and fSpy's defaults are.
const refSensorWidth = 36

// RefPerspectiveResult is kiln reference -perspective's report.
type RefPerspectiveResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	// Scene is the scene file holding each solved view's camera.
	Scene string `json:"scene,omitempty"`
	// Overlay is the -overlay image, when asked for.
	Overlay string               `json:"overlay,omitempty"`
	GOARCH  string               `json:"goarch"`
	Views   []RefPerspectiveView `json:"views"`
}

// RefPerspectiveView is one solved perspective view.
type RefPerspectiveView struct {
	// Index is the view's index in the reference file's views.
	Index  int    `json:"index"`
	Image  string `json:"image"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Method is "vanishing" for lines or "points" for correspondences.
	Method string    `json:"method"`
	Camera RefCamera `json:"camera"`
	// Vanishing is each axis's vanishing point, in pixels, for lines.
	Vanishing map[string][2]float64 `json:"vanishing,omitempty"`
	// Scaled is false when no known length set the camera's distance, which then puts the origin 10 m away.
	Scaled bool `json:"scaled"`
	// PrincipalSolved is true when three axes' vanishing points gave the principal point.
	PrincipalSolved bool `json:"principalSolved"`
	// RMS and Max are the residuals' root mean square and largest, in pixels.
	RMS       float64                  `json:"rms"`
	Max       float64                  `json:"max"`
	Residuals []scenecamsolve.Residual `json:"residuals"`
}

// RefCamera is a solved camera: where it stands and how it turns, as a scene object's position and rotX, rotY, rotZ (and as a quaternion x, y, z, w), and its lens: the vertical and horizontal fields of view in degrees, the focal length in pixels and in millimetres on a 36 mm wide sensor of the image's aspect, the principal point in pixels and the lens shift that puts it there.
type RefCamera struct {
	Position       [3]float64 `json:"position"`
	Rotation       [3]float64 `json:"rotation"`
	Quaternion     [4]float64 `json:"quaternion"`
	FOV            float64    `json:"fov"`
	FOVX           float64    `json:"fovX"`
	FocalPixels    float64    `json:"focalPixels"`
	FocalLength    float64    `json:"focalLength"`
	SensorWidth    float64    `json:"sensorWidth"`
	SensorHeight   float64    `json:"sensorHeight"`
	Aspect         float64    `json:"aspect"`
	PrincipalPoint [2]float64 `json:"principalPoint"`
	ShiftX         float64    `json:"shiftX"`
	ShiftY         float64    `json:"shiftY"`
}

// refPerspectiveFlags is what kiln reference -perspective reads from flags for an image.
type refPerspectiveFlags struct {
	lines     rectList
	points    rectList
	principal string
	origin    string
	scale     string
	scene     string
	overlay   string
}

func (f *refPerspectiveFlags) register(fs *flag.FlagSet) {
	fs.Var(&f.lines, "lines", "with -perspective on an image, segments along a world axis as `AXIS=X1,Y1,X2,Y2[,X1,Y1,X2,Y2...]` in pixels, each drawn towards the axis's positive end; repeatable, two or more segments along each of two or three axes")
	fs.Var(&f.points, "point", "with -perspective on an image, a correspondence `X,Y=PX,PY,PZ`: the pixel that shows a model point in metres; repeatable, at least 6 not all on one plane, instead of -lines")
	fs.StringVar(&f.principal, "principal", "", "with -perspective, the principal point `X,Y` in pixels; default solved from three axes' lines, else the image's centre")
	fs.StringVar(&f.origin, "origin", "", "with -perspective and -lines, the pixel `X,Y` the world origin appears at; default the principal point")
	fs.StringVar(&f.scale, "scale", "", "with -perspective and -lines, a known length `AXIS=X1,Y1,X2,Y2,METRES` between two pixels on that axis's line through the origin; without it the camera stands 10 m from the origin")
	fs.StringVar(&f.scene, "scene", "", "with -perspective, the scene `file` the solved cameras are written to (default <reference name>.camera.yaml beside the reference)")
	fs.StringVar(&f.overlay, "overlay", "", "with -perspective on an image, also write the image to this PNG `file` with the solved camera's ground grid and x, y, z axes drawn over it, and the measurements in yellow, to check the solve by eye")
}

// any reports whether a measurement flag is set.
func (f *refPerspectiveFlags) any() bool {
	return len(f.lines) > 0 || len(f.points) > 0 || f.principal != "" || f.origin != "" || f.scale != ""
}

// parseNums reads n comma-separated numbers, or any positive multiple of n when multiple is set.
func parseNums(s string, n int, multiple bool) ([]float64, bool) {
	var out []float64
	for f := range strings.SplitSeq(s, ",") {
		v, err := strconv.ParseFloat(strings.TrimSpace(f), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, false
		}
		out = append(out, v)
	}
	if multiple {
		return out, len(out) > 0 && len(out)%n == 0
	}
	return out, len(out) == n
}

// solve reads the flags as a view's measurements.
func (f *refPerspectiveFlags) solve() (*scenecore5.ReferenceSolve, error) {
	s := &scenecore5.ReferenceSolve{}
	if len(f.lines) > 0 {
		s.Lines = &scenecore5.ReferenceLines{}
	}
	for _, l := range f.lines {
		axis, spec, ok := strings.Cut(l, "=")
		nums, numsOK := parseNums(spec, 4, true)
		axis = strings.ToLower(strings.TrimSpace(axis))
		if !ok || !numsOK || (axis != "x" && axis != "y" && axis != "z") {
			return nil, clicore.Usagef("-lines %s is not AXIS=X1,Y1,X2,Y2[,...] with AXIS x, y or z and four numbers per segment", l)
		}
		dst := map[string]*[][]float64{"x": &s.Lines.X, "y": &s.Lines.Y, "z": &s.Lines.Z}[axis]
		for k := 0; k < len(nums); k += 4 {
			*dst = append(*dst, nums[k:k+4])
		}
	}
	for _, p := range f.points {
		px, pt, ok := strings.Cut(p, "=")
		a, okA := parseNums(px, 2, false)
		b, okB := parseNums(pt, 3, false)
		if !ok || !okA || !okB {
			return nil, clicore.Usagef("-point %s is not X,Y=PX,PY,PZ", p)
		}
		s.Points = append(s.Points, scenecore5.ReferenceMatch{Pixel: a, Point: b})
	}
	if s.Lines != nil && len(s.Points) > 0 {
		return nil, clicore.Usagef("give either -lines or -point, not both")
	}
	if s.Lines == nil && len(s.Points) == 0 {
		return nil, clicore.Usagef("-perspective on an image needs -lines along two or three axes, or at least %d -point correspondences", scenecamsolve.MinPoints)
	}
	pair := func(name, v string) ([]float64, error) {
		if v == "" {
			return nil, nil
		}
		nums, ok := parseNums(v, 2, false)
		if !ok {
			return nil, clicore.Usagef("-%s %s is not X,Y", name, v)
		}
		return nums, nil
	}
	var err error
	if s.PrincipalPoint, err = pair("principal", f.principal); err != nil {
		return nil, err
	}
	if s.Origin, err = pair("origin", f.origin); err != nil {
		return nil, err
	}
	if f.scale != "" {
		axis, spec, ok := strings.Cut(f.scale, "=")
		nums, numsOK := parseNums(spec, 5, false)
		axis = strings.ToLower(strings.TrimSpace(axis))
		if !ok || !numsOK || (axis != "x" && axis != "y" && axis != "z") || !(nums[4] > 0) {
			return nil, clicore.Usagef("-scale %s is not AXIS=X1,Y1,X2,Y2,METRES with AXIS x, y or z and a positive length", f.scale)
		}
		s.Scale = &scenecore5.ReferenceScale{Axis: axis, From: nums[0:2], To: nums[2:4], Length: nums[4]}
	}
	if len(s.Points) > 0 && (s.Origin != nil || s.Scale != nil) {
		return nil, clicore.Usagef("-origin and -scale go with -lines; correspondences place and scale the camera themselves")
	}
	return s, nil
}

// solveReferenceView solves the camera of a w x h perspective view from its measurements, which ParseReference has checked for shape.
func solveReferenceView(s *scenecore5.ReferenceSolve, w, h int) (scenecamsolve.Solution, error) {
	pair := func(v []float64) *[2]float64 {
		if len(v) != 2 {
			return nil
		}
		return &[2]float64{v[0], v[1]}
	}
	if len(s.Points) > 0 {
		in := scenecamsolve.PointsInput{Width: w, Height: h, Principal: pair(s.PrincipalPoint)}
		for _, p := range s.Points {
			in.Pixels = append(in.Pixels, [2]float64{p.Pixel[0], p.Pixel[1]})
			in.Points = append(in.Points, [3]float64{p.Point[0], p.Point[1], p.Point[2]})
		}
		return scenecamsolve.SolvePoints(in)
	}
	in := scenecamsolve.VanishingInput{Width: w, Height: h, Principal: pair(s.PrincipalPoint), Origin: pair(s.Origin)}
	if s.Lines != nil {
		for a, segs := range [3][][]float64{s.Lines.X, s.Lines.Y, s.Lines.Z} {
			for _, sg := range segs {
				in.Lines[a] = append(in.Lines[a], scenecamsolve.Segment{sg[0], sg[1], sg[2], sg[3]})
			}
		}
	}
	if sc := s.Scale; sc != nil {
		in.Scale = &scenecamsolve.ScaleRef{Axis: int(sc.Axis[0] - 'x'), From: [2]float64{sc.From[0], sc.From[1]}, To: [2]float64{sc.To[0], sc.To[1]}, Length: sc.Length}
	}
	return scenecamsolve.SolveVanishing(in)
}

// r6 rounds v to 6 decimals, without a negative zero.
func r6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

// refCameraOf is the report and the reference-file camera of a solved w x h view, rounded to 6 decimals.
func refCameraOf(sol scenecamsolve.Solution, w, h int) (RefCamera, scenecore5.ReferenceCamera) {
	c := sol.Camera
	aspect := float64(w) / float64(h)
	m := max(aspect, 1)
	rot := c.Euler()
	q := c.Quat()
	rc := RefCamera{
		Position:     [3]float64{r6(c.Position[0]), r6(c.Position[1]), r6(c.Position[2])},
		Rotation:     [3]float64{r6(rot[0]), r6(rot[1]), r6(rot[2])},
		Quaternion:   [4]float64{r6(q[0]), r6(q[1]), r6(q[2]), r6(q[3])},
		FOV:          r6(c.FOV(h)),
		FOVX:         r6(2 * math.Atan(float64(w)/(2*c.Focal)) * 180 / math.Pi),
		FocalPixels:  r6(c.Focal),
		FocalLength:  r6(c.Focal * refSensorWidth / float64(w)),
		SensorWidth:  refSensorWidth,
		SensorHeight: r6(refSensorWidth / aspect),
		Aspect:       r6(aspect),
		// As scenecore6.PerspectiveReferenceCamera sets them.
		PrincipalPoint: [2]float64{r6(c.Principal[0]), r6(c.Principal[1])},
		ShiftX:         r6((float64(w)/2 - c.Principal[0]) * aspect / (m * float64(w))),
		ShiftY:         r6((c.Principal[1] - float64(h)/2) / (m * float64(h))),
	}
	spec := scenecore5.ReferenceCamera{
		Position: rc.Position[:], Rotation: rc.Rotation[:], FOV: rc.FOV,
	}
	if math.Abs(c.Principal[0]-float64(w)/2) > 1e-6 || math.Abs(c.Principal[1]-float64(h)/2) > 1e-6 {
		spec.PrincipalPoint = rc.PrincipalPoint[:]
	}
	return rc, spec
}

func fnum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func fnums(vs []float64) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = fnum(v)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// cameraYAML is the camera key's mapping, indented by indent.
func cameraYAML(c scenecore5.ReferenceCamera, indent string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%scamera:\n%s  position: %s\n%s  rotation: %s\n%s  fov: %s\n", indent, indent, fnums(c.Position), indent, fnums(c.Rotation), indent, fnum(c.FOV))
	if c.PrincipalPoint != nil {
		fmt.Fprintf(&b, "%s  principalPoint: %s\n", indent, fnums(c.PrincipalPoint))
	}
	return b.String()
}

// solveYAML is the solve key's mapping, indented by indent.
func solveYAML(s *scenecore5.ReferenceSolve, indent string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%ssolve:\n", indent)
	if l := s.Lines; l != nil {
		fmt.Fprintf(&b, "%s  lines:\n", indent)
		for _, ax := range []struct {
			name string
			segs [][]float64
		}{{"x", l.X}, {"y", l.Y}, {"z", l.Z}} {
			if len(ax.segs) == 0 {
				continue
			}
			parts := make([]string, len(ax.segs))
			for i, sg := range ax.segs {
				parts[i] = fnums(sg)
			}
			fmt.Fprintf(&b, "%s    %s: [%s]\n", indent, ax.name, strings.Join(parts, ", "))
		}
	}
	if len(s.Points) > 0 {
		fmt.Fprintf(&b, "%s  points:\n", indent)
		for _, p := range s.Points {
			fmt.Fprintf(&b, "%s    - {pixel: %s, point: %s}\n", indent, fnums(p.Pixel), fnums(p.Point))
		}
	}
	if s.PrincipalPoint != nil {
		fmt.Fprintf(&b, "%s  principalPoint: %s\n", indent, fnums(s.PrincipalPoint))
	}
	if s.Origin != nil {
		fmt.Fprintf(&b, "%s  origin: %s\n", indent, fnums(s.Origin))
	}
	if sc := s.Scale; sc != nil {
		fmt.Fprintf(&b, "%s  scale: {axis: %s, from: %s, to: %s, length: %s}\n", indent, sc.Axis, fnums(sc.From), fnums(sc.To), fnum(sc.Length))
	}
	return b.String()
}

// cameraSceneYAML is an NSGo Game scene holding one camera object per solved view, the first current, each rendering its view when the scene is rendered at the view's size.
func cameraSceneYAML(refName string, views []RefPerspectiveView) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Written by kiln reference -perspective from %s. Render at each camera's image size to match its view.\nversion: 4\nname: %s reference cameras\nlayers:\n  - name: cameras\n    objects:\n", refName, strings.TrimSuffix(refName, ".reference.yaml"))
	for k, v := range views {
		id := "reference_camera"
		if len(views) > 1 {
			id = fmt.Sprintf("reference_camera_%d", v.Index)
		}
		c := v.Camera
		fmt.Fprintf(&b, "      # views[%d], %s, %dx%d\n      - id: %s\n        x: %s\n        \"y\": %s\n        posZ: %s\n        rotX: %s\n        rotY: %s\n        rotZ: %s\n        camera:\n          fov: %s\n", v.Index, v.Image, v.Width, v.Height, id, fnum(c.Position[0]), fnum(c.Position[1]), fnum(c.Position[2]), fnum(c.Rotation[0]), fnum(c.Rotation[1]), fnum(c.Rotation[2]), fnum(c.FOV))
		if c.ShiftX != 0 || c.ShiftY != 0 {
			fmt.Fprintf(&b, "          shiftX: %s\n          shiftY: %s\n", fnum(c.ShiftX), fnum(c.ShiftY))
		}
		if k == 0 {
			b.WriteString("          current: true\n")
		}
	}
	return b.String()
}

// refPerspectiveView1 is the report of one solved view, its index and its rectangle's size set.
func refPerspectiveView1(index int, image string, w, h int, sol scenecamsolve.Solution) (RefPerspectiveView, scenecore5.ReferenceCamera) {
	rc, spec := refCameraOf(sol, w, h)
	v := RefPerspectiveView{Index: index, Image: image, Width: w, Height: h, Method: sol.Method, Camera: rc, Scaled: sol.Scaled, PrincipalSolved: sol.PrincipalSolved, RMS: r6(sol.RMS), Max: r6(sol.Max), Residuals: sol.Residuals}
	for a, vp := range sol.Vanishing {
		if vp != nil {
			if v.Vanishing == nil {
				v.Vanishing = map[string][2]float64{}
			}
			v.Vanishing[scenecamsolve.AxisName(a)] = [2]float64{r6(vp[0]), r6(vp[1])}
		}
	}
	for i := range v.Residuals {
		v.Residuals[i].Pixels = r6(v.Residuals[i].Pixels)
	}
	return v, spec
}

// runReferencePerspective is kiln reference -perspective: it solves the camera of an image from flags, or of every perspective view of a reference file from its solve measurements, writes it into the reference and as a scene camera, and reports the residuals.
func runReferencePerspective(a *cliassemble2.App, inPath, out string, pf *refPerspectiveFlags, mode mediacore.KeyMode, key *color.RGBA, tol int, asJSON bool) error {
	lower := strings.ToLower(inPath)
	fromRef := strings.HasSuffix(lower, ".reference.yaml") || strings.HasSuffix(lower, ".reference.yml")
	if fromRef && (pf.any() || pf.overlay != "") {
		return clicore.Usagef("-lines, -point, -principal, -origin, -scale and -overlay are for an image; a reference file's perspective views give theirs under solve")
	}
	if out == "" {
		out = inPath
		if !fromRef {
			stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
			out = filepath.Join("out", stem+".reference.yaml")
		}
	}
	if !strings.HasSuffix(strings.ToLower(out), ".reference.yaml") {
		return clicore.Usagef("-o %q must end in .reference.yaml so kiln compare and kiln fit read it as a reference", out)
	}
	if fromRef && filepath.Clean(filepath.Dir(out)) != filepath.Clean(filepath.Dir(inPath)) {
		return clicore.Usagef("-o %q must be in the directory of %s, since its image paths are relative to it", out, inPath)
	}
	scenePath := pf.scene
	if scenePath == "" {
		scenePath = strings.TrimSuffix(out, ".reference.yaml") + ".camera.yaml"
	}
	doc := RefPerspectiveResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "reference"},
		Input:      inPath,
		GOARCH:     runtime.GOARCH,
		Views:      []RefPerspectiveView{},
	}
	var text []byte
	if fromRef {
		data, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}
		refDoc, ds := sceneparams.ParseReference(inPath, data)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if refDoc == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		cams := map[int]scenecore5.ReferenceCamera{}
		for i, v := range refDoc.Views {
			if v.View != scenecore3.ReferencePerspective || v.Solve == nil {
				continue
			}
			field := loaderr.Path("views", i, "solve")
			path := v.Image
			if !filepath.IsAbs(path) {
				path = filepath.Join(filepath.Dir(inPath), filepath.FromSlash(path))
			}
			img, err := clibakemaps.ReadImage(path)
			if err != nil {
				doc.Diagnostics = append(doc.Diagnostics, scenecore3.ReferenceDiagnostic(inPath, data, loaderr.Path("views", i, "image"), "point image at a PNG or JPEG file, relative to the reference file", "cannot read the perspective view's image: %v", err))
				continue
			}
			w, h := img.Bounds().Dx(), img.Bounds().Dy()
			if len(v.Rect) == 4 {
				w, h = v.Rect[2], v.Rect[3]
			}
			sol, err := solveReferenceView(v.Solve, w, h)
			if err != nil {
				doc.Diagnostics = append(doc.Diagnostics, scenecore3.ReferenceDiagnostic(inPath, data, field, "check the measurements: segments drawn along the model's axes towards their positive ends, or points spread in depth", "cannot solve the perspective camera: %v", err))
				continue
			}
			rv, spec := refPerspectiveView1(i, v.Image, w, h, sol)
			doc.Views = append(doc.Views, rv)
			cams[i] = spec
		}
		if diag.HasErrors(doc.Diagnostics) {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if len(cams) == 0 {
			return clicore.Usagef("%s has no perspective view with solve measurements; add one with view: perspective and solve: {lines: ...} or {points: ...}", inPath)
		}
		if text, err = setReferenceCameras(data, cams); err != nil {
			return err
		}
	} else {
		solve, err := pf.solve()
		if err != nil {
			return err
		}
		img, err := clibakemaps.ReadImage(inPath)
		if err != nil {
			return err
		}
		b := img.Bounds()
		if b.Dx() > scenecore3.ReferenceMaxSide || b.Dy() > scenecore3.ReferenceMaxSide {
			return clicore.Usagef("%s is %dx%d, more than %d px a side; downscale it, and its measurements with it", inPath, b.Dx(), b.Dy(), scenecore3.ReferenceMaxSide)
		}
		sol, err := solveReferenceView(solve, b.Dx(), b.Dy())
		if err != nil {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeReferenceInvalid, Stage: diag.StageCompare, File: inPath, Field: "perspective",
				Message: fmt.Sprintf("cannot solve the perspective camera: %v", err),
				Fix:     "check the measurements: segments drawn along the model's axes towards their positive ends, or points spread in depth"})
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		mask, _ := mediacore.KeyMask(img, b, mode, key, tol)
		mediacore.DropSmallParts(mask, refSheetMinPart)
		dir := filepath.Dir(out)
		stem := strings.TrimSuffix(filepath.Base(out), ".reference.yaml")
		name, colorName := stem+"-perspective.png", stem+"-perspective-color.png"
		if err := climesh.WritePNGFile(filepath.Join(dir, name), maskImage(mask)); err != nil {
			return err
		}
		if err := climesh.WritePNGFile(filepath.Join(dir, colorName), colorCrop(img, b, mask)); err != nil {
			return err
		}
		if pf.overlay != "" {
			if err := climesh.WritePNGFile(pf.overlay, solveOverlay(img, sol.Camera, solve)); err != nil {
				return err
			}
			doc.Overlay = pf.overlay
		}
		rv, spec := refPerspectiveView1(0, name, b.Dx(), b.Dy(), sol)
		doc.Views = append(doc.Views, rv)
		var y strings.Builder
		fmt.Fprintf(&y, "# Written by kiln reference -perspective from %s: %s, %.3g px rms.\nversion: 1\nviews:\n  - view: perspective\n    image: %s\n    color: %s\n", filepath.Base(inPath), sol.Method, sol.RMS, name, colorName)
		y.WriteString(solveYAML(solve, "    "))
		y.WriteString(cameraYAML(spec, "    "))
		text = []byte(y.String())
	}
	// What kiln compare will read back must parse.
	if _, ds := sceneparams.ParseReference(out, text); diag.HasErrors(ds) {
		return fmt.Errorf("the reference written would not parse: %v", ds)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(out, text); err != nil {
		return err
	}
	if err := writeFileAtomic(scenePath, []byte(cameraSceneYAML(filepath.Base(out), doc.Views))); err != nil {
		return err
	}
	doc.Output, doc.Scene = out, scenePath
	if !asJSON {
		fmt.Fprintln(a.Stdout, out)
		fmt.Fprintln(a.Stdout, scenePath)
		for _, v := range doc.Views {
			c := v.Camera
			scaled := ""
			if !v.Scaled {
				scaled = ", unscaled"
			}
			fmt.Fprintf(a.Stdout, "views[%d]: %s, fov %.2f°, %.1f mm on 36 mm, position [%.3f, %.3f, %.3f], %.3g px rms, %.3g px max%s\n", v.Index, v.Method, c.FOV, c.FocalLength, c.Position[0], c.Position[1], c.Position[2], v.RMS, v.Max, scaled)
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

// writeFileAtomic writes data to a temporary file beside path and renames it into place.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := atomicfile.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(f.Name())
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		os.Remove(f.Name())
		return err
	}
	return nil
}

// setReferenceCameras is the reference file data with the camera key of each view in cams set to its camera, its comments and the rest of its text kept as yaml.v3 re-encodes them.
func setReferenceCameras(data []byte, cams map[int]scenecore5.ReferenceCamera) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the reference file is not a mapping")
	}
	views := mappingValue(root.Content[0], "views")
	if views == nil || views.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("the reference file has no views list")
	}
	for i, c := range cams {
		if i >= len(views.Content) || views.Content[i].Kind != yaml.MappingNode {
			return nil, fmt.Errorf("views[%d] is not a mapping", i)
		}
		var cam yaml.Node
		if err := yaml.Unmarshal([]byte(cameraYAML(c, "")), &cam); err != nil {
			return nil, err
		}
		key, val := cam.Content[0].Content[0], cam.Content[0].Content[1]
		view := views.Content[i]
		if old := mappingValue(view, "camera"); old != nil {
			*old = *val
		} else {
			view.Content = append(view.Content, key, val)
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// mappingValue is the value node of key in mapping m, or nil.
func mappingValue(m *yaml.Node, key string) *yaml.Node {
	for k := 0; k+1 < len(m.Content); k += 2 {
		if m.Content[k].Value == key {
			return m.Content[k+1]
		}
	}
	return nil
}
