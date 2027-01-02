// Package scene loads a kiln scene file, an NSGo Game scene (sceneformat v4), and reports everything wrong with it as diagnostics: schema, parse, kiln's document lints and the build, which goes on past objects that fail so one run reports them all.
package sceneclothedit1

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/jsonschema"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d/csg"
)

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
	Src *sceneformat.SceneDoc `json:"-" yaml:"-" xml:"-"`
	// paths maps each object id in src to its loaderr path.
	paths map[string]string
	// fsys is the filesystem backing Assets, rooted at Dir (or LoadOptions.FS when set).
	Fsys fs.FS `json:"-" yaml:"-" xml:"-"`

	// MaterialNames names the materials Kiln built itself, by MaterialID: a CAD file's and a sculpt's own names, which NameMaterials gives the parts before a .glb export in place of NSGo Game's "material_<id>".
	MaterialNames map[uint32]string

	// sculptShellCarrier is whether the vertex colours of a sculpt built by BuildSculptShellScene still carry its surface tags, and sculptShellTags, once PaintSculpt has taken them out, each part's tags, one per vertex (sculpt_shell.go).
	SculptShellCarrier bool `json:"-" yaml:"-" xml:"-"`
	SculptShellTags    [][]int32

	// hairGroom is the strands a hair-card build traced (haircard_groom.go).
	InternalHairGroom *scenescatter.HairGroom `json:"-" yaml:"-" xml:"-"`

	// colliders are the collision nodes of the scene's models (colliders.go).
	colliders []scenesculpt.ModelCollider

	// pointerChannels holds the KHR_animation_pointer channels of each model object by id, and pointer plays them (pointer_load.go, pointer_play.go).
	pointerChannels map[string][]scenefbx.PointerChannel
	pointer         *PointerPlayer
}

// Load reads the scene file at path and builds it:
//
//  1. schema: the file is checked against sceneformat.SceneSchema(nil), which reports every issue at once;
//  2. parse: sceneformat.ParseWith, the authority on what the file means; when it fails, the lints still run on a lenient decode and Load stops;
//  3. lint: kiln's document rules (Lint);
//  4. build: scenemodel.BuildWith; when an object fails, it is reported, left out, and the rest is built again, up to maxBuildAttempts times.
//
// The diagnostics are sorted. The error is non-nil only when the file cannot be read, or when nothing could be built (ErrNotBuilt); a Scene is returned in the second case too, for its diagnostics' context.
//
// A CAD, sculpt or assembly file is refused with the command that builds it: checked as a scene, every key it has would be called unknown.
func Load(path string, o scenecore2.LoadOptions) (*Scene, []diag.Diagnostic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if err := ModelSourceError(path); err != nil {
		return nil, nil, err
	}
	return LoadBytes(path, data, o)
}

// ModelSourceError returns the usage error for a path named as a file kiln builds a model from, with the command that builds it, or nil for any other. A command that parses a scene file itself, rather than by Load, asks it first.
func ModelSourceError(path string) error {
	name := strings.ToLower(filepath.Base(path))
	for _, f := range []struct{ kind, what, command string }{{"cad", "a CAD file", "cad"}, {"sculpt", "a sculpt file", "sculpt"}, {"assembly", "an assembly file", "assemble"}} {
		for _, ext := range []string{".yaml", ".yml"} {
			if suffix := "." + f.kind + ext; strings.HasSuffix(name, suffix) {
				return diag.Usagef("%q is %s, not a scene or a model: build it first with kiln %s %s -o %s.glb", path, f.what, f.command, path, path[:len(path)-len(suffix)])
			}
		}
	}
	return nil
}

// LoadBytes parses, lints and builds an in-memory scene YAML document whose logical file path is path.
func LoadBytes(path string, data []byte, o scenecore2.LoadOptions) (*Scene, []diag.Diagnostic, error) {
	dir := filepath.Dir(path)
	if o.AssetRoot != "" {
		dir = o.AssetRoot
	}
	fsys := o.FS
	if fsys == nil {
		fsys = os.DirFS(dir)
	}
	s := &Scene{Path: path, Dir: dir, Data: data, Assets: scenemodel.NewAssets(fsys).MaxDecodedBytes(modelfile.MaxDecodedBytes), Fsys: fsys}
	if o.PackedImages {
		s.Assets.KeepImagesPacked()
	}
	ds, err := s.load(o)
	diag.Sort(ds)
	if errors.Is(err, scenecore2.ErrNotBuilt) {
		err = scenecore2.NotBuilt(ds)
	}
	return s, ds, err
}

