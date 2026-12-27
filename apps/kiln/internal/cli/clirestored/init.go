package clirestored

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var InitCommand = &cliassemble2.Command{
	Name:    "init",
	Args:    "[dir]",
	Summary: "Scaffold a game asset project: a ready-to-render character, prop or scene template with materials (the character of rigid parts without a skeleton, with looping animations), a sculpt template (*.sculpt.yaml), a skinned template (a boned sculpt, its scene and a walk cutscene posing its joints), a cad template (*.cad.yaml), or an assembly template (*.assembly.yaml) of a sculpt and a CAD part",
	Define:  defineInit,
}

// initResult is the JSON document of kiln init. Scene is the main scene file; Sculpt, CAD and Assembly are the non-scene authoring files written by the sculpt and skinned, cad and assembly templates (feeding kiln sculpt, kiln cad and kiln assemble respectively). The skinned template writes both a Sculpt and the Scene that loads the model kiln sculpt builds from it.
type InitResult struct {
	clicore.JSONResult
	Dir      string   `json:"dir"`
	Template string   `json:"template"`
	Scene    string   `json:"scene,omitempty"`
	Sculpt   string   `json:"sculpt,omitempty"`
	CAD      string   `json:"cad,omitempty"`
	Assembly string   `json:"assembly,omitempty"`
	Anims    []string `json:"anims,omitempty"`
	Files    []string `json:"files"`
}

