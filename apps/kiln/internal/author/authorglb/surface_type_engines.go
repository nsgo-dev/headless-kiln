package authorglb

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// surfaceMapping is the <model>_surfaces.json written beside each engine's physics materials: which surface each material and collision node has, and the engine asset of each surface.
type surfaceMapping struct {
	Model     string                  `json:"model"`
	Engine    string                  `json:"engine"`
	Surfaces  map[string]surfaceAsset `json:"surfaces"`
	Materials []surfaceMappingEntry   `json:"materials"`
	Colliders []surfaceMappingEntry   `json:"colliders,omitempty"`
}

type surfaceAsset struct {
	Asset string `json:"asset"`
	GUID  string `json:"guid,omitempty"`
	SurfaceType
}

type surfaceMappingEntry struct {
	Name    string `json:"name"`
	Index   int    `json:"index"`
	Surface string `json:"surface"`
}

func surfaceFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// surfaceTitle is a surface name in PascalCase, as engine asset and surface names are written.
func surfaceTitle(name string) string {
	var b strings.Builder
	for w := range strings.SplitSeq(name, "_") {
		if w != "" {
			b.WriteString(strings.ToUpper(w[:1]) + w[1:])
		}
	}
	return b.String()
}

func writeSurfaceEngines(rep *SurfaceTypeReport, types []SurfaceType, opts SurfaceTypeOptions) error {
	outDir := opts.OutDir
	if outDir == "" {
		outDir = filepath.Dir(rep.Output)
	}
	stem := strings.TrimSuffix(filepath.Base(rep.Output), filepath.Ext(rep.Output))
	write := func(p string, data []byte) error {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(p, data); err != nil {
			return err
		}
		rep.Written = append(rep.Written, p)
		return nil
	}
	mapping := func(engine string, asset func(SurfaceType) surfaceAsset) error {
		m := surfaceMapping{Model: filepath.Base(rep.Output), Engine: engine, Surfaces: map[string]surfaceAsset{}, Materials: []surfaceMappingEntry{}}
		for _, s := range rep.Surfaces {
			m.Surfaces[s.Name] = asset(s)
		}
		for _, mat := range rep.Materials {
			m.Materials = append(m.Materials, surfaceMappingEntry{Name: mat.Name, Index: mat.Index, Surface: mat.Surface})
		}
		for _, c := range rep.Colliders {
			m.Colliders = append(m.Colliders, surfaceMappingEntry{Name: c.Name, Index: c.Node, Surface: c.Surface})
		}
		data, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return err
		}
		return write(filepath.Join(outDir, engine, stem+"_surfaces.json"), append(data, '\n'))
	}
	for _, engine := range SurfaceEngines {
		if !slices.Contains(opts.Engines, engine) {
			continue
		}
		dir := filepath.Join(outDir, engine)
		switch engine {
		case SurfaceEngineUnreal:
			script, err := unrealSurfaceScript(rep, types)
			if err != nil {
				return err
			}
			if err := write(filepath.Join(dir, stem+"_surfaces.py"), script); err != nil {
				return err
			}
			rep.Notes = append(rep.Notes, "unreal: add the SurfaceType lines at the top of "+stem+"_surfaces.py to Config/DefaultEngine.ini by hand and restart the editor before running it; a script cannot add project surface types")
		case SurfaceEngineUnity:
			for _, s := range rep.Surfaces {
				p := filepath.Join(dir, "PhysicMaterials", "PM_"+surfaceTitle(s.Name)+".physicMaterial")
				if err := write(p, unityPhysicMaterial(s)); err != nil {
					return err
				}
				if err := write(p+".meta", unityPhysicMaterialMeta(s)); err != nil {
					return err
				}
			}
			if err := mapping(engine, func(s SurfaceType) surfaceAsset {
				return surfaceAsset{Asset: "PhysicMaterials/PM_" + surfaceTitle(s.Name) + ".physicMaterial", GUID: unitySurfaceGUID(s.Name), SurfaceType: s}
			}); err != nil {
				return err
			}
		case SurfaceEngineGodot:
			for _, s := range rep.Surfaces {
				if err := write(filepath.Join(dir, "physics", s.Name+".tres"), godotPhysicsMaterial(s)); err != nil {
					return err
				}
			}
			if err := mapping(engine, func(s SurfaceType) surfaceAsset {
				return surfaceAsset{Asset: "physics/" + s.Name + ".tres", SurfaceType: s}
			}); err != nil {
				return err
			}
		case SurfaceEngineNSGo:
			for _, s := range rep.Surfaces {
				data, err := NSGoPhysicsMaterial(s)
				if err != nil {
					return err
				}
				if err := write(filepath.Join(dir, s.Name+".physics.yaml"), data); err != nil {
					return err
				}
			}
			if err := mapping(engine, func(s SurfaceType) surfaceAsset {
				return surfaceAsset{Asset: s.Name + ".physics.yaml", SurfaceType: s}
			}); err != nil {
				return err
			}
			rep.Notes = append(rep.Notes, "nsgo: collision nodes carry their surface, friction and restitution in extras.collider, which NSGo Game gives each node's part of a body; materials keep theirs in extras.kiln_surface and "+stem+"_surfaces.json")
			if opts.Scene != "" {
				if err := applySurfaceSceneFile(rep, opts, filepath.Join(dir, rep.Dominant+".physics.yaml")); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// applySurfaceSceneFile gives the bodies of the objects of opts.Scene that place the model the physics material physFile, the model's dominant surface, for the parts of a body that do not come from collider nodes carrying their own: a collider3d shape of its own, or nodes NSGo Game does not read as colliders.
func applySurfaceSceneFile(rep *SurfaceTypeReport, opts SurfaceTypeOptions, physFile string) error {
	raw, err := os.ReadFile(opts.Scene)
	if err != nil {
		return err
	}
	doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: opts.Scene})
	if err != nil {
		return fmt.Errorf("surfacetype: parse scene %s: %w", opts.Scene, err)
	}
	root := opts.AssetRoot
	if root == "" {
		root = filepath.Dir(opts.Scene)
	}
	physRel, err := surfaceRel(root, physFile)
	if err != nil {
		return fmt.Errorf("surfacetype: the nsgo physics materials must be inside the scene's project directory %s so the scene can load them: %w", root, err)
	}
	ids := ApplySurfaceScene(doc, surfaceSceneModels(root, rep.Output, rep.Input), physRel)
	rep.Scene = &SurfaceScene{File: opts.Scene, PhysicsMaterial: physRel, Objects: ids}
	if len(ids) == 0 {
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("scene %s: no object with a body3d places %s; the scene is unchanged", opts.Scene, filepath.Base(rep.Output)))
		return nil
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return fmt.Errorf("surfacetype: encode scene: %w", err)
	}
	if _, err := sceneformat.ParseWith(encoded, sceneformat.ParseOptions{File: opts.Scene}); err != nil {
		return fmt.Errorf("surfacetype: the rewritten scene does not validate: %w", err)
	}
	if err := mediaexr.WriteFile(opts.Scene, encoded); err != nil {
		return err
	}
	rep.Written = append(rep.Written, opts.Scene)
	return nil
}

