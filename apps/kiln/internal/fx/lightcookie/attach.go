package lightcookie

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"
)

// IESInnerConeMargin is how many degrees inside the outer cone AttachProjector puts a spot light's inner cone when it fits the cone to an IES cookie, so the cone's own smooth falloff clips only the cookie's rim instead of dimming the whole profile a second time.
const IESInnerConeMargin = 1.0

// Attachment is what AttachProjector set on a scene's spot or point light.
type Attachment struct {
	Scene string `json:"scene"`
	Light string `json:"light"`
	// Projector is the cookie's slash-separated path from the asset root, as the scene stores it.
	Projector string `json:"projector"`
	// OuterCone and InnerCone are the cone half angles in degrees, set only when the cone was fitted to the cookie.
	OuterCone *float64 `json:"outerCone,omitempty"`
	InnerCone *float64 `json:"innerCone,omitempty"`
}

// AttachOptions configures AttachProjector.
type AttachOptions struct {
	// Scene is the scene file to edit in place.
	Scene string
	// Light is the id of the spot light object, or of the point light object with Point.
	Light string
	// Cookie is the sRGB cookie file the light projects; it must lie under the asset root.
	Cookie string
	// Point gives Cookie, a cubemap in one image (a strip, or a horizontal or vertical cross), to a point light, which NSGo Game turns with the light's rotation; without it Cookie is a 2D cookie for a spot light.
	Point bool
	// AssetRoot is the directory the scene's asset paths start from; empty means the scene's directory, as kiln render resolves them.
	AssetRoot string
	// HalfAngle, when positive, is the cookie's half angle in degrees: the light's outerCone is set to it and its innerCone IESInnerConeMargin inside it, since an IES cookie is drawn for exactly that cone.
	HalfAngle float64
}

// AttachProjector sets the projector of the spot light opts.Light in opts.Scene, or with opts.Point of the point light, to opts.Cookie and, when opts.HalfAngle is positive, fits the spot light's cone to the cookie. The scene is rewritten through a temporary file and renamed into place only after the edited document parses and carries the projector, so a failed edit leaves the file untouched. Any other kind of light is refused.
func AttachProjector(opts AttachOptions) (Attachment, error) {
	if opts.Light == "" {
		return Attachment{}, errors.New("lightcookie: no light id to attach the cookie to")
	}
	if math.IsNaN(opts.HalfAngle) || opts.HalfAngle < 0 || opts.HalfAngle > MaxSpotAngle {
		return Attachment{}, fmt.Errorf("lightcookie: cookie half angle must be in 0..%g, got %v", MaxSpotAngle, opts.HalfAngle)
	}
	if opts.Point && opts.HalfAngle > 0 {
		return Attachment{}, errors.New("lightcookie: a point light has no cone to fit to the cookie")
	}
	projector, err := projectorPath(opts.Scene, opts.AssetRoot, opts.Cookie)
	if err != nil {
		return Attachment{}, err
	}
	data, _, err := readLight(opts.Scene, opts.Light, opts.Point)
	if err != nil {
		return Attachment{}, err
	}

	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return Attachment{}, err
	}
	obj := findObjectNode(&root, opts.Light)
	if obj == nil {
		return Attachment{}, fmt.Errorf("%s: object %q is not written in this file, so it cannot be edited here", opts.Scene, opts.Light)
	}
	lightNode := mappingValue(obj, "light")
	if lightNode == nil || lightNode.Kind != yaml.MappingNode || lightNode.Anchor != "" || obj.Anchor != "" {
		return Attachment{}, fmt.Errorf("%s: cannot edit the shared or indirect light %q", opts.Scene, opts.Light)
	}
	att := Attachment{Scene: opts.Scene, Light: opts.Light, Projector: projector}
	if err := setScalar(lightNode, "projector", "!!str", projector); err != nil {
		return Attachment{}, fmt.Errorf("%s: %q: %w", opts.Scene, opts.Light, err)
	}
	if opts.HalfAngle > 0 {
		outer := opts.HalfAngle
		inner := math.Max(0, outer-IESInnerConeMargin)
		for _, f := range []struct {
			key string
			v   float64
		}{{"outerCone", outer}, {"innerCone", inner}} {
			if err := setScalar(lightNode, f.key, "", strconv.FormatFloat(f.v, 'g', -1, 32)); err != nil {
				return Attachment{}, fmt.Errorf("%s: %q: %w", opts.Scene, opts.Light, err)
			}
		}
		att.OuterCone, att.InnerCone = &outer, &inner
	}

	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&root); err != nil {
		return Attachment{}, err
	}
	if err := enc.Close(); err != nil {
		return Attachment{}, err
	}
	edited, err := sceneformat.ParseWith(out.Bytes(), sceneformat.ParseOptions{File: opts.Scene})
	if err != nil {
		return Attachment{}, fmt.Errorf("%s: the edited scene does not parse: %w", opts.Scene, err)
	}
	if o, _, ok := findObject(edited, opts.Light); !ok || o.Light == nil || o.Light.Projector != projector {
		return Attachment{}, fmt.Errorf("%s: the edited scene lost %q's projector", opts.Scene, opts.Light)
	}
	if err := writeFileAtomic(opts.Scene, out.Bytes()); err != nil {
		return Attachment{}, err
	}
	return att, nil
}

