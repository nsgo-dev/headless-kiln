package clitexpack

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	viewNamesHelp  = "front, back, right, left, top, bottom, iso, isometric or dimetric"
	viewCameraHelp = "'orbit=az,el[,dist] look=x,y,z[,radius] on=part zoom=N fov=degrees'"
)

// tileView is one tile of kiln views: a named view, or a camera of its own.
type tileView struct {
	// name is the view's preset, empty for a camera.
	name string
	// az and el are the camera's bearing in degrees and dist its distance in metres, 0 to fit what it looks at.
	az, el, dist float32
	// look is the point it aims at, nil for the middle of what it frames, radius how far around it to show, 0 to leave that to dist, on the node or material it frames instead of the whole, and zoom how much closer than a fit it stands.
	look   *math3d.Vec3
	radius float32
	on     string
	zoom   float32
	fov    float32
	// at is how far through the clip, from 0 to 1, the tile shows it.
	at float64
}

// pose moves the model to the tile's moment of clip, if there is one.
func (v tileView) pose(clip *animimport.Clip) {
	if clip != nil && v.at >= 0 {
		clip.Pose(time.Duration(v.at * float64(clip.Length())))
	}
}

// atMoments is each view of list at n moments spread over a clip. The last one stands before the end, which a loop shares with its start.
func atMoments(list []string, views map[string]tileView, n int) ([]string, map[string]tileView) {
	labels, out := make([]string, 0, len(list)*n), make(map[string]tileView, len(list)*n)
	for _, label := range list {
		for i := range n {
			v := views[label]
			v.at = float64(i) / float64(n)
			at := fmt.Sprintf("%s-%d%%", label, i*100/n)
			labels, out[at] = append(labels, at), v
		}
	}
	return labels, out
}

// clipBounds is what TargetBounds gives for in's model, or over all the moments that the views of list show of its clip, so that a row keeps one camera.
func clipBounds(in *climesh.RenderInputs, target string, list []string, views map[string]tileView) (math3d.AABB, bool, error) {
	var box math3d.AABB
	have := false
	for _, label := range list {
		v := views[label]
		if v.at < 0 && have {
			break
		}
		v.pose(in.Clip)
		b, ok, err := scenecore8.TargetBounds(in.Sc.Built, target)
		if err != nil {
			return box, false, err
		}
		if ok && have {
			box = box.Union(b)
		} else if ok {
			box, have = b, true
		}
	}
	return box, have, nil
}