// ---- NSGo Game ----
//
// A *.physics.yaml file is resource.PhysicsMaterial, which body3d's physicsMaterial names; it has dynamic and static friction, restitution and their combine modes, but no density or surface tag.

// NSGoPhysicsMaterial encodes s as the NSGo Game physics material (*.physics.yaml) kiln surfacetype -engine nsgo and kiln physprop -engine nsgo write.
func NSGoPhysicsMaterial(s SurfaceType) ([]byte, error) {
	f, sf, r := float32(s.Friction), float32(s.StaticFriction), float32(s.Restitution)
	return resource.Encode(&resource.PhysicsMaterial{Header: resource.NewHeader(resource.KindPhysicsMaterial), Name: s.Name, Friction: &f, StaticFriction: &sf, Restitution: &r, FrictionCombine: s.FrictionCombine, RestitutionCombine: s.BounceCombine})
}

// ---- Unity ----
//
// A .physicMaterial is a native PhysicMaterial asset (class ID 134) with the serialized fields dynamicFriction, staticFriction, bounciness, frictionCombine and bounceCombine, whose PhysicMaterialCombine values are Average 0, Minimum 1, Multiply 2, Maximum 3; see https://docs.unity3d.com/ScriptReference/PhysicsMaterial.html. The .meta gives it a guid derived from the surface name, so the mapping JSON can name it before Unity imports it.

var unityCombine = map[string]int{SurfaceCombineAverage: 0, SurfaceCombineMin: 1, SurfaceCombineMultiply: 2, SurfaceCombineMax: 3}

