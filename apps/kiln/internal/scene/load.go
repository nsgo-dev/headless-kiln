// Package scene loads a kiln scene file, an NSGo Game scene (sceneformat v4), and reports everything wrong with it as diagnostics: schema, parse, kiln's document lints and the build, which goes on past objects that fail so one run reports them all.
package scene

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/game/pkg/jsonschema"
	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/game/pkg/world3d/csg"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
)

// ErrNotBuilt is returned by Load when the scene could not be built at all; the diagnostics say why.
var ErrNotBuilt = errors.New("scene: nothing could be built")

// maxBuildAttempts bounds how many times Load builds a scene, leaving out one more failing object each time.
const maxBuildAttempts = 8

// Scene is a loaded scene file and what was built from it.
type Scene struct {
	Path string // the file as given to Load
	Dir  string // the directory relative asset paths (materials, models, instanced scenes) resolve against
	Data []byte // the file's bytes

	// Doc is the document that was built: parsed, with instanced scenes resolved (their object ids read "outer/inner"), the -camera choice applied and every skipped object removed. It is nil when the file did not parse.
	Doc *sceneformat.SceneDoc
	// World holds the built node tree under its root; nil when nothing was built.
	World *scene3d.Scene
	// Built is the scene as scenemodel built it, without the skipped objects; nil when nothing was built, and for a 2D scene.
	Built *scenemodel.Built
	// Built2D is a 2D scene (Is2D) as sceneformat.Build built it, without the skipped objects; set only by Load2D.
	Built2D *sceneformat.BuiltScene
	// Root2D is the slash-separated project root a 2D scene's assets resolve from; set only by Load2D.
	Root2D string
	// Assets resolves the scene's materials, models and instanced scenes from Dir.
	Assets *scenemodel.Assets
	// Order holds the object ids of Doc in document order, depth first.
	Order []string
	// Skipped holds the ids of the objects the build left out because they failed, in the order they failed.
	Skipped []string

	// src is the document as the file spells it, before instanced scenes are resolved; when the file did not parse, a lenient decode of it, or nil. Lint reads it.
	src *sceneformat.SceneDoc
	// paths maps each object id in src to its loaderr path.
	paths map[string]string
	// fsys is the filesystem backing Assets, rooted at Dir (or LoadOptions.FS when set).
	fsys fs.FS

	// MaterialNames names the materials Kiln built itself, by MaterialID: a CAD file's and a sculpt's own names, which NameMaterials gives the parts before a .glb export in place of NSGo Game's "material_<id>".
	MaterialNames map[uint32]string

	// sculptShellCarrier is whether the vertex colours of a sculpt built by BuildSculptShellScene still carry its surface tags, and sculptShellTags, once PaintSculpt has taken them out, each part's tags, one per vertex (sculpt_shell.go).
	sculptShellCarrier bool
	sculptShellTags    [][]int32

	// hairGroom is the strands a hair-card build traced (haircard_groom.go).
	hairGroom *HairGroom

	// colliders are the collision nodes of the scene's models (colliders.go).
	colliders []ModelCollider

	// pointerFS serves Assets its models without their KHR_animation_pointer channels; pointerChannels holds them by model object id, and pointer plays them (pointer_load.go, pointer_play.go).
	pointerFS       *pointerFS
	pointerChannels map[string][]PointerChannel
	pointer         *PointerPlayer
}

// LoadOptions configures Load.
type LoadOptions struct {
	// AssetRoot and ProjectPath identify an explicit project directory and its slash-separated scene path for sidecar discovery.
	AssetRoot, ProjectPath string
	// Camera, when set, names the camera to look through: a camera object of the scene, or a camera on a glTF node of a model by the ID NSGo Game gives it ("<object>/<name>" or "<object>/#<index>", see CameraIDs). It becomes the only current camera.
	Camera string
	// FS, when non-nil, replaces os.DirFS(filepath.Dir(path)) as the asset filesystem for resolving materials, models, lightmaps and instanced scenes.
	FS fs.FS
	// SkipAutoLightmaps disables probing for a <scene>.lightmaps.yaml sidecar (used for synthetic wrapper scenes around standalone models).
	SkipAutoLightmaps bool
	// Context, when non-nil, cancels scene loading before/between build attempts.
	Context context.Context
}

