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

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"
)

// IESInnerConeMargin is how many degrees inside the outer cone AttachProjector puts a spot light's inner cone when it fits the cone to an IES cookie, so the cone's own smooth falloff clips only the cookie's rim instead of dimming the whole profile a second time.
const IESInnerConeMargin = 1.0

// Attachment is what AttachProjector set on a scene's spot light.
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
	// Light is the id of the spot light object.
	Light string
	// Cookie is the sRGB cookie file the light projects; it must lie under the asset root.
	Cookie string
	// AssetRoot is the directory the scene's asset paths start from; empty means the scene's directory, as kiln render resolves them.
	AssetRoot string
	// HalfAngle, when positive, is the cookie's half angle in degrees: the light's outerCone is set to it and its innerCone IESInnerConeMargin inside it, since an IES cookie is drawn for exactly that cone.
	HalfAngle float64
}

// AttachProjector sets the projector of the spot light opts.Light in opts.Scene to opts.Cookie and, when opts.HalfAngle is positive, fits its cone to the cookie. The scene is rewritten through a temporary file and renamed into place only after the edited document parses and carries the projector, so a failed edit leaves the file untouched. NSGo Game projects cookies only from spot lights, so a point, directional or area light is refused.
func AttachProjector(opts AttachOptions) (Attachment, error) {
	if opts.Light == "" {
		return Attachment{}, errors.New("lightcookie: no light id to attach the cookie to")
	}
	if math.IsNaN(opts.HalfAngle) || opts.HalfAngle < 0 || opts.HalfAngle > MaxSpotAngle {
		return Attachment{}, fmt.Errorf("lightcookie: cookie half angle must be in 0..%g, got %v", MaxSpotAngle, opts.HalfAngle)
	}
	projector, err := projectorPath(opts.Scene, opts.AssetRoot, opts.Cookie)
	if err != nil {
		return Attachment{}, err
	}
	data, err := os.ReadFile(opts.Scene)
	if err != nil {
		return Attachment{}, err
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: opts.Scene})
	if err != nil {
		return Attachment{}, err
	}
	light, ok := findObject(doc, opts.Light)
	switch {
	case !ok:
		return Attachment{}, fmt.Errorf("%s: no object %q", opts.Scene, opts.Light)
	case light.Light == nil:
		return Attachment{}, fmt.Errorf("%s: object %q is not a light", opts.Scene, opts.Light)
	case light.Light.Kind == sceneformat.LightPoint:
		return Attachment{}, fmt.Errorf("%s: %q is a point light, and NSGo Game projects cookies only from spot lights", opts.Scene, opts.Light)
	case light.Light.Kind != sceneformat.LightSpot:
		return Attachment{}, fmt.Errorf("%s: %q is a %s light; only a spot light takes a projector", opts.Scene, opts.Light, light.Light.Kind)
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
	if o, ok := findObject(edited, opts.Light); !ok || o.Light == nil || o.Light.Projector != projector {
		return Attachment{}, fmt.Errorf("%s: the edited scene lost %q's projector", opts.Scene, opts.Light)
	}
	if err := writeFileAtomic(opts.Scene, out.Bytes()); err != nil {
		return Attachment{}, err
	}
	return att, nil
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

// findObject returns the first object of doc, depth first in document order, whose id is id.
func findObject(doc *sceneformat.SceneDoc, id string) (*sceneformat.ObjectDoc, bool) {
	var find func(objs []sceneformat.ObjectDoc) *sceneformat.ObjectDoc
	find = func(objs []sceneformat.ObjectDoc) *sceneformat.ObjectDoc {
		for i := range objs {
			if objs[i].ID == id {
				return &objs[i]
			}
			if o := find(objs[i].Children); o != nil {
				return o
			}
		}
		return nil
	}
	for li := range doc.Layers {
		if o := find(doc.Layers[li].Objects); o != nil {
			return o, true
		}
	}
	return nil, false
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