// LoadWrappedModel loads the scene document yaml, which kiln wrote around the one model file at modelPath, as if it lay at wrapperPath. A model that cannot be loaded leaves such a scene built but empty, so an error among the diagnostics fails the load with scenecore2.NotBuilt; the diagnostics name the model, never the wrapper.
func LoadWrappedModel(wrapperPath, modelPath string, yaml []byte, o scenecore2.LoadOptions) (*Scene, []diag.Diagnostic, error) {
	sc, ds, err := LoadBytes(wrapperPath, yaml, o)
	ds = scenecore4.WrappedModelDiagnostics(wrapperPath, modelPath, ds)
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return nil, ds, err
	}
	if err != nil || diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, ds, scenecore2.NotBuilt(ds)
	}
	sc.MatteWithoutMaterial()
	return sc, ds, nil
}

func (s *Scene) load(o scenecore2.LoadOptions) ([]diag.Diagnostic, error) {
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
		s.Src = scenemarina.LenientDecode(s.Data)
		_, s.paths = scenefbx.ObjectPaths(s.Src)
		return append(ds, Lint(s)...), scenecore2.ErrNotBuilt
	}
	// Parse accepted the file, so whatever the schema refused is a value Parse allows, such as null for an optional field.
	for i := range schemaDs {
		schemaDs[i].Severity = diag.Warning
	}
	ds := schemaDs
	s.Src = doc
	_, s.paths = scenefbx.ObjectPaths(doc)
	ds = append(ds, Lint(s)...)

	var built *sceneformat.SceneDoc
	if doc.RefersToScenes() {
		r, err := sceneformat.Resolve(doc, s.Assets)
		if err != nil {
			return append(ds, s.resolveDiag(err)), scenecore2.ErrNotBuilt
		}
		built = r.Clone()
	} else {
		built = doc.Clone()
	}
	// A camera on a glTF node of a model exists only once the model is built, so an id that names no camera object of the document is looked up again among the built cameras.
	modelCamera := o.Camera != "" && !scenemarina.SelectDocCamera(built, o.Camera)

	world := scene3d.NewScene()
	// kiln works on the scene as authored, every object built whatever its data layers, as NSGo Game's editor shows it.
	buildOpts := scenemodel.BuildOptions{ScenePath: filepath.Base(s.Path), IgnoreDataLayers: true, MaterialVariants: o.MaterialVariants}
	if o.ProjectPath != "" {
		buildOpts.ScenePath = o.ProjectPath
	}
	if o.SkipAutoLightmaps {
		buildOpts.ScenePath = ""
	}
	s.ownModelVertices(built)
	for attempt := 1; ; attempt++ {
		if o.Context != nil {
			if err := o.Context.Err(); err != nil {
				return ds, err
			}
		}
		b, err := scenemodel.BuildWith(built, world.Root(), s.Assets, buildOpts)
		if err == nil {
			s.Built, s.World = b, world
			break
		}
		f := scenemarina.SplitBuildError(built, err)
		ds = append(ds, s.buildDiag(built, f, err))
		if f.Object == "" || attempt == scenemarina.MaxBuildAttempts || !scenemarina.RemoveObject(built, f.Object) {
			break
		}
		s.Skipped = append(s.Skipped, f.Object)
		ds = append(ds, s.skippedDiag(f.Object))
	}
	s.Doc = built
	s.Order, _ = scenefbx.ObjectPaths(built)
	if modelCamera {
		if d, ok := s.selectBuiltCamera(o.Camera); !ok {
			ds = append(ds, d)
		}
	}
	if s.Built == nil {
		return ds, scenecore2.ErrNotBuilt
	}
	scenefbx.ApplyModelToon(s.Built, built)
	ds = append(ds, s.checkModels()...)
	ds = append(ds, s.collectPointerChannels()...)
	s.collectColliders()
	return ds, nil
}

// checkSchema validates the file against the scene schema and returns one error diagnostic per issue, placed on its line. A file that is not a single YAML document gets none: parse reports it.
func (s *Scene) checkSchema() []diag.Diagnostic {
	schema, err := scenemarina.SceneSchema()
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
		msg, fix := scenemarina.SchemaMessage(is.Message)
		d := diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodeSchema,
			Stage:    diag.StageSchema,
			File:     s.Path,
			Field:    scenefbx.PointerPath(v, is.Path),
			Message:  msg,
			Fix:      fix,
		}
		scenemarina.ExplainValue(&d)
		d.Locate(s.Data)
		ds = append(ds, d)
	}
	return ds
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