// Load reads the scene file at path and builds it:
//
//  1. schema: the file is checked against sceneformat.SceneSchema(nil), which reports every issue at once;
//  2. parse: sceneformat.ParseWith, the authority on what the file means; when it fails, the lints still run on a lenient decode and Load stops;
//  3. lint: kiln's document rules (Lint);
//  4. build: scenemodel.BuildWith; when an object fails, it is reported, left out, and the rest is built again, up to maxBuildAttempts times.
//
// The diagnostics are sorted. The error is non-nil only when the file cannot be read, or when nothing could be built (ErrNotBuilt); a Scene is returned in the second case too, for its diagnostics' context.
func Load(path string, o LoadOptions) (*Scene, []diag.Diagnostic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return LoadBytes(path, data, o)
}

// LoadBytes parses, lints and builds an in-memory scene YAML document whose logical file path is path.
func LoadBytes(path string, data []byte, o LoadOptions) (*Scene, []diag.Diagnostic, error) {
	dir := filepath.Dir(path)
	if o.AssetRoot != "" {
		dir = o.AssetRoot
	}
	fsys := o.FS
	if fsys == nil {
		fsys = os.DirFS(dir)
	}
	// Models are read through pointerFS, which sets their KHR_animation_pointer channels aside so NSGo Game can load them (https://github.com/nsgo-dev/nsgo-game/issues/4033).
	pfs := newPointerFS(fsys)
	s := &Scene{Path: path, Dir: dir, Data: data, Assets: scenemodel.NewAssets(pfs), fsys: fsys, pointerFS: pfs}
	ds, err := s.load(o)
	diag.Sort(ds)
	return s, ds, err
}

func (s *Scene) load(o LoadOptions) ([]diag.Diagnostic, error) {
	if o.Context != nil {
		if err := o.Context.Err(); err != nil {
			return nil, err
		}
	}
	schemaDs := s.checkSchema()
	doc, perr := sceneformat.ParseWith(s.Data, sceneformat.ParseOptions{File: s.Path})
	if perr != nil {
		// A parse error on a field the schema already reported is a duplicate: the schema finding is kept, since it carries the "did you mean" hint and the allowed values.
		pd := s.parseDiag(perr)
		ds := schemaDs
		if pd.Field == "" || !slices.ContainsFunc(schemaDs, func(d diag.Diagnostic) bool { return d.Field == pd.Field }) {
			ds = append(ds, pd)
		}
		s.src = lenientDecode(s.Data)
		_, s.paths = objectPaths(s.src)
		return append(ds, Lint(s)...), ErrNotBuilt
	}
	// Parse accepted the file, so whatever the schema refused is a value Parse allows, such as null for an optional field.
	for i := range schemaDs {
		schemaDs[i].Severity = diag.Warning
	}
	ds := schemaDs
	s.src = doc
	_, s.paths = objectPaths(doc)
	ds = append(ds, Lint(s)...)

	var built *sceneformat.SceneDoc
	if doc.RefersToScenes() {
		r, err := sceneformat.Resolve(doc, s.Assets)
		if err != nil {
			return append(ds, s.resolveDiag(err)), ErrNotBuilt
		}
		built = r.Clone()
	} else {
		built = doc.Clone()
	}
	// A camera on a glTF node of a model exists only once the model is built, so an id that names no camera object of the document is looked up again among the built cameras.
	modelCamera := o.Camera != "" && !selectDocCamera(built, o.Camera)

	world := scene3d.NewScene()
	buildOpts := scenemodel.BuildOptions{ScenePath: filepath.Base(s.Path)}
	if o.ProjectPath != "" {
		buildOpts.ScenePath = o.ProjectPath
	}
	if o.SkipAutoLightmaps {
		buildOpts.ScenePath = ""
	}
	for attempt := 1; ; attempt++ {
		if o.Context != nil {
			if err := o.Context.Err(); err != nil {
				return ds, err
			}
		}
		b, err := scenemodel.BuildWith(built, world.Root(), s.Assets, buildOpts)
		if err == nil {
			s.Built, s.World = b, world
			unwrapTextureNames(b)
			break
		}
		f := splitBuildError(built, err)
		ds = append(ds, s.buildDiag(built, f, err))
		if f.object == "" || attempt == maxBuildAttempts || !removeObject(built, f.object) {
			break
		}
		s.Skipped = append(s.Skipped, f.object)
		ds = append(ds, s.skippedDiag(f.object))
	}
	s.Doc = built
	s.Order, _ = objectPaths(built)
	if modelCamera {
		if d, ok := s.selectBuiltCamera(o.Camera); !ok {
			ds = append(ds, d)
		}
	}
	if s.Built == nil {
		return ds, ErrNotBuilt
	}
	ApplyModelToon(s.Built, built)
	ds = append(ds, s.checkModels()...)
	ds = append(ds, s.collectPointerChannels()...)
	s.collectColliders()
	return ds, nil
}

