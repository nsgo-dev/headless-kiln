// Package scene loads a kiln scene file, an NSGo Game scene (sceneformat v4), and reports everything wrong with it as diagnostics: schema, parse, kiln's document lints and the build, which goes on past objects that fail so one run reports them all.
package scenemarina

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/jsonschema"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

// maxBuildAttempts bounds how many times Load builds a scene, leaving out one more failing object each time.
const MaxBuildAttempts = 8

// sceneSchema is the scene file schema, built once.
var SceneSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return sceneformat.SceneSchema(nil)
})

// knownKeys matches the list of allowed keys jsonschema appends to an unknown-key issue.
var knownKeys = regexp.MustCompile(`^(unknown key "((?:[^"\\]|\\.)*)") \(known keys: ([^)]*)\)$`)

// schemaMessage shortens an unknown-key issue, whose list of known keys runs to dozens of names, to the key and the closest known key as the fix.
func SchemaMessage(msg string) (string, string) {
	m := knownKeys.FindStringSubmatch(msg)
	if m == nil {
		return msg, ""
	}
	key, err := strconv.Unquote(`"` + m[2] + `"`)
	if err != nil {
		return m[1], "remove the key"
	}
	return m[1], formspec.UnknownKeyFix(key, strings.Split(m[3], ", "), "scene")
}

// wrongChoice matches the issue of a value that is none of those its key takes: the value, then the choices.
var wrongChoice = regexp.MustCompile(`^("(?:[^"\\]|\\.)*") is not one of (".*")$`)

// wrongString matches the issue of a string where a number belongs.
var wrongString = regexp.MustCompile(`: want number, got the string ("(?:[^"\\]|\\.)*")$`)

// ExplainValue adds to d, an issue the scene schema has with the value of a key, the key it is about, which the schema leaves to the position, and how to write the value when another tool's word or shape for it is likely.
func ExplainValue(d *diag.Diagnostic) {
	key := d.Field[strings.LastIndexByte(d.Field, '.')+1:]
	if key == "" || strings.HasSuffix(key, "]") {
		return
	}
	if m := wrongChoice.FindStringSubmatch(d.Message); m != nil {
		value, err := strconv.Unquote(m[1])
		if err != nil {
			return
		}
		var choices []string
		for c := range strings.SplitSeq(m[2], ", ") {
			choices = append(choices, strings.Trim(c, `"`))
		}
		d.Message = key + ": " + d.Message
		d.Fix = formspec.ValueFix(key, value, choices, d.Fix)
		return
	}
	if !strings.HasPrefix(d.Message, "want ") {
		return
	}
	d.Message = key + ": " + d.Message
	if m := wrongString.FindStringSubmatch(d.Message); m != nil && d.Fix == "" && strings.HasPrefix(key, "rot") {
		if s, err := strconv.Unquote(m[1]); err == nil {
			d.Fix = formspec.AngleFix(key, s)
		}
	}
	if d.Fix != "" || !strings.HasPrefix(d.Message, key+": want string") && !strings.HasPrefix(d.Message, key+": want number") {
		return
	}
	switch strings.ToLower(key) {
	case "tint", "color", "basecolor", "emissive", "groundcolor", "skycolor", "horizon", "zenith", "ground":
		d.Fix = "write " + key + ": '#rrggbb'"
	case "rotation":
		d.Fix = "a 3D object turns with rotX, rotY and rotZ, each in radians (90 degrees is 1.5708)"
	case "material":
		d.Fix = "write material: <file>.material.yaml (kiln spec material), or tint: '#rrggbb' for a plain colour"
	case "model":
		d.Fix = "write model: <file>.glb"
	case "mesh":
		d.Fix = "write mesh: box, sphere, plane, capsule or cylinder"
	}
}

// lenientDecode decodes data into a scene document without rejecting unknown keys or values of the wrong type, so the lints can still look at a file that does not parse. It returns nil for data that is not YAML.
func LenientDecode(data []byte) *sceneformat.SceneDoc {
	var doc sceneformat.SceneDoc
	if err := yaml.Unmarshal(data, &doc); err != nil {
		var te *yaml.TypeError
		if !errors.As(err, &te) {
			return nil
		}
	}
	return &doc
}

// selectDocCamera makes the camera object id the only current camera of doc. It reports false when doc has no camera object id; doc is then unchanged.
func SelectDocCamera(doc *sceneformat.SceneDoc, id string) bool {
	var cams []*sceneformat.ObjectDoc
	found := false
	scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Camera != nil {
			cams = append(cams, o)
			found = found || o.ID == id
		}
	})
	if !found {
		return false
	}
	for _, c := range cams {
		c.Camera.Current = c.ID == id
	}
	return true
}

// buildFailure is a scenemodel.Build error taken apart: the object Build was building and, inside it, the object and field the problem is about. The object comes from the *scenemodel.ObjectError Build returns; CSG, material and model errors carry a *sceneformat.FieldError with the field's document path; for an error without one, the file a material or model error names is parsed from its message.
type BuildFailure struct {
	layer  string // the layer Build named, "" when the message has none
	Object string `json:"-" yaml:"-" xml:"-"` // the object Build named, which Load leaves out to retry; "" when the message names none
	Detail string `json:"-" yaml:"-" xml:"-"` // the message after the object prefix
	Inner  string `json:"-" yaml:"-" xml:"-"` // the object the detail names (a CSG child), or ""
	Field  string `json:"-" yaml:"-" xml:"-"` // the field on inner (or object) the detail is about, or ""
	Asset  string `json:"-" yaml:"-" xml:"-"` // the asset path the detail names, or ""
}

// quoted matches a Go %q string.
const quoted = `("(?:[^"\\]|\\.)*")`