func defineInit(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		tmpl   string
		force  bool
		asJSON bool
	)
	fs.StringVar(&tmpl, "template", "character", "project `template`: character (of rigid parts, no skeleton, with idle and walk loops; for a skinned one take skinned, or give a model a skeleton with kiln rig), prop (grounded hard-surface prop), scene (multi-camera game diorama), sculpt (SDF organic creature template), skinned (boned sculpt with a scene and a walk cutscene: build rig.glb with kiln sculpt rig.sculpt.yaml -o rig.glb, then check -anim walk.cutscene.yaml), cad (parametric polyhedral hard-surface template) or assembly (sculpt body and CAD part with procedural PBR materials, for kiln assemble)")
	fs.BoolVar(&force, "force", false, "overwrite existing files in the target directory")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("init takes at most one target directory, got %d arguments", len(args))
		}
		dir := "."
		if len(args) == 1 {
			dir = args[0]
		}
		tmpl = strings.ToLower(strings.TrimSpace(tmpl))
		files, mainScene, anims, err := TemplateFiles(tmpl)
		if err != nil {
			return clicore.Usagef("-template: %v", err)
		}

		// Refuse to clobber existing files unless -force is set.
		keys := make([]string, 0, len(files))
		for k := range files {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if !force {
			for _, rel := range keys {
				p := filepath.Join(dir, rel)
				if _, serr := os.Stat(p); serr == nil {
					return fmt.Errorf("%s already exists (pass -force to overwrite)", p)
				}
			}
		}

		written := make([]string, 0, len(keys))
		for _, rel := range keys {
			p := filepath.Join(dir, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(p, []byte(files[rel]), 0o644); err != nil {
				return err
			}
			written = append(written, p)
		}
		var fullAnims []string
		for _, an := range anims {
			fullAnims = append(fullAnims, filepath.Join(dir, an))
		}
		doc := InitResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "init"},
			Dir:        dir,
			Template:   tmpl,
			Anims:      fullAnims,
			Files:      written,
		}
		switch {
		case strings.HasSuffix(mainScene, ".sculpt.yaml"):
			doc.Sculpt = filepath.Join(dir, mainScene)
			for _, rel := range keys {
				if strings.HasSuffix(rel, ".scene.yaml") {
					doc.Scene = filepath.Join(dir, rel)
				}
			}
		case strings.HasSuffix(mainScene, ".cad.yaml"):
			doc.CAD = filepath.Join(dir, mainScene)
		case strings.HasSuffix(mainScene, ".assembly.yaml"):
			doc.Assembly = filepath.Join(dir, mainScene)
		default:
			doc.Scene = filepath.Join(dir, mainScene)
		}
		if !asJSON {
			for _, p := range written {
				fmt.Fprintln(a.Stdout, p)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func TemplateFiles(tmpl string) (files map[string]string, mainScene string, anims []string, err error) {
	switch tmpl {
	case "character":
		return map[string]string{
			"materials/body.material.yaml": `type: material
version: 1
name: Body
baseColor: '#3b6ea5'
roughness: 0.55
metallic: 0.05
`,
			"materials/accent.material.yaml": `type: material
version: 1
name: Accent
baseColor: '#e07a38'
roughness: 0.4
metallic: 0.15
`,
			"character.scene.yaml": `version: 4
name: Character
environment:
  sky:
    kind: gradient
  ambientIntensity: 0.35
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.1
        posZ: 3.6
        rotX: -0.07
        camera:
          fov: 40
          current: true
      - id: key_light
        "y": 5
        rotX: -0.75
        rotY: 0.55
        light:
          kind: directional
          color: '#fff4e6'
          intensity: 2.2
          shadows: true
      - id: fill_light
        "y": 3
        rotX: -0.35
        rotY: -0.85
        light:
          kind: directional
          color: '#c8dcff'
          intensity: 0.8
      - id: root
        children:
          - id: hips
            "y": 0.8
            children:
              - id: pelvis
                material: materials/accent.material.yaml
                csg:
                  shape: box
                  size: [0.38, 0.16, 0.24]
              - id: hip_l
                x: -0.11
                "y": -0.04
                children:
                  - id: leg_l
                    "y": -0.38
                    material: materials/body.material.yaml
                    csg:
                      shape: box
                      size: [0.14, 0.76, 0.16]
              - id: hip_r
                x: 0.11
                "y": -0.04
                children:
                  - id: leg_r
                    "y": -0.38
                    material: materials/body.material.yaml
                    csg:
                      shape: box
                      size: [0.14, 0.76, 0.16]
              - id: torso
                "y": 0.08
                children:
                  - id: chest
                    "y": 0.24
                    material: materials/body.material.yaml
                    csg:
                      shape: box
                      size: [0.44, 0.52, 0.26]
                  - id: head
                    "y": 0.64
                    material: materials/accent.material.yaml
                    csg:
                      shape: sphere
                      radius: 0.17
                      segments: 20
                      rings: 14
                  - id: shoulder_l
                    x: -0.28
                    "y": 0.44
                    children:
                      - id: arm_l
                        "y": -0.26
                        material: materials/accent.material.yaml
                        csg:
                          shape: box
                          size: [0.12, 0.56, 0.14]
                  - id: shoulder_r
                    x: 0.28
                    "y": 0.44
                    children:
                      - id: arm_r
                        "y": -0.26
                        material: materials/accent.material.yaml
                        csg:
                          shape: box
                          size: [0.12, 0.56, 0.14]
`,
			"idle.cutscene.yaml": `version: 2
kind: timeline
scene: character.scene.yaml
length: 1s
tracks:
  - id: torso_breath
    kind: animation
    target: torso
    clips:
      - start: 0s
        duration: 1s
        animation: idle_torso.animation.yaml
`,
			"idle_torso.animation.yaml": `type: animation
version: 1
length: 1
tracks:
  - property: rotX
    keys:
      - {time: 0, value: 0}
      - {time: 0.5, value: 0.06}
      - {time: 1, value: 0}
`,
			"walk.cutscene.yaml": `version: 2
kind: timeline
scene: character.scene.yaml
length: 1s
tracks:
  - id: leg_l_swing
    kind: animation
    target: hip_l
    clips:
      - start: 0s
        duration: 1s
        animation: walk_swing_a.animation.yaml
  - id: leg_r_swing
    kind: animation
    target: hip_r
    clips:
      - start: 0s
        duration: 1s
        animation: walk_swing_b.animation.yaml
  - id: arm_l_swing
    kind: animation
    target: shoulder_l
    clips:
      - start: 0s
        duration: 1s
        animation: walk_swing_b.animation.yaml
  - id: arm_r_swing
    kind: animation
    target: shoulder_r
    clips:
      - start: 0s
        duration: 1s
        animation: walk_swing_a.animation.yaml
`,
			"walk_swing_a.animation.yaml": `type: animation
version: 1
length: 1
tracks:
  - property: rotX
    keys:
      - {time: 0, value: 0}
      - {time: 0.25, value: 0.52}
      - {time: 0.75, value: -0.52}
      - {time: 1, value: 0}
`,
			"walk_swing_b.animation.yaml": `type: animation
version: 1
length: 1
tracks:
  - property: rotX
    keys:
      - {time: 0, value: 0}
      - {time: 0.25, value: -0.52}
      - {time: 0.75, value: 0.52}
      - {time: 1, value: 0}
`,
		}, "character.scene.yaml", []string{"idle.cutscene.yaml", "walk.cutscene.yaml"}, nil

	case "prop":
		return map[string]string{
			"materials/metal.material.yaml": `type: material
version: 1
name: BrushedMetal
baseColor: '#7a8a99'
roughness: 0.35
metallic: 0.75
`,
			"prop.scene.yaml": `version: 4
name: Prop
environment:
  sky:
    kind: gradient
  ambientIntensity: 0.35
layers:
  - name: main
    objects:
      - id: cam
        x: 1.4
        "y": 1.15
        posZ: 1.9
        rotX: -0.35
        rotY: 0.62
        camera:
          fov: 40
          current: true
      - id: key_light
        "y": 5
        rotX: -0.75
        rotY: 0.55
        light:
          kind: directional
          color: '#fff4e6'
          intensity: 2.4
          shadows: true
      - id: fill_light
        "y": 3
        rotX: -0.35
        rotY: -0.85
        light:
          kind: directional
          color: '#c8dcff'
          intensity: 0.9
      - id: crate
        "y": 0.4
        material: materials/metal.material.yaml
        csg:
          op: union
        children:
          - id: body
            csg:
              shape: box
              size: [0.8, 0.8, 0.8]
          - id: lid
            "y": 0.42
            csg:
              shape: box
              size: [0.86, 0.1, 0.86]
`,
		}, "prop.scene.yaml", nil, nil

	case "scene":
		return map[string]string{
			"materials/ground.material.yaml": `type: material
version: 1
name: Ground
baseColor: '#5c6670'
roughness: 0.85
`,
			"materials/accent.material.yaml": `type: material
version: 1
name: Accent
baseColor: '#d96b38'
roughness: 0.45
metallic: 0.2
`,
			"scene.scene.yaml": `version: 4
name: Diorama
environment:
  sky:
    kind: gradient
  ambientIntensity: 0.35
layers:
  - name: main
    objects:
      - id: cam_hero
        x: 2.4
        "y": 1.7
        posZ: 3.4
        rotX: -0.32
        rotY: 0.62
        camera:
          fov: 42
          current: true
      - id: cam_overview
        x: -3.2
        "y": 2.8
        posZ: 3.2
        rotX: -0.55
        rotY: -0.78
        camera:
          fov: 45
      - id: sun
        "y": 6
        rotX: -0.8
        rotY: 0.55
        light:
          kind: directional
          color: '#fff4e6'
          intensity: 2.4
          shadows: true
      - id: ground
        scaleX: 6
        scaleZ: 6
        mesh: plane
        material: materials/ground.material.yaml
      - id: plinth
        "y": 0.15
        material: materials/ground.material.yaml
        csg:
          shape: cylinder
          radius: 0.75
          height: 0.3
          segments: 24
      - id: totem
        "y": 0.75
        material: materials/accent.material.yaml
        csg:
          shape: box
          size: [0.5, 0.9, 0.5]
`,
		}, "scene.scene.yaml", nil, nil

	case "sculpt":
		return map[string]string{
			"creature.sculpt.yaml": `# A starting creature; every key is explained in the sculpt chapter of the authoring guide: https://nsgo.dev/kiln/docs/authoring/#sculpt-files
version: 1
name: creature
# About 1 cm voxels, so the horn tips and the scale pattern each span at least two.
resolution: 160
smoothness: 0.06
mirror: x
color: '#5f8a5a'
roughness: 0.6
materials:
  - {name: belly, color: '#d9c48f', roughness: 0.75}
  - {name: horn, color: '#ece0c4', roughness: 0.35}
  - {name: eye, color: '#14110f', roughness: 0.1}
groups:
  # Surface detail: the skin's parts blend into one surface that carries scales.
  - name: scales
    detail:
      - {type: voronoi, amplitude: 0.004, scale: 0.045}
  # Separate shells: each overlapping thin fin is a closed surface of its own at its own resolution, so the fins never weld.
  - name: frill
    surface: separate
    shells: member
    resolution: 96
primitives:
  - {name: body, group: scales, shape: ellipsoid, pos: [0, 0.62, 0], radii: [0.24, 0.32, 0.22], rot: [0.15, 0, 0]}
  - name: tail
    group: scales
    shape: tube
    points:
      - {pos: [0, 0.5, -0.12], radius: 0.13}
      - {pos: [0, 0.3, -0.45], radius: 0.08}
      - {pos: [0, 0.22, -0.75], radius: 0.04}
      - {pos: [0, 0.28, -0.95], radius: 0.012}
  - name: leg
    group: scales
    shape: tube
    points:
      - {pos: [0.14, 0.45, 0], radius: 0.11}
      - {pos: [0.19, 0.25, 0.08], radius: 0.075}
      - {pos: [0.17, 0.08, -0.02], radius: 0.055}
  - {name: foot, group: scales, shape: ellipsoid, pos: [0.17, 0.045, 0.06], radii: [0.08, 0.045, 0.13]}
  - name: arm
    group: scales
    shape: tube
    points:
      - {pos: [0.2, 0.82, 0.05], radius: 0.065}
      - {pos: [0.31, 0.63, 0.12], radius: 0.05}
      - {pos: [0.29, 0.47, 0.22], radius: 0.04}
  # Paint colours the surface inside its shape without moving it; colorBlend sets how wide its material edge is.
  - {name: belly, shape: ellipsoid, op: paint, material: belly, colorBlend: 0.015, pos: [0, 0.58, 0.12], radii: [0.17, 0.27, 0.14]}
  - {name: head, shape: ellipsoid, pos: [0, 1.04, 0.07], radii: [0.17, 0.15, 0.18], k: 0.08}
  - {name: snout, shape: ellipsoid, pos: [0, 0.99, 0.25], radii: [0.1, 0.08, 0.13], k: 0.05}
  # A colorBlend narrower than k keeps a smooth join with a crisp material edge.
  - {name: eye, shape: sphere, material: eye, k: 0.015, colorBlend: 0, pos: [0.1, 1.08, 0.19], radius: 0.04}
  # Crisp edges: sharp with k: 0 keeps a hard crease where the horn meets the head.
  - {name: horn, shape: tube, material: horn, k: 0, sharp: true, from: [0.08, 1.15, 0.02], dir: [0.3, 0.7, -0.7], length: 0.2, bend: [0, 0.05, 0], radius: [[0, 0.035], [1, 0.011]]}
  - name: fin
    group: frill
    shape: tube
    from: [0.13, 1.07, -0.02]
    dir: [0.55, 0.1, -0.8]
    length: 0.22
    section: ellipse
    radius: [[0, 0.012], [1, 0.004]]
    width: [[0, 0.03], [0.6, 0.035], [1, 0]]
    up: [0.8, 0, 0.55]
    repeat: {count: 3, rot: [-0.8, 0, 0], pivot: [0.13, 1.07, -0.02]}
`,
		}, "creature.sculpt.yaml", nil, nil

	case "skinned":
		return map[string]string{
			// The joints are the sculpt's bones; orient: bone turns each so a positive rotX swings the limb forward.
			"rig.sculpt.yaml": `version: 1
name: rig
resolution: 64
smoothness: 0.04
skinBlend: 0.06
mirror: x
color: '#7c9cb8'
roughness: 0.55
bones:
  - {name: pelvis, head: [0, 0.92, 0], tail: [0, 1.12, 0], orient: bone}
  - {name: spine, parent: pelvis, head: [0, 1.12, 0], tail: [0, 1.46, 0], orient: bone}
  - {name: head, parent: spine, head: [0, 1.46, 0], tail: [0, 1.74, 0], orient: bone}
  - {name: upperarm_l, parent: spine, head: [0.2, 1.4, 0], tail: [0.26, 1.06, 0], orient: bone}
  - {name: upperarm_r, parent: spine, head: [-0.2, 1.4, 0], tail: [-0.26, 1.06, 0], orient: bone}
  - {name: thigh_l, parent: pelvis, head: [0.1, 0.9, 0], tail: [0.1, 0.5, 0.02], orient: bone}
  - {name: shin_l, parent: thigh_l, head: [0.1, 0.5, 0.02], tail: [0.1, 0.09, 0], orient: bone}
  - {name: foot_l, parent: shin_l, head: [0.1, 0.09, 0], tail: [0.1, 0.03, 0.16], orient: bone}
  - {name: thigh_r, parent: pelvis, head: [-0.1, 0.9, 0], tail: [-0.1, 0.5, 0.02], orient: bone}
  - {name: shin_r, parent: thigh_r, head: [-0.1, 0.5, 0.02], tail: [-0.1, 0.09, 0], orient: bone}
  - {name: foot_r, parent: shin_r, head: [-0.1, 0.09, 0], tail: [-0.1, 0.03, 0.16], orient: bone}
primitives:
  - {shape: ellipsoid, pos: [0, 0.98, 0], radii: [0.17, 0.12, 0.12], bone: pelvis}
  - {shape: capsule, a: [0, 1.1, 0], b: [0, 1.38, 0], radius: 0.15, radiusB: 0.17, k: 0.06, bone: spine}
  - {shape: sphere, pos: [0, 1.6, 0.01], radius: 0.13, k: 0.04, bone: head}
  - {shape: capsule, a: [0.2, 1.38, 0], b: [0.26, 1.06, 0], radius: 0.055, radiusB: 0.045, k: 0.03, bone: upperarm_l, mirrorBone: upperarm_r}
  - {shape: capsule, a: [0.1, 0.9, 0], b: [0.1, 0.5, 0.02], radius: 0.075, radiusB: 0.06, k: 0.04, bone: thigh_l, mirrorBone: thigh_r}
  - {shape: capsule, a: [0.1, 0.5, 0.02], b: [0.1, 0.09, 0], radius: 0.06, radiusB: 0.045, k: 0.03, bone: shin_l, mirrorBone: shin_r}
  - {shape: ellipsoid, pos: [0.1, 0.04, 0.05], radii: [0.05, 0.04, 0.11], k: 0.02, bone: foot_l, mirrorBone: foot_r}
`,
			"skinned.scene.yaml": `version: 4
name: Skinned
environment:
  sky:
    kind: gradient
  ambientIntensity: 0.35
layers:
  - name: main
    objects:
      - id: cam
        x: 1.6
        "y": 1.1
        posZ: 2.6
        rotX: -0.1
        rotY: 0.55
        camera:
          fov: 40
          current: true
      - id: key_light
        "y": 5
        rotX: -0.75
        rotY: 0.55
        light:
          kind: directional
          color: '#fff4e6'
          intensity: 2.2
          shadows: true
      - id: ground
        scaleX: 4
        scaleZ: 4
        mesh: plane
      - id: hero
        model: rig.glb
`,
			// Tracks name the model's joints by node path, <object>/<bone>; the ik pole is a world point in front of the knee.
			"walk.cutscene.yaml": `version: 2
kind: timeline
scene: skinned.scene.yaml
length: 1s
tracks:
  - id: thigh_l_swing
    kind: animation
    target: hero/thigh_l
    clips:
      - {start: 0s, duration: 1s, animation: swing.animation.yaml}
  - id: arm_r_swing
    kind: animation
    target: hero/upperarm_r
    clips:
      - {start: 0s, duration: 1s, animation: swing.animation.yaml}
  - id: leg_r
    kind: ik
    upper: hero/thigh_r
    lower: hero/shin_r
    end: hero/foot_r
    clips:
      - {start: 0s, duration: 1s, targetPos: [-0.1, 0.22, 0.18], pole: [-0.1, 0.6, 1]}
`,
			"swing.animation.yaml": `type: animation
version: 1
length: 1
tracks:
  - property: rotX
    keys:
      - {time: 0, value: 0}
      - {time: 0.25, value: 0.5}
      - {time: 0.75, value: -0.5}
      - {time: 1, value: 0}
`,
		}, "rig.sculpt.yaml", []string{"walk.cutscene.yaml"}, nil

	case "cad":
		return map[string]string{
			"part.cad.yaml": `version: 1
name: flange_gear
units: mm
params:
  plate_w: 80
  plate_d: 80
  plate_h: 8
  boss_r: 18
  bore_r: 8
  bolt_r: 3
  bolt_ring_r: 28
materials:
  steel:
    color: '#8e99a4'
    roughness: 0.35
    metallic: 0.85
  brass:
    color: '#c9a24b'
    roughness: 0.3
    metallic: 0.9
templates:
  bolt:
    params:
      r: 3
      h: 6
    parts:
      - name: head
        primitive: cylinder
        radius: r * 1.6
        height: h
        segments: 6
parts:
  - name: base
    material: steel
    primitive: box
    size: [plate_w, plate_h, plate_d]
    align:
      y: {anchor: min, to: 0}
  - name: hub
    material: steel
    primitive: pipe
    outerRadius: boss_r
    innerRadius: bore_r
    height: 16
    segments: 32
    on: base
    align:
      target: base
      x: center
      z: center
  - name: gear_ring
    material: brass
    primitive: gear
    teeth: 16
    module: 2.5
    thickness: 8
    boreRadius: bore_r
    on: hub
    align:
      target: hub
      x: center
      z: center
  - name: bolts
    material: brass
    use: bolt
    with:
      r: bolt_r
      h: 5
    on: base
    pattern:
      kind: radial
      count: 4
      radius: bolt_ring_r
      startAngleDeg: 45
`,
		}, "part.cad.yaml", nil, nil

	case "assembly":
		return map[string]string{
			"robot.assembly.yaml": `version: 1
name: robot
materials:
  shell: {preset: painted-metal, color: '#d9822b', edgeWear: 0.5, size: 256}
  steel: {preset: brushed-metal, size: 256}
parts:
  - {id: body, sculpt: body.sculpt.yaml, material: shell}
  - {id: antenna, cad: antenna.cad.yaml, pos: [0, 1.1, 0], material: steel}
`,
			"body.sculpt.yaml": `version: 1
name: body
resolution: 40
smoothness: 0.06
mirror: x
color: '#d9822b'
roughness: 0.5
primitives:
  - shape: box
    pos: [0, 0.55, 0]
    size: [0.5, 0.6, 0.36]
    round: 0.08
  - shape: sphere
    pos: [0, 0.98, 0]
    radius: 0.16
    k: 0.05
  - shape: capsule
    a: [0.3, 0.7, 0]
    b: [0.36, 0.38, 0.04]
    radius: 0.07
    k: 0.04
  - shape: capsule
    a: [0.13, 0.28, 0]
    b: [0.14, 0.02, 0]
    radius: 0.08
    k: 0.04
`,
			"antenna.cad.yaml": `version: 1
name: antenna
units: mm
parts:
  - name: mast
    primitive: cylinder
    radius: 8
    height: 180
    segments: 16
    align:
      y: {anchor: min, to: 0}
  - name: tip
    primitive: sphere
    radius: 24
    on: mast
`,
		}, "robot.assembly.yaml", nil, nil

	default:
		return nil, "", nil, fmt.Errorf("unknown template %q (want character, prop, scene, sculpt, skinned, cad or assembly)", tmpl)
	}
}