// sceneSchema is the scene file schema, built once.
var sceneSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return sceneformat.SceneSchema(nil)
})

// checkSchema validates the file against the scene schema and returns one error diagnostic per issue, placed on its line. A file that is not a single YAML document gets none: parse reports it.
func (s *Scene) checkSchema() []diag.Diagnostic {
	schema, err := sceneSchema()
	if err != nil {
		return []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: s.Path, Message: err.Error()}}
	}
	v, err := jsonschema.DecodeYAML(s.Data)
	if err != nil {
		return nil
	}
	var ve *jsonschema.ValidationError
	if !errors.As(schema.Validate(v), &ve) {
		return nil
	}
	ds := make([]diag.Diagnostic, 0, len(ve.Issues))
	for _, is := range ve.Issues {
		msg, fix := schemaMessage(is.Message)
		d := diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodeSchema,
			Stage:    diag.StageSchema,
			File:     s.Path,
			Field:    pointerPath(v, is.Path),
			Message:  msg,
			Fix:      fix,
		}
		d.Locate(s.Data)
		ds = append(ds, d)
	}
	return ds
}

// knownKeys matches the list of allowed keys jsonschema appends to an unknown-key issue.
var knownKeys = regexp.MustCompile(`^(unknown key "((?:[^"\\]|\\.)*)") \(known keys: ([^)]*)\)$`)

// schemaMessage shortens an unknown-key issue, whose list of known keys runs to dozens of names, to the key and the closest known key as the fix.
func schemaMessage(msg string) (string, string) {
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

// parseDiag turns a ParseWith error into a diagnostic with the best position the error carries.
func (s *Scene) parseDiag(err error) diag.Diagnostic {
	d, ok := diag.FromLoadErr(err, diag.StageParse)
	if !ok {
		d = diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: s.Path, Message: err.Error()}
		var ce *sceneformat.ComponentError
		if errors.As(err, &ce) {
			d.Line, d.Column = ce.Line, ce.Column
		}
	}
	if d.File == "" {
		d.File = s.Path
	}
	d.Locate(s.Data)
	return d
}

// lenientDecode decodes data into a scene document without rejecting unknown keys or values of the wrong type, so the lints can still look at a file that does not parse. It returns nil for data that is not YAML.
func lenientDecode(data []byte) *sceneformat.SceneDoc {
	var doc sceneformat.SceneDoc
	if err := yaml.Unmarshal(data, &doc); err != nil {
		var te *yaml.TypeError
		if !errors.As(err, &te) {
			return nil
		}
	}
	return &doc
}

// resolveDiag reports a failure to resolve the scenes the file instances or inherits.
func (s *Scene) resolveDiag(err error) diag.Diagnostic {
	located := sceneformat.LocateError(err, s.Path, s.Data)
	d, ok := diag.FromLoadErr(located, diag.StageBuild)
	if !ok {
		d = diag.Diagnostic{Severity: diag.Error, Stage: diag.StageBuild, File: s.Path, Message: err.Error()}
	}
	d.Code = diag.CodeBuildFailed
	if errors.Is(err, fs.ErrNotExist) {
		d.Code = diag.CodeMissingAsset
	}
	if d.File == "" {
		d.File = s.Path
	}
	d.Locate(s.Data)
	return d
}

// selectDocCamera makes the camera object id the only current camera of doc. It reports false when doc has no camera object id; doc is then unchanged.
func selectDocCamera(doc *sceneformat.SceneDoc, id string) bool {
	var cams []*sceneformat.ObjectDoc
	found := false
	walkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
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

// selectBuiltCamera makes the built camera id, such as a model camera "<object>/<name>" or "<object>/#<index>", the only current camera of s.Built, and clears current on the camera objects of s.Doc to match. It reports false, with a camera-unknown diagnostic listing every camera id, when there is no such camera or the scene did not build; the scene is then unchanged.
func (s *Scene) selectBuiltCamera(id string) (diag.Diagnostic, bool) {
	var ids []string
	if s.Built != nil {
		ids = CameraIDs(s.Built)
	} else {
		walkDoc(s.Doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
			if o.Camera != nil {
				ids = append(ids, o.ID)
			}
		})
	}
	if s.Built == nil || !slices.Contains(ids, id) {
		quoted := make([]string, len(ids))
		for i, c := range ids {
			quoted[i] = strconv.Quote(c)
		}
		d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeCameraUnknown, Stage: diag.StageScene, File: s.Path, Object: id}
		switch {
		case len(ids) == 0:
			d.Message = fmt.Sprintf("-camera %q: the scene has no camera", id)
			d.Fix = "add an object with a camera block or a model with a camera node, or leave out -camera"
		default:
			d.Message = fmt.Sprintf("-camera %q names no camera; the cameras are %s", id, strings.Join(quoted, ", "))
			d.Fix = "pass one of the camera ids"
		}
		return d, false
	}
	for _, c := range s.Built.Cameras {
		if c != nil {
			c.Doc.Current = c.Object == id
		}
	}
	walkDoc(s.Doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Camera != nil {
			o.Camera.Current = false
		}
	})
	return diag.Diagnostic{}, true
}