// CheckAttach checks, before the cookie is written, that AttachProjector can give opts.Cookie to the light opts.Light in opts.Scene: the light exists and is a spot light, or a point light with opts.Point, and the cookie lies under the asset root. A command calls it first so a refused attach leaves no texture behind.
func CheckAttach(opts AttachOptions) error {
	if _, err := projectorPath(opts.Scene, opts.AssetRoot, opts.Cookie); err != nil {
		return err
	}
	_, _, err := readLight(opts.Scene, opts.Light, opts.Point)
	return err
}

// LightKind returns the kind of the light id in scene, such as spot or point, so a command can pick the cookie it takes.
func LightKind(scene, id string) (string, error) {
	doc, err := parseScene(scene)
	if err != nil {
		return "", err
	}
	light, _, ok := findObject(doc, id)
	switch {
	case !ok:
		return "", fmt.Errorf("%s: no object %q", scene, id)
	case light.Light == nil:
		return "", fmt.Errorf("%s: object %q is not a light", scene, id)
	}
	return string(light.Light.Kind), nil
}

// projectorPath returns cookie's slash-separated path from the asset root (the scene's directory when root is empty), which must contain it.
func projectorPath(scene, root, cookie string) (string, error) {
	if root == "" {
		root = filepath.Dir(scene)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absCookie, err := filepath.Abs(cookie)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, absCookie)
	if err != nil {
		return "", fmt.Errorf("cookie %s must lie under the asset root %s: %w", cookie, root, err)
	}
	p := filepath.ToSlash(rel)
	if !fs.ValidPath(p) || p == "." {
		return "", fmt.Errorf("cookie %s must lie under the asset root %s, which the scene loads its files from", cookie, root)
	}
	return p, nil
}

// SpotCookieRoll returns the horizontal angle, in degrees, a spot cookie's right edge must point along for the spot light id in scene to throw its IES profile the way the light's own frame orients it: nadir along the light's local -Z, horizontal angle 0 along its local +X and 90 along its local +Y, so a light pitched straight down puts 0 on world +X and 90 on world -Z as IESDirection does.
//
// Since nsgo-dev/nsgo-game#4450 NSGo Game turns a projector with the light's own frame, its up the light's local +Y, so the roll is 0 for every light and the cookie turns with the light.
func SpotCookieRoll(scene, id string) (float64, error) {
	_, world, err := readLight(scene, id, false)
	if err != nil {
		return 0, err
	}
	return projectorRoll(world.Rot), nil
}

// projectorRoll returns the angle in degrees, about the light's axis from its local +X toward its local +Y, of the right edge of the cookie NSGo Game projects from a light of world rotation rot; it follows spotCookieViewProjParams and math3d.LookAt in nsgo-game's pkg/render3d, with the up scenemodel's lightNodeUp gives them.
func projectorRoll(rot math3d.Quat) float64 {
	rot = rot.Norm()
	dir := rot.RotateVec3(math3d.Vec3Forward())
	if dir.LenSq() <= 1e-12 {
		return 0
	}
	dir = dir.Norm()
	up := rot.RotateVec3(math3d.Vec3Up())
	if up.LenSq() <= 1e-12 {
		up = math3d.Vec3Up()
	}
	right := dir.Cross(up)
	lx, ly := rot.RotateVec3(math3d.Vec3{X: 1}), rot.RotateVec3(math3d.Vec3{Y: 1})
	dot := func(a, b math3d.Vec3) float64 {
		return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
	}
	roll := math.Atan2(dot(right, ly), dot(right, lx)) * 180 / math.Pi
	// Round away float32 noise so a light gets exactly 0, not -0.00002.
	roll = math.Round(roll*1e4) / 1e4
	if roll <= -180 {
		roll += 360
	}
	return roll
}