func unityPhysicMaterial(s SurfaceType) []byte {
	var b strings.Builder
	b.WriteString("%YAML 1.1\n%TAG !u! tag:unity3d.com,2011:\n--- !u!134 &13400000\nPhysicMaterial:\n")
	b.WriteString("  m_ObjectHideFlags: 0\n  m_CorrespondingSourceObject: {fileID: 0}\n  m_PrefabInstance: {fileID: 0}\n  m_PrefabAsset: {fileID: 0}\n")
	fmt.Fprintf(&b, "  m_Name: PM_%s\n", surfaceTitle(s.Name))
	fmt.Fprintf(&b, "  dynamicFriction: %s\n  staticFriction: %s\n  bounciness: %s\n", surfaceFloat(s.Friction), surfaceFloat(s.StaticFriction), surfaceFloat(s.Restitution))
	fmt.Fprintf(&b, "  frictionCombine: %d\n  bounceCombine: %d\n", unityCombine[s.FrictionCombine], unityCombine[s.BounceCombine])
	return []byte(b.String())
}

func unitySurfaceGUID(name string) string {
	sum := md5.Sum([]byte("kiln-surface\x00" + name))
	return hex.EncodeToString(sum[:])
}

func unityPhysicMaterialMeta(s SurfaceType) []byte {
	return fmt.Appendf(nil, "fileFormatVersion: 2\nguid: %s\nNativeFormatImporter:\n  externalObjects: {}\n  mainObjectFileID: 13400000\n  userData: \n  assetBundleName: \n  assetBundleVariant: \n", unitySurfaceGUID(s.Name))
}

// ---- Godot ----
//
// A PhysicsMaterial .tres has friction, bounce, rough (the rougher body's friction wins, for a max combine) and absorbent (bounce is subtracted, for a min combine); see https://docs.godotengine.org/en/stable/classes/class_physicsmaterial.html. Godot has no static friction, density or surface tag.

func godotPhysicsMaterial(s SurfaceType) []byte {
	return fmt.Appendf(nil, "[gd_resource type=\"PhysicsMaterial\" format=3]\n\n[resource]\nresource_name = %s\nfriction = %s\nrough = %t\nbounce = %s\nabsorbent = %t\n",
		TexJSONString(s.Name), surfaceFloat(s.Friction), s.FrictionCombine == SurfaceCombineMax, surfaceFloat(s.Restitution), s.BounceCombine == SurfaceCombineMin)
}

// ---- Unreal ----
//
// The script creates PhysicalMaterial assets with AssetTools.create_asset and PhysicalMaterialFactoryNew, sets friction, static_friction, restitution, density (g/cm³), surface_type (PhysicalSurface.SURFACE_TYPE1 to SURFACE_TYPE62, SURFACE_TYPE_DEFAULT) and the combine modes (FrictionCombineMode AVERAGE, MIN, MULTIPLY, MAX, with override_friction_combine_mode and override_restitution_combine_mode), assigns phys_material on the imported Material and MaterialInstanceConstant assets and on the body_setup of static meshes with UCX_ collision; see https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/PhysicalMaterial. Surface types are project settings ([/Script/Engine.PhysicsSettings] PhysicalSurfaces in DefaultEngine.ini) the Python API cannot add, so the script lists them for the user to add by hand; each surface keeps the number of its place in the surface set, so models processed apart agree.

var unrealCombine = map[string]string{SurfaceCombineAverage: "AVERAGE", SurfaceCombineMin: "MIN", SurfaceCombineMultiply: "MULTIPLY", SurfaceCombineMax: "MAX"}