// viewsRows draws one sheet of several models, or several clips, each drawn as kiln views draws it alone with the same flags, one below the other.
func viewsRows(a *cliassemble2.App, fs *flag.FlagSet, asJSON bool, paths, clips []string, out, dir string) error {
	if out == "" {
		out = filepath.Join("out", clicore.SceneBase(paths[0])+"-views.png")
	}
	tmp, err := os.MkdirTemp("", "kiln-views-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	doc := ViewsRowsResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "views"}}
	var tiles []*image.RGBA
	var labels []string
	names := map[string]bool{}
	cols := 0
	for pi, path := range paths {
		for ci, clip := range clips {
			name := clicore.SceneBase(path)
			tileDir := filepath.Join(tmp, fmt.Sprintf("%d-%d", pi, ci))
			var stdout bytes.Buffer
			sub := flag.NewFlagSet("kiln views", flag.ContinueOnError)
			sub.SetOutput(io.Discard)
			exec := defineViews(&cliassemble2.App{Stdin: a.Stdin, Stdout: &stdout, Stderr: a.Stderr, ProbeBakeOpts: a.ProbeBakeOpts}, sub)
			args := []string{"-json", "-o", filepath.Join(tileDir, "sheet.png"), "-tiles-dir", tileDir}
			if clip = strings.TrimSpace(clip); clip != "" {
				args = append(args, "-clip", clip)
				if len(paths) == 1 {
					name = clip
				} else if len(clips) > 1 {
					name += " " + clip
				}
			} else if len(clips) > 1 {
				return clicore.Usagef("-clip has an empty name between its commas")
			}
			// Two versions of a model often share a file name.
			name = unusedName(name, func(s string) bool { return names[s] })
			names[name] = true
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "param" {
					// The flag repeats, and its text joins the values.
					for _, p := range strings.Split(f.Value.String(), ",") {
						args = append(args, "-param="+p)
					}
				} else if f.Name != "json" && f.Name != "o" && f.Name != "tiles-dir" && f.Name != "clip" && f.Name != "cols" {
					args = append(args, "-"+f.Name+"="+f.Value.String())
				}
			})
			if err := sub.Parse(args); err != nil {
				return err
			}
			runErr := exec([]string{path})
			var row ViewsResult
			if err := json.Unmarshal(stdout.Bytes(), &row); err != nil {
				return runErr
			}
			doc.Diagnostics = append(doc.Diagnostics, row.Diagnostics...)
			if runErr != nil {
				doc.Error = row.Error
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			cols = max(cols, len(row.Views))
			for i := range row.Views {
				v := &row.Views[i]
				img, err := readTile(v.File)
				if err != nil {
					return err
				}
				tiles = append(tiles, img)
				labels = append(labels, strings.ToUpper(name+" "+v.View))
				if v.File = ""; dir != "" {
					if err := os.MkdirAll(dir, 0o755); err != nil {
						return err
					}
					v.File = filepath.Join(dir, clicore.SanitizeFilePart(name+"-"+v.View)+".png")
					if err := mediaexr.WritePNG(v.File, img); err != nil {
						return err
					}
				}
			}
			row.File, row.PixelSHA256, row.JSONResult = "", "", clicore.JSONResult{}
			doc.Rows = append(doc.Rows, ViewsRow{Name: name, Scene: path, Clip: clip, Views: row.Views})
		}
	}
	sheet := mediacore.LabeledSheet(tiles, labels, cols)
	if err := climesh.WritePNGFile(out, sheet); err != nil {
		return err
	}
	doc.File = out
	if !asJSON {
		fmt.Fprintln(a.Stdout, out)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

// ViewsRowsResult is what kiln views -json writes about a sheet of several models or clips.
type ViewsRowsResult struct {
	clicore.JSONResult
	File string     `json:"file,omitempty"`
	Rows []ViewsRow `json:"rows,omitempty"`
}

// ViewsRow is one model or clip of the sheet.
type ViewsRow struct {
	Name  string           `json:"name"`
	Scene string           `json:"scene"`
	Clip  string           `json:"clip,omitempty"`
	Views []viewTileResult `json:"views"`
}

func readTile(path string) (*image.RGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out, nil
}

// parseTileViews reads -views, named views and cameras between commas, into their labels in order, which the tiles, their -tiles-dir files and -json call them by, and what each shows. The commas inside a camera's own numbers are no separators, since no view's name starts with a number.
func parseTileViews(s string) ([]string, map[string]tileView, error) {
	var items []string
	for _, piece := range strings.Split(s, ",") {
		word, _, _ := strings.Cut(strings.TrimSpace(piece), " ")
		if _, err := strconv.ParseFloat(word, 64); err == nil && len(items) > 0 {
			items[len(items)-1] += "," + strings.TrimSpace(piece)
			continue
		}
		items = append(items, strings.TrimSpace(piece))
	}
	var list []string
	views := map[string]tileView{}
	for _, item := range items {
		label, v, err := parseTileView(item)
		if err != nil {
			return nil, nil, err
		}
		label = unusedName(label, func(s string) bool { _, ok := views[s]; return ok })
		list, views[label] = append(list, label), v
	}
	return list, views, nil
}

// unusedName is name, numbered when it is taken.
func unusedName(name string, taken func(string) bool) string {
	out := name
	for n := 2; taken(out); n++ {
		out = fmt.Sprintf("%s-%d", name, n)
	}
	return out
}

// parseTileView reads one view of -views and gives it a label.
func parseTileView(item string) (string, tileView, error) {
	if name := strings.ToLower(item); scenecore6.ValidView(name) {
		return name, tileView{name: name, at: -1}, nil
	}
	v := tileView{az: 32, el: 22, zoom: 1, fov: 40, at: -1}
	if !strings.Contains(item, "=") {
		return "", v, clicore.Usagef("-views: unknown view %q (want %s, or a camera such as %s)", item, viewNamesHelp, viewCameraHelp)
	}
	last := ""
	for _, field := range strings.Fields(item) {
		key, value, ok := strings.Cut(field, "=")
		if !ok && last == "on" {
			// A name may have spaces.
			v.on += " " + field
			continue
		}
		last = strings.ToLower(key)
		if last == "on" && isPlace(value) {
			last = "look"
		}
		var err error
		switch last {
		case "orbit":
			v.az, v.el, v.dist, err = climesh.ParseOrbit(value)
		case "look", "at":
			// A place may bring how far around it to show, as -at of kiln review takes it, and at= may name a part.
			if _, e := strconv.ParseFloat(strings.Split(value, ",")[0], 64); e != nil && last == "at" && value != "" {
				v.on, last = value, "on"
				break
			}
			if i := strings.LastIndex(value, ","); strings.Count(value, ",") == 3 {
				if v.radius, err = positiveField("the radius of "+key, value[i+1:]); err != nil {
					break
				}
				value = value[:i]
			}
			var p math3d.Vec3
			p, err = climesh.ParseVec3Flag(key, value)
			v.look = &p
		case "on":
			if v.on = value; value == "" {
				err = clicore.Usagef("on needs the name of a node or material")
			}
		case "zoom":
			v.zoom, err = positiveField(key, value)
		case "fov":
			if v.fov, err = positiveField(key, value); err == nil && v.fov >= 170 {
				err = clicore.Usagef("fov must be under 170 degrees, got %q", value)
			}
		default:
			err = clicore.Usagef("unknown field %q (want %s)", field, viewCameraHelp)
		}
		if err != nil {
			return "", v, clicore.Usagef("-views %q: %v", item, err)
		}
	}
	if v.radius > 0 && v.dist <= 0 {
		v.dist = v.radius / float32(math.Sin(float64(math3d.DegToRad(v.fov))/2))
	}
	switch {
	case v.on != "":
		return v.on, v, nil
	case v.look != nil:
		return "close", v, nil
	}
	return fmt.Sprintf("%g,%g", v.az, v.el), v, nil
}

// isPlace reports whether s is a place x,y,z or x,y,z,radius and no name.
func isPlace(s string) bool {
	fields := strings.Split(s, ",")
	for _, f := range fields {
		if _, err := strconv.ParseFloat(strings.TrimSpace(f), 64); err != nil {
			return false
		}
	}
	return len(fields) == 3 || len(fields) == 4
}

func positiveField(key, value string) (float32, error) {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || !(n > 0) || math.IsInf(n, 0) {
		return 0, clicore.Usagef("%s must be a positive number, got %q", key, value)
	}
	return float32(n), nil
}

// camera is where v looks at b from, whose drawn part, objectID or all of it, has bounds.
func (v tileView) camera(b *scenemodel.Built, objectID string, bounds math3d.AABB, aspect float32) (*scene3d.Camera, error) {
	if v.name != "" {
		return scenecore8.FittedViewCamera(b, objectID, bounds, v.name, aspect)
	}
	if v.on != "" {
		var err error
		if bounds, err = namedBounds(b, v.on); err != nil {
			return nil, err
		}
	}
	cam := scenecore7.OrbitCamera(bounds, v.az, v.el, v.dist, v.fov, aspect)
	if v.dist <= 0 {
		if v.on == "" {
			cam = scenecore8.FitCameraOn(b, objectID, bounds, cam, aspect)
		} else {
			cam = scenecore6.FitCamera(cam, aspect, scenecore8.FitMargin, func(fn func(math3d.Vec3)) {
				for _, c := range scenecore4.BoxCorners(bounds) {
					fn(c)
				}
			})
		}
	}
	if v.look == nil && v.zoom == 1 {
		return cam, nil
	}
	// Aiming keeps the bearing: the camera slides over to look at the point from the same side.
	back := cam.Forward().Scale(-1)
	at := bounds.Center()
	dist := cam.Pos.Sub(at).Dot(back)
	if v.look != nil {
		at = *v.look
	}
	dist /= v.zoom
	out := *cam
	out.Pos = at.Add(back.Scale(dist))
	out.Projection.Near = scenecore4.NearPlane(dist)
	return &out, nil
}

// namedBounds bounds what is drawn at the nodes or with the materials called name, ignoring case.
func namedBounds(b *scenemodel.Built, name string) (math3d.AABB, error) {
	var box math3d.AABB
	have := false
	var names []string
	seen := map[string]bool{}
	note := func(n string) bool {
		if n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
		return n != "" && strings.EqualFold(n, name)
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.LODLevel() > 0 || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		whole := note(d.Object)
		if note(d.Node.Name) {
			whole = true
		}
		var jm []math3d.Mat4
		for pi := range d.Parts {
			if !note(d.Parts[pi].SourceMaterialName()) && !whole {
				continue
			}
			for _, p := range scenecore6.PartWorldPositions(d, pi, &jm) {
				if !have {
					box, have = math3d.AABB{Min: p, Max: p}, true
				} else {
					box = box.ExpandPoint(p)
				}
			}
		}
	}
	if !have {
		if len(names) > 12 {
			names = append(names[:12], "...")
		}
		return box, clicore.Usagef("-views: the model has no node or material called %q; it has %s", name, strings.Join(names, ", "))
	}
	return box, nil
}