// buildFailure is a scenemodel.Build error taken apart: the object Build was building and, inside it, the object and field the problem is about. The object comes from the *scenemodel.ObjectError Build returns; CSG, material and model errors carry a *sceneformat.FieldError with the field's document path; for an error without one, the file a material or model error names is parsed from its message.
type buildFailure struct {
	layer  string // the layer Build named, "" when the message has none
	object string // the object Build named, which Load leaves out to retry; "" when the message names none
	detail string // the message after the object prefix
	inner  string // the object the detail names (a CSG child), or ""
	field  string // the field on inner (or object) the detail is about, or ""
	asset  string // the asset path the detail names, or ""
}

// quoted matches a Go %q string.
const quoted = `("(?:[^"\\]|\\.)*")`

var (
	// materialPrefix and modelPrefix match the start of the wrapped error for a material or model file that fails (scenemodel build.go).
	materialPrefix = regexp.MustCompile(`^material ` + quoted + `[: ]`)
	modelPrefix    = regexp.MustCompile(`^model ` + quoted + `[: ]`)
)

// splitBuildError takes a scenemodel.Build error of doc apart. When it is not a *scenemodel.ObjectError, only detail is set.
func splitBuildError(doc *sceneformat.SceneDoc, err error) buildFailure {
	var oe *scenemodel.ObjectError
	if !errors.As(err, &oe) {
		return buildFailure{detail: err.Error()}
	}
	return locateBuildFailure(doc, err, buildFailure{layer: oe.Layer, object: oe.Object, detail: oe.Err.Error()})
}

// splitBuildError2D takes a sceneformat.Build error of a 2D scene doc apart, as splitBuildError does for scenemodel.Build.
func splitBuildError2D(doc *sceneformat.SceneDoc, err error) buildFailure {
	var oe *sceneformat.ObjectError
	if !errors.As(err, &oe) {
		return buildFailure{detail: err.Error()}
	}
	return locateBuildFailure(doc, err, buildFailure{layer: oe.Layer, object: oe.Object, detail: oe.Err.Error()})
}