func unrealSurfaceScript(rep *SurfaceTypeReport, types []SurfaceType) ([]byte, error) {
	number := map[string]int{}
	n := 0
	for _, t := range types {
		if t.Name != SurfaceDefault {
			n++
			number[t.Name] = n
		}
	}
	if n > 62 {
		return nil, fmt.Errorf("surfacetype: Unreal has 62 surface types and the set has %d besides default", n)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Physical materials for %s, written by kiln surfacetype.\n#\n", filepath.Base(rep.Output))
	b.WriteString("# Manual step: Unreal reads surface type names from project settings, which this script cannot add. Add these lines to Config/DefaultEngine.ini (or name them in Project Settings > Physics > Physical Surface) and restart the editor, then run this script (Tools > Execute Python Script) after importing the model.\n#\n")
	b.WriteString("# [/Script/Engine.PhysicsSettings]\n")
	for _, t := range types {
		if t.Name != SurfaceDefault {
			fmt.Fprintf(&b, "# +PhysicalSurfaces=(Type=SurfaceType%d,Name=\"%s\")\n", number[t.Name], surfaceTitle(t.Name))
		}
	}
	b.WriteString("import unreal\n\nROOT = \"/Game\"\nFOLDER = \"/Game/PhysicalMaterials\"\n\nSURFACES = {\n")
	for _, s := range rep.Surfaces {
		surface := "SURFACE_TYPE_DEFAULT"
		if s.Name != SurfaceDefault {
			surface = fmt.Sprintf("SURFACE_TYPE%d", number[s.Name])
		}
		fmt.Fprintf(&b, "    %s: {\n", TexJSONString(s.Name))
		fmt.Fprintf(&b, "        \"asset\": %s,\n", TexJSONString("PM_"+surfaceTitle(s.Name)))
		fmt.Fprintf(&b, "        \"surface_type\": unreal.PhysicalSurface.%s,\n", surface)
		fmt.Fprintf(&b, "        \"friction\": %s,\n        \"static_friction\": %s,\n        \"restitution\": %s,\n        \"density\": %s,\n",
			surfaceFloat(s.Friction), surfaceFloat(s.StaticFriction), surfaceFloat(s.Restitution), surfaceFloat(s.Density/1000))
		for _, c := range []struct{ key, mode string }{{"friction", s.FrictionCombine}, {"restitution", s.BounceCombine}} {
			if c.mode != SurfaceCombineAverage {
				fmt.Fprintf(&b, "        \"override_%s_combine_mode\": True,\n        \"%s_combine_mode\": unreal.FrictionCombineMode.%s,\n", c.key, c.key, unrealCombine[c.mode])
			}
		}
		b.WriteString("    },\n")
	}
	b.WriteString("}\n\n# Imported material name -> surface.\nMATERIALS = {\n")
	for _, m := range rep.Materials {
		if m.Name != "" {
			fmt.Fprintf(&b, "    %s: %s,\n", TexJSONString(m.Name), TexJSONString(m.Surface))
		}
	}
	b.WriteString("}\n\n# Static mesh name -> surface of its UCX_ simple collision.\nSTATIC_MESHES = {\n")
	meshes := map[string]string{}
	for _, c := range rep.Colliders {
		if m := unrealColliderName.FindStringSubmatch(c.Name); m != nil {
			if _, ok := meshes[m[2]]; !ok {
				meshes[m[2]] = c.Surface
			}
		}
	}
	for _, name := range SortedKeys(meshes) {
		fmt.Fprintf(&b, "    %s: %s,\n", TexJSONString(name), TexJSONString(meshes[name]))
	}
	b.WriteString(`}


def key(name):
    return "".join(c if c.isalnum() else "_" for c in name).lower()


def physical_materials():
    tools = unreal.AssetToolsHelpers.get_asset_tools()
    out = {}
    for name, props in SURFACES.items():
        path = FOLDER + "/" + props["asset"]
        if unreal.EditorAssetLibrary.does_asset_exist(path):
            pm = unreal.EditorAssetLibrary.load_asset(path)
        else:
            pm = tools.create_asset(props["asset"], FOLDER, unreal.PhysicalMaterial, unreal.PhysicalMaterialFactoryNew())
        for prop, value in props.items():
            if prop != "asset":
                pm.set_editor_property(prop, value)
        unreal.EditorAssetLibrary.save_loaded_asset(pm)
        out[name] = pm
    return out


def apply(root=ROOT):
    pms = physical_materials()
    materials = {key(k): v for k, v in MATERIALS.items()}
    meshes = {key(k): v for k, v in STATIC_MESHES.items()}
    changed = 0
    for path in unreal.EditorAssetLibrary.list_assets(root, recursive=True):
        name = key(path.rsplit("/", 1)[-1].split(".")[0])
        if name not in materials and name not in meshes:
            for prefix in ("mi_", "m_", "sm_"):
                if name.startswith(prefix) and (name[len(prefix):] in materials or name[len(prefix):] in meshes):
                    name = name[len(prefix):]
                    break
        if name not in materials and name not in meshes:
            continue
        asset = unreal.EditorAssetLibrary.load_asset(path)
        if isinstance(asset, (unreal.Material, unreal.MaterialInstanceConstant)) and name in materials:
            asset.set_editor_property("phys_material", pms[materials[name]])
        elif isinstance(asset, unreal.StaticMesh) and name in meshes:
            asset.get_editor_property("body_setup").set_editor_property("phys_material", pms[meshes[name]])
        else:
            continue
        unreal.EditorAssetLibrary.save_loaded_asset(asset)
        changed += 1
    unreal.log("kiln surfacetype: assigned physical materials to %d asset(s)" % changed)


apply()
`)
	return []byte(b.String()), nil
}