var (
	// materialPrefix and modelPrefix match the start of the wrapped error for a material or model file that fails (scenemodel build.go).
	materialPrefix = regexp.MustCompile(`^material ` + quoted + `[: ]`)
	modelPrefix    = regexp.MustCompile(`^model ` + quoted + `[: ]`)
)

// splitBuildError takes a scenemodel.Build error of doc apart. When it is not a *scenemodel.ObjectError, only detail is set.
func SplitBuildError(doc *sceneformat.SceneDoc, err error) BuildFailure {
	var oe *scenemodel.ObjectError
	if !errors.As(err, &oe) {
		return BuildFailure{Detail: err.Error()}
	}
	return locateBuildFailure(doc, err, BuildFailure{layer: oe.Layer, Object: oe.Object, Detail: oe.Err.Error()})
}

// splitBuildError2D takes a sceneformat.Build error of a 2D scene doc apart, as splitBuildError does for scenemodel.Build.
func SplitBuildError2D(doc *sceneformat.SceneDoc, err error) BuildFailure {
	var oe *sceneformat.ObjectError
	if !errors.As(err, &oe) {
		return BuildFailure{Detail: err.Error()}
	}
	return locateBuildFailure(doc, err, BuildFailure{layer: oe.Layer, Object: oe.Object, Detail: oe.Err.Error()})
}

// locateBuildFailure fills in f, whose layer, object and detail are set, from err: the object and field a *sceneformat.FieldError in it names, or else the material or model file its detail names.
func locateBuildFailure(doc *sceneformat.SceneDoc, err error, f BuildFailure) BuildFailure {
	object := f.Object
	var fe *sceneformat.FieldError
	if errors.As(err, &fe) {
		o, field := fieldAt(doc, fe.Path)
		if o == nil {
			return f
		}
		f.Field = field
		if o.ID != object {
			f.Inner = o.ID
		}
		switch field {
		case "csg.mesh":
			f.Asset = o.CSG.Mesh
		case "material":
			f.Asset = o.Material
		case "model":
			f.Asset = o.Model
		case "sprite.atlas":
			f.Asset = o.Sprite.Atlas
		}
		return f
	}
	unq := func(re *regexp.Regexp) (string, bool) {
		sm := re.FindStringSubmatch(f.Detail)
		if sm == nil {
			return "", false
		}
		v, err := strconv.Unquote(sm[1])
		return v, err == nil
	}
	if p, ok := unq(materialPrefix); ok {
		f.Asset, f.Field = p, "material"
	} else if p, ok := unq(modelPrefix); ok {
		f.Asset, f.Field = p, "model"
	}
	return f
}

// fieldAt follows path, a sceneformat.FieldError document path, through doc to the deepest object on it. It returns that object and the rest of the path as a field on it, such as "csg.op", or nil when path does not lead to an object.
func fieldAt(doc *sceneformat.SceneDoc, path []string) (*sceneformat.ObjectDoc, string) {
	if len(path) < 4 || path[0] != "layers" || path[2] != "objects" {
		return nil, ""
	}
	li, err := strconv.Atoi(path[1])
	if err != nil || li < 0 || li >= len(doc.Layers) {
		return nil, ""
	}
	objs := doc.Layers[li].Objects
	var o *sceneformat.ObjectDoc
	rest := path[3:]
	for {
		i, err := strconv.Atoi(rest[0])
		if err != nil || i < 0 || i >= len(objs) {
			return nil, ""
		}
		o, rest = &objs[i], rest[1:]
		if len(rest) < 2 || rest[0] != "children" {
			break
		}
		objs, rest = o.Children, rest[1:]
	}
	var b strings.Builder
	for _, step := range rest {
		if _, err := strconv.Atoi(step); err == nil {
			b.WriteString("[" + step + "]")
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(step)
	}
	return o, b.String()
}

// objTextureRef matches the OBJ importer's error for a map_Kd image at ref that fails to load, returning the .mtl path and line as m[1] and m[2], or nil.
func ObjTextureRef(msg, ref string) []string {
	return regexp.MustCompile(`MTL (.+) line (\d+): map_Kd ` + regexp.QuoteMeta(ref) + `: `).FindStringSubmatch(msg)
}

// objMtllibRef reports whether msg is the OBJ importer's error for the material library at ref failing to load.
func ObjMtllibRef(msg, ref string) bool {
	return strings.Contains(msg, ": mtllib "+ref+": ")
}

// materialOwner returns the object in id's subtree, id first, that names the material file path, or id when none does.
func MaterialOwner(doc *sceneformat.SceneDoc, id, path string) string {
	owner := ""
	inside := false
	var walk func(o *sceneformat.ObjectDoc)
	walk = func(o *sceneformat.ObjectDoc) {
		if owner != "" {
			return
		}
		if o.Material == path {
			owner = o.ID
			return
		}
		for i := range o.Children {
			walk(&o.Children[i])
		}
	}
	scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.ID == id && !inside {
			inside = true
			walk(o)
		}
	})
	if owner == "" {
		return id
	}
	return owner
}

// removeObject deletes the object id, with its children, from doc. It reports false when doc holds no such object.
func RemoveObject(doc *sceneformat.SceneDoc, id string) bool {
	var remove func(objs *[]sceneformat.ObjectDoc) bool
	remove = func(objs *[]sceneformat.ObjectDoc) bool {
		for i := range *objs {
			if (*objs)[i].ID == id {
				*objs = slices.Delete(*objs, i, i+1)
				return true
			}
			if remove(&(*objs)[i].Children) {
				return true
			}
		}
		return false
	}
	for li := range doc.Layers {
		if remove(&doc.Layers[li].Objects) {
			return true
		}
	}
	return false
}