// selectBuiltCamera makes the built camera id, such as a model camera "<object>/<name>" or "<object>/#<index>", the only current camera of s.Built, and clears current on the camera objects of s.Doc to match. It reports false, with a camera-unknown diagnostic listing every camera id, when there is no such camera or the scene did not build; the scene is then unchanged.
func (s *Scene) selectBuiltCamera(id string) (diag.Diagnostic, bool) {
	var ids []string
	if s.Built != nil {
		ids = scenecore4.CameraIDs(s.Built)
	} else {
		scenefbx.WalkDoc(s.Doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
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
	scenefbx.WalkDoc(s.Doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Camera != nil {
			o.Camera.Current = false
		}
	})
	return diag.Diagnostic{}, true
}

// buildDiag reports a failed build, placed on the object (or the CSG child or the field naming the asset) it is about.
func (s *Scene) buildDiag(doc *sceneformat.SceneDoc, f scenemarina.BuildFailure, err error) diag.Diagnostic {
	d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBuildFailed, Stage: diag.StageBuild, File: s.Path, Object: f.Object, Message: f.Detail}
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
		if f.Asset != "" {
			what := strings.ReplaceAll(f.Field, ".", " ")
			d.Message = fmt.Sprintf("%s file %q does not exist", what, f.Asset)
			if line := formspec.Unbuilt(filepath.Join(s.Dir, filepath.FromSlash(f.Asset))); line != "" {
				d.Message = fmt.Sprintf("%s file %q was not built", what, f.Asset)
				d.Fix = "build it with " + line
			}
			// A model that loads its own textures or buffers fails on the file it references, not on itself.
			var pe *fs.PathError
			if errors.As(err, &pe) && path.Base(filepath.ToSlash(pe.Path)) != path.Base(filepath.ToSlash(f.Asset)) {
				ref := filepath.ToSlash(pe.Path)
				d.Message = fmt.Sprintf("%s file %q references %q, which does not exist", what, f.Asset, ref)
				d.Fix = fmt.Sprintf("create %q, or correct the uri in %q that names it", ref, f.Asset)
				// An OBJ names its textures in its .mtl, not in itself, so the finding points at the .mtl line NSGo Game's importer reports (gltf importmodel.go).
				if m := scenemarina.ObjTextureRef(err.Error(), pe.Path); m != nil {
					d.Message = fmt.Sprintf("%s file %q uses material library %q, whose map_Kd on line %s names %q, which does not exist", what, f.Asset, m[1], m[2], ref)
					d.Fix = fmt.Sprintf("create %q, or correct the map_Kd path on line %s of %q: it is relative to the .mtl's directory", ref, m[2], m[1])
				} else if scenemarina.ObjMtllibRef(err.Error(), pe.Path) {
					d.Message = fmt.Sprintf("%s file %q names material library %q in its mtllib line, which does not exist", what, f.Asset, ref)
					d.Fix = fmt.Sprintf("create %q, or correct the mtllib line in %q: it is relative to the .obj's directory", ref, f.Asset)
				}
			}
		}
	}
	if f.Object == "" {
		return d
	}
	at := f.Object
	if f.Inner != "" {
		at = f.Inner
	} else if f.Asset != "" && f.Field == "material" {
		at = scenemarina.MaterialOwner(doc, f.Object, f.Asset)
	}
	if at != f.Object {
		d.Object = at
	}
	d.Field, d.Line, d.Column = s.Locate(at, f.Field)
	if f.Field != "" && !s.spells(at, f.Field) {
		// The field is not written on that object (a CSG child inherits its material), so point at the object.
		d.Field, d.Line, d.Column = s.Locate(at, "")
	}
	return d
}

// spells reports whether the file writes field on the object id.
func (s *Scene) spells(id, field string) bool {
	base, ok := s.ObjectPath(id)
	if !ok {
		return false
	}
	l1, c1 := loaderr.FindField(s.Data, base)
	l2, c2 := loaderr.FindField(s.Data, scenefbx.JoinField(base, field))
	return l1 != l2 || c1 != c2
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