// locateBuildFailure fills in f, whose layer, object and detail are set, from err: the object and field a *sceneformat.FieldError in it names, or else the material or model file its detail names.
func locateBuildFailure(doc *sceneformat.SceneDoc, err error, f buildFailure) buildFailure {
	object := f.object
	var fe *sceneformat.FieldError
	if errors.As(err, &fe) {
		o, field := fieldAt(doc, fe.Path)
		if o == nil {
			return f
		}
		f.field = field
		if o.ID != object {
			f.inner = o.ID
		}
		switch field {
		case "csg.mesh":
			f.asset = o.CSG.Mesh
		case "material":
			f.asset = o.Material
		case "model":
			f.asset = o.Model
		case "sprite.atlas":
			f.asset = o.Sprite.Atlas
		}
		return f
	}
	unq := func(re *regexp.Regexp) (string, bool) {
		sm := re.FindStringSubmatch(f.detail)
		if sm == nil {
			return "", false
		}
		v, err := strconv.Unquote(sm[1])
		return v, err == nil
	}
	if p, ok := unq(materialPrefix); ok {
		f.asset, f.field = p, "material"
	} else if p, ok := unq(modelPrefix); ok {
		f.asset, f.field = p, "model"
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

// buildDiag reports a failed build, placed on the object (or the CSG child or the field naming the asset) it is about.
func (s *Scene) buildDiag(doc *sceneformat.SceneDoc, f buildFailure, err error) diag.Diagnostic {
	d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBuildFailed, Stage: diag.StageBuild, File: s.Path, Object: f.object, Message: f.detail}
	switch {
	case errors.Is(err, csg.ErrInvalidInput), errors.Is(err, csg.ErrComplexityLimit):
		d.Code = diag.CodeCSGFailed
		d.Fix = "correct the CSG shape's parameters"
	case errors.Is(err, fs.ErrNotExist):
		d.Code = diag.CodeMissingAsset
		d.Fix = fmt.Sprintf("create the file, or correct the path: it is relative to the scene's directory %q", filepath.ToSlash(s.Dir))
		if s.Dir != filepath.Dir(s.Path) {
			d.Fix = fmt.Sprintf("create the file, or correct the path relative to -asset-root %q", filepath.ToSlash(s.Dir))
		}
		if f.asset != "" {
			what := strings.ReplaceAll(f.field, ".", " ")
			d.Message = fmt.Sprintf("%s file %q does not exist", what, f.asset)
			// A model that loads its own textures or buffers fails on the file it references, not on itself.
			var pe *fs.PathError
			if errors.As(err, &pe) && path.Base(filepath.ToSlash(pe.Path)) != path.Base(filepath.ToSlash(f.asset)) {
				ref := filepath.ToSlash(pe.Path)
				d.Message = fmt.Sprintf("%s file %q references %q, which does not exist", what, f.asset, ref)
				d.Fix = fmt.Sprintf("create %q, or correct the uri in %q that names it", ref, f.asset)
				// An OBJ names its textures in its .mtl, not in itself, so the finding points at the .mtl line NSGo Game's importer reports (gltf importmodel.go).
				if m := objTextureRef(err.Error(), pe.Path); m != nil {
					d.Message = fmt.Sprintf("%s file %q uses material library %q, whose map_Kd on line %s names %q, which does not exist", what, f.asset, m[1], m[2], ref)
					d.Fix = fmt.Sprintf("create %q, or correct the map_Kd path on line %s of %q: it is relative to the .mtl's directory", ref, m[2], m[1])
				} else if objMtllibRef(err.Error(), pe.Path) {
					d.Message = fmt.Sprintf("%s file %q names material library %q in its mtllib line, which does not exist", what, f.asset, ref)
					d.Fix = fmt.Sprintf("create %q, or correct the mtllib line in %q: it is relative to the .obj's directory", ref, f.asset)
				}
			}
		}
	}
	if f.object == "" {
		return d
	}
	at := f.object
	if f.inner != "" {
		at = f.inner
	} else if f.asset != "" && f.field == "material" {
		at = materialOwner(doc, f.object, f.asset)
	}
	if at != f.object {
		d.Object = at
	}
	d.Field, d.Line, d.Column = s.Locate(at, f.field)
	if f.field != "" && !s.spells(at, f.field) {
		// The field is not written on that object (a CSG child inherits its material), so point at the object.
		d.Field, d.Line, d.Column = s.Locate(at, "")
	}
	return d
}

// objTextureRef matches the OBJ importer's error for a map_Kd image at ref that fails to load, returning the .mtl path and line as m[1] and m[2], or nil.
func objTextureRef(msg, ref string) []string {
	return regexp.MustCompile(`MTL (.+) line (\d+): map_Kd ` + regexp.QuoteMeta(ref) + `: `).FindStringSubmatch(msg)
}

// objMtllibRef reports whether msg is the OBJ importer's error for the material library at ref failing to load.
func objMtllibRef(msg, ref string) bool {
	return strings.Contains(msg, ": mtllib "+ref+": ")
}

// spells reports whether the file writes field on the object id.
func (s *Scene) spells(id, field string) bool {
	base, ok := s.ObjectPath(id)
	if !ok {
		return false
	}
	l1, c1 := loaderr.FindField(s.Data, base)
	l2, c2 := loaderr.FindField(s.Data, joinField(base, field))
	return l1 != l2 || c1 != c2
}

// materialOwner returns the object in id's subtree, id first, that names the material file path, or id when none does.
func materialOwner(doc *sceneformat.SceneDoc, id, path string) string {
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
	walkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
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

// skippedDiag notes that the object id was left out of the build.
func (s *Scene) skippedDiag(id string) diag.Diagnostic {
	d := diag.Diagnostic{
		Severity: diag.Info,
		Code:     diag.CodeObjectSkipped,
		Stage:    diag.StageBuild,
		File:     s.Path,
		Object:   id,
		Message:  fmt.Sprintf("object %q and its children were left out so the rest of the scene could be built", id),
		Fix:      fmt.Sprintf("fix the build error reported for %q", id),
	}
	d.Field, d.Line, d.Column = s.Locate(id, "")
	return d
}

// removeObject deletes the object id, with its children, from doc. It reports false when doc holds no such object.
func removeObject(doc *sceneformat.SceneDoc, id string) bool {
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