// readLight reads scene and returns its bytes and the world transform of the light id: a spot light, or a point light when point is set, refusing any other object.
func readLight(scene, id string, point bool) ([]byte, math3d.Transform, error) {
	if id == "" {
		return nil, math3d.Transform{}, errors.New("lightcookie: no light id to attach the cookie to")
	}
	data, err := os.ReadFile(scene)
	if err != nil {
		return nil, math3d.Transform{}, err
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: scene})
	if err != nil {
		return nil, math3d.Transform{}, err
	}
	want, cookie := sceneformat.LightSpot, "a 2D cookie"
	if point {
		want, cookie = sceneformat.LightPoint, "a cubemap cookie"
	}
	light, world, ok := findObject(doc, id)
	switch {
	case !ok:
		return nil, math3d.Transform{}, fmt.Errorf("%s: no object %q", scene, id)
	case light.Light == nil:
		return nil, math3d.Transform{}, fmt.Errorf("%s: object %q is not a light", scene, id)
	case light.Light.Kind != want:
		return nil, math3d.Transform{}, fmt.Errorf("%s: %q is a %s light; %s goes on a %s light", scene, id, light.Light.Kind, cookie, want)
	}
	return data, world, nil
}

// parseScene reads and parses the scene file at path.
func parseScene(path string) (*sceneformat.SceneDoc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return sceneformat.ParseWith(data, sceneformat.ParseOptions{File: path})
}

// findObject returns the first object of doc, depth first in document order, whose id is id, with its world transform in 3D.
func findObject(doc *sceneformat.SceneDoc, id string) (*sceneformat.ObjectDoc, math3d.Transform, bool) {
	var find func(objs []sceneformat.ObjectDoc, parent math3d.Transform) (*sceneformat.ObjectDoc, math3d.Transform)
	find = func(objs []sceneformat.ObjectDoc, parent math3d.Transform) (*sceneformat.ObjectDoc, math3d.Transform) {
		for i := range objs {
			w := parent.Mul(sceneformat.ObjectLocalTransform3D(&objs[i]))
			if objs[i].ID == id {
				return &objs[i], w
			}
			if o, ow := find(objs[i].Children, w); o != nil {
				return o, ow
			}
		}
		return nil, math3d.Transform{}
	}
	for li := range doc.Layers {
		if o, w := find(doc.Layers[li].Objects, math3d.TransformIdentity()); o != nil {
			return o, w, true
		}
	}
	return nil, math3d.Transform{}, false
}

// findObjectNode returns the mapping node of the first object, depth first in document order, whose id is id, among the objects and their children of the document root's layers.
func findObjectNode(root *yaml.Node, id string) *yaml.Node {
	if root == nil || len(root.Content) == 0 {
		return nil
	}
	var find func(seq *yaml.Node) *yaml.Node
	find = func(seq *yaml.Node) *yaml.Node {
		if seq == nil || seq.Kind != yaml.SequenceNode {
			return nil
		}
		for _, o := range seq.Content {
			if o.Kind != yaml.MappingNode {
				continue
			}
			if v := mappingValue(o, "id"); v != nil && v.Kind == yaml.ScalarNode && v.Value == id {
				return o
			}
			if n := find(mappingValue(o, "children")); n != nil {
				return n
			}
		}
		return nil
	}
	layers := mappingValue(root.Content[0], "layers")
	if layers == nil || layers.Kind != yaml.SequenceNode {
		return nil
	}
	for _, l := range layers.Content {
		if l.Kind != yaml.MappingNode {
			continue
		}
		if n := find(mappingValue(l, "objects")); n != nil {
			return n
		}
	}
	return nil
}

func mappingValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// setScalar sets key in the mapping m to a plain scalar, adding the key when m lacks it; an empty tag lets YAML resolve the value, as for numbers.
func setScalar(m *yaml.Node, key, tag, value string) error {
	v := mappingValue(m, key)
	if v == nil {
		v = &yaml.Node{Kind: yaml.ScalarNode}
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
	}
	if v.Kind != yaml.ScalarNode || v.Anchor != "" {
		return fmt.Errorf("cannot edit the shared or non-scalar %s", key)
	}
	v.Tag, v.Style, v.Value = tag, 0, value
	return nil
}

// writeFileAtomic replaces path with data through a temporary file in the same directory, keeping path's permissions.
func writeFileAtomic(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, mode)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
