package dismember

import (
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PreviewOptions configures Preview.
type PreviewOptions struct {
	W, H   int
	Device string
	// Severed are the cuts shown severed, every cut when empty.
	Severed []string
	// Focus frames the stump of this cut up close instead of the whole character.
	Focus string
	// Spread is how far each severed piece is pulled away, as a share of the character's height.
	Spread float64
}

// Preview renders b, as Apply left it, with the cuts severed: each severed piece and its cap pulled away from the body, horizontally away from the body's centre (straight up or down for a piece in line with it, such as the head), the stumps showing where they were cut; pieces not severed stay attached with their caps hidden inside. It moves the pieces' vertices, so call it after exporting b.
func Preview(b *scenemodel.Built, res *Result, opts PreviewOptions) (*image.RGBA, rendercore.DeviceInfo, error) {
	var info rendercore.DeviceInfo
	if opts.W < 1 || opts.H < 1 {
		return nil, info, fmt.Errorf("preview size must be positive, got %dx%d", opts.W, opts.H)
	}
	severed := map[string]bool{}
	for _, name := range opts.Severed {
		if _, ok := res.parent[name]; !ok {
			return nil, info, fmt.Errorf("preview: no cut at %s", name)
		}
		severed[name] = true
	}
	if len(severed) == 0 {
		for _, name := range res.order {
			severed[name] = true
		}
	}
	if opts.Focus != "" {
		if _, ok := res.parent[opts.Focus]; !ok {
			return nil, info, fmt.Errorf("preview: no cut at %s", opts.Focus)
		}
	}
	whole := renderBounds(b)
	if whole.Empty() {
		return nil, info, errors.New("preview: the model has no geometry")
	}
	height := whole.Size().Y
	center := whole.Center()

	// Each region's offset: its own pull when severed, plus the offset of the region it hangs from.
	offset := map[string]math3d.Vec3{}
	var offsetOf func(name string) math3d.Vec3
	offsetOf = func(name string) math3d.Vec3 {
		if name == "body" || name == "" {
			return math3d.Vec3{}
		}
		if o, ok := offset[name]; ok {
			return o
		}
		o := offsetOf(res.parent[name])
		if severed[name] {
			pc := pieceCentre(res.moved[name])
			dir := pc.Sub(center)
			dir.Y = 0
			if dir.Len() < 0.02*height {
				dir = math3d.Vec3{Y: 1}
				if pc.Y < center.Y {
					dir.Y = -1
				}
			}
			o = o.Add(dir.Norm().Scale(float32(opts.Spread) * height))
		}
		offset[name] = o
		return o
	}
	for _, name := range res.order {
		offsetOf(name)
	}
	// Hidden caps of pieces still attached stay where they are, inside the closed surface.
	for region, ds := range res.moved {
		o := offsetOf(region)
		if o.LenSq() == 0 {
			continue
		}
		for _, d := range ds {
			for pi := range d.Parts {
				ps := d.Parts[pi].Mesh.Positions
				for v := range ps {
					ps[v] = ps[v].Add(o)
				}
			}
		}
	}
	for name, ds := range res.stumps {
		if severed[name] {
			continue
		}
		for _, d := range ds {
			if d.Node != nil {
				d.Node.SetVisible(false)
			}
		}
	}
	for _, c := range res.Manifest.Cuts {
		if !severed[c.Joint] {
			for _, d := range res.moved[c.Joint] {
				if d.Node != nil && d.Node.Name == c.Cap {
					d.Node.SetVisible(false)
				}
			}
		}
	}

	// A close-up looks at the stump from where its piece was, so the piece and those hanging from it leave the frame.
	if opts.Focus != "" {
		for region, ds := range res.moved {
			if region != opts.Focus && !res.hangsFrom(region, opts.Focus) {
				continue
			}
			for _, d := range ds {
				if d.Node != nil && !slices.ContainsFunc(res.stumps[opts.Focus], func(s *scenemodel.Drawable) bool { return s == d }) {
					d.Node.SetVisible(false)
				}
			}
		}
	}

	aspect := float32(opts.W) / float32(opts.H)
	bounds := renderBounds(b)
	dir := math3d.Vec3{X: 0.42, Y: 0.22, Z: 0.88}.Norm()
	margin := float32(1.1)
	if opts.Focus != "" {
		sb := math3d.AABBEmpty()
		for _, d := range res.stumps[opts.Focus] {
			for _, p := range d.Parts {
				for _, pos := range p.Mesh.Positions {
					sb = sb.ExpandPoint(pos.Add(offsetOf(res.parent[opts.Focus])))
				}
			}
		}
		if !sb.Empty() {
			c, r := sb.Center(), max(sb.Size().X, sb.Size().Y, sb.Size().Z)*0.75
			bounds = math3d.AABB{Min: c.Sub(math3d.Vec3{X: r, Y: r, Z: r}), Max: c.Add(math3d.Vec3{X: r, Y: r, Z: r})}
			if n, ok := res.normals[opts.Focus]; ok {
				dir = n.Add(math3d.Vec3{Y: 0.25, Z: 0.35}).Norm()
			}
			margin = 1
		}
	}
	cam := scenecore6.PerspectiveFramingCamera(bounds, dir, math3d.Vec3{Y: 1}, 35, aspect, margin)
	restore := scenecore7.ApplyStudioLightingWith(b, scenecore3.StudioOptions{})
	defer restore()
	sess, err := renderanime.NewSession(b, rendercore.Options{W: opts.W, H: opts.H, MSAA: 4, Device: opts.Device})
	if err != nil {
		return nil, info, err
	}
	defer sess.Close()
	img, _, err := sess.Frame(cam)
	return img, sess.DeviceInfo(), err
}

// renderBounds is the rest-pose bounds of b's visible geometry.
func renderBounds(b *scenemodel.Built) math3d.AABB {
	box := math3d.AABBEmpty()
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !d.Node.EffectiveVisible() {
			continue
		}
		var jm []math3d.Mat4
		for pi := range d.Parts {
			for _, p := range scenecore6.PartWorldPositions(d, pi, &jm) {
				box = box.ExpandPoint(p)
			}
		}
	}
	return box
}

func pieceCentre(ds []*scenemodel.Drawable) math3d.Vec3 {
	var sum math3d.Vec3
	n := 0
	for _, d := range ds {
		for _, p := range d.Parts {
			for _, pos := range p.Mesh.Positions {
				sum = sum.Add(pos)
				n++
			}
		}
	}
	if n == 0 {
		return sum
	}
	return sum.Scale(1 / float32(n))
}

// hangsFrom reports whether the cut at name hangs from the cut at root, directly or not.
func (r *Result) hangsFrom(name, root string) bool {
	for p := r.parent[name]; p != ""; p = r.parent[p] {
		if p == root {
			return true
		}
	}
	return false
}
