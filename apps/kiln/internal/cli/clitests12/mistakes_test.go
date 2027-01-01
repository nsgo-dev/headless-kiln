package clitests12

import (
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestMistakes runs the mistakes agents make most: a key, value, unit or word of Blender, OpenSCAD or glTF in each authoring format, a flag by another tool's name, the wrong kind of file. Each answer has to name kiln's key, flag or command and show how it is written.
func TestMistakes(t *testing.T) {
	t.Chdir(t.TempDir())
	sculpt := func(primitive string) string { return "version: 1\nprimitives:\n  - {" + primitive + "}\n" }
	cad := func(part string) string { return "version: 1\nunits: mm\nparts:\n  - {" + part + "}\n" }
	scene := func(object string) string {
		return "version: 4\nlayers:\n  - name: world\n    space: world\n    objects:\n      - {id: cam, posZ: 5, camera: {fov: 40, current: true}}\n      - {" + object + "}\n"
	}
	if err := os.WriteFile("good.sculpt.yaml", []byte(sculpt("shape: sphere, radius: 0.3")), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		// file and src are the authoring file to write, "" when the mistake is in the call alone.
		file, src string
		// args is the call, words separated by spaces.
		args string
		want []string
	}{
		// Keys and words of other tools in a sculpt.
		{"a.sculpt.yaml", sculpt("type: sphere, radius: 0.3"), "check a.sculpt.yaml", []string{`unknown key "type"`, "write shape instead"}},
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 0.3, location: [0, 1, 0]"), "check a.sculpt.yaml", []string{"write pos: [x, y, z]"}},
		{"a.sculpt.yaml", sculpt("shape: sphere, r: 0.3"), "check a.sculpt.yaml", []string{"write radius instead"}},
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 0.3, colour: '#ffffff'"), "check a.sculpt.yaml", []string{"write color: '#rrggbb'"}},
		{"a.sculpt.yaml", sculpt("shape: uv_sphere, radius: 0.3"), "check a.sculpt.yaml", []string{"write shape: sphere"}},
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 0.3}\n  - {shape: sphere, radius: 0.1, op: difference"), "check a.sculpt.yaml", []string{"write op: subtract"}},
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 0.3, scale: [1, 2, 1]"), "check a.sculpt.yaml", []string{"write shape: ellipsoid, radii: [x, y, z]"}},
		{"a.sculpt.yaml", sculpt("shape: cylinder, radius: 0.3, height: 1"), "check a.sculpt.yaml", []string{"a capsule runs from a: [x, y, z] to b: [x, y, z]"}},
		{"a.sculpt.yaml", sculpt("shape: capsule, start: [0, 0, 0], end: [0, 1, 0], radius: 0.1"), "check a.sculpt.yaml", []string{"write a: [x, y, z] of a capsule", "write b: [x, y, z] of a capsule"}},
		{"a.sculpt.yaml", sculpt("shape: capsule, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1"), "check a.sculpt.yaml", []string{"write a: and b: for the ends of a capsule"}},
		{"a.sculpt.yaml", sculpt("shape: torus, major: 0.3, minor: 0.1"), "check a.sculpt.yaml", []string{"write radius instead", "write tubeRadius instead"}},
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 0.3, smooth: 0.1"), "check a.sculpt.yaml", []string{"write k instead"}},
		// Vectors, units and colours.
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 0.3, color: [1, 0, 0]"), "check a.sculpt.yaml", []string{"color must be text, not a list", "write color: '#ff0000'"}},
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 0.3, color: 0xff0000"), "check a.sculpt.yaml", []string{"write '#ff0000'"}},
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 0.3, pos: [0, 0.3]"), "check a.sculpt.yaml", []string{"pos must have 3 values, got 2", "write pos: [x, y, z]"}},
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 0.3, pos: 0 0.3 0"), "check a.sculpt.yaml", []string{"write pos: [0, 0.3, 0]"}},
		{"a.sculpt.yaml", sculpt("shape: box, size: 0.3"), "check a.sculpt.yaml", []string{"write size: [0.3, 0.3, 0.3]"}},
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 30cm"), "check a.sculpt.yaml", []string{`"30cm" has a unit and numbers take none: lengths are metres`}},
		{"a.sculpt.yaml", sculpt("shape: sphere, radius: 0.3, color: red"), "check a.sculpt.yaml", []string{"write '#ff0000'"}},
		{"a.sculpt.yaml", sculpt("shape: box, size: [0.3, 0.2, 0.1], rot: [0, 90, 0]"), "check a.sculpt.yaml", []string{"more than a full turn; rot is in radians", "write rot: [0, 1.5708, 0]"}},
		{"a.cad.yaml", cad("shape: box, size: [10, 5, 2], rot: [0, 90, 0]"), "check a.cad.yaml", []string{"rot is in radians", "write rotDeg: [0, 90, 0]"}},
		// OpenSCAD and Blender words in a CAD file.
		{"a.cad.yaml", cad("name: base, cube: [10, 5, 2]"), "check a.cad.yaml", []string{"write primitive: box, size: [width, height, depth]"}},
		{"a.cad.yaml", cad("shape: box, size: [10, 5, 2], translate: [1, 0, 0]"), "check a.cad.yaml", []string{"write pos: [x, y, z]"}},
		{"a.cad.yaml", cad("type: cylinder, radius: 3, height: 4"), "check a.cad.yaml", []string{"write shape instead"}},
		{"a.cad.yaml", cad("shape: cylinder, diameter: 3, height: 4, $fn: 32"), "check a.cad.yaml", []string{"write radius, half the diameter", "write segments instead"}},
		{"a.cad.yaml", cad("shape: box, size: [10, 5, 2], rotation: [90, 0, 0]"), "check a.cad.yaml", []string{"rotDeg: [x, y, z] in degrees"}},
		{"a.cad.yaml", cad("shape: box, size: [10, 5, 2], bevel: 1"), "check a.cad.yaml", []string{"write ops: [{op: bevel, edges: sharp, width: 1"}},
		{"a.cad.yaml", cad("shape: box, size: [10, 5, 2], ops: [{op: difference, part: {shape: sphere, radius: 1}}]"), "check a.cad.yaml", []string{"write op: subtract"}},
		{"a.cad.yaml", cad("shape: box, size: [10, 5, 2], ops: [{op: subtract, part: hole}]"), "check a.cad.yaml", []string{"part: {primitive: cylinder, radius: 2, height: 9}"}},
		{"a.cad.yaml", cad("shape: cuboid, size: [10, 5, 2]"), "check a.cad.yaml", []string{"write primitive: box"}},
		{"a.cad.yaml", cad("shape: box, size: [10mm, 5, 2]"), "check a.cad.yaml", []string{`"10mm" has a unit`, "units:"}},
		// glTF, Blender and three.js words in a scene.
		{"a.scene.yaml", scene("id: ball, mesh: sphere, position: [0, 1, 0]"), "check a.scene.yaml", []string{"write x, y and posZ, each a number"}},
		{"a.scene.yaml", scene("id: ball, mesh: sphere, scale: 2"), "check a.scene.yaml", []string{"write scaleX, scaleY and scaleZ"}},
		{"a.scene.yaml", scene("id: ball, mesh: sphere, color: '#c0392b'"), "check a.scene.yaml", []string{"write tint: '#rrggbb'"}},
		{"a.scene.yaml", scene("id: ball, mesh: cube"), "check a.scene.yaml", []string{"write mesh: box"}},
		{"a.scene.yaml", scene("id: sun, light: {type: directional, energy: 3}"), "check a.scene.yaml", []string{"write kind instead", "write intensity instead"}},
		{"a.scene.yaml", scene("id: sun, light: {kind: sun}"), "check a.scene.yaml", []string{"write kind: directional"}},
		{"a.scene.yaml", scene("id: ball, mesh: sphere, rotY: 90"), "check a.scene.yaml", []string{"rotY: 1.5708"}},
		{"a.scene.yaml", scene("id: ball, mesh: sphere, rotY: 45deg"), "check a.scene.yaml", []string{"write rotY: 0.7854, the same in radians"}},
		{"a.scene.yaml", scene("id: ball, mesh: sphere, material: {color: red}"), "check a.scene.yaml", []string{"write material: <file>.material.yaml", "tint: '#rrggbb'"}},
		{"a.scene.yaml", scene("id: ball, mesh: sphere, z: 2"), "check a.scene.yaml", []string{"posZ: 2"}},
		{"a.scene.yaml", "version: 4\nobjects:\n  - {id: ball, mesh: sphere}\n", "check a.scene.yaml", []string{"write layers: [{name: world, space: world, objects: [...]}]"}},
		// The other formats.
		{"a.assembly.yaml", "version: 1\nparts:\n  - {name: body, file: body.glb}\n", "assemble a.assembly.yaml", []string{"write id instead", "sculpt: <file>.sculpt.yaml, cad: <file>.cad.yaml or model: <file>.glb"}},
		{"a.texture.yaml", "version: 1\nresolution: 512\nlayers:\n  - {type: noise, color1: '#ffffff'}\n", "texture a.texture.yaml", []string{"write size instead", "write pattern instead", "write color: '#rrggbb'"}},
		{"a.texture.yaml", "version: 1\nlayers:\n  - {pattern: simplex}\n", "texture a.texture.yaml", []string{"write pattern: perlin"}},
		// Flags by the names other tools give them.
		{"", "", "sculpt good.sculpt.yaml -output a.glb", []string{"did you mean -o?"}},
		{"", "", "render good.sculpt.yaml -samples 32", []string{"did you mean -spp"}},
		{"", "", "render good.sculpt.yaml -width 640", []string{"-size 640x360"}},
		{"", "", "render good.sculpt.yaml -size 640,480", []string{"such as 512 or 960x540"}},
		{"", "", "render good.sculpt.yaml -angle 45", []string{"-orbit 30,15"}},
		{"", "", "render good.sculpt.yaml -engine cycles", []string{"-renderer", "pathtrace"}},
		{"", "", "sculpt good.sculpt.yaml -render a.png", []string{"did you mean -preview"}},
		{"", "", "sculpt good.sculpt.yaml -tris 5000", []string{"did you mean -target-tris?"}},
		{"", "", "export good.glb -format fbx", []string{"-o model.fbx"}},
		{"", "", "export good.glb -o a.gltf -scale 100", []string{"kiln pivot in.glb -scale 2 -o out.glb"}},
		{"", "", "turntable good.sculpt.yaml -duration 2", []string{"-frames"}},
		{"", "", "turntable good.sculpt.yaml -count 8", []string{"did you mean -frames?"}},
		{"", "", "views good.sculpt.yaml -angles front,back", []string{"did you mean -views?"}},
		{"", "", "mesh good.glb -subdivision 1 -o a.glb", []string{"did you mean -subdivide?"}},
		{"", "", "rig good.glb -type biped -o a.glb", []string{"did you mean -template?"}},
		{"", "", "inspect good.glb -verbose", []string{"-full prints every finding"}},
		// The wrong file, order or command.
		{"", "", "sculpt good.sculpt.yaml -o a.xyz", []string{"must end with .glb"}},
		{"", "", "cad good.sculpt.yaml", []string{"run kiln sculpt good.sculpt.yaml"}},
		{"", "", "meshdecimate good.sculpt.yaml -ratio 0.5 -o low.glb", []string{"kiln sculpt good.sculpt.yaml -o good.glb"}},
		{"", "", "export good.glb a.fbx", []string{"kiln export good.glb -o a.fbx"}},
		{"", "", "clip good.glb walk", []string{"kiln clip walk good.glb"}},
		{"", "", "build good.sculpt.yaml", []string{"did you mean kiln sculpt?"}},
		{"", "", "info good.glb", []string{"did you mean kiln inspect?"}},
		{"", "", "simplify good.glb", []string{"kiln mesh good.glb -target-tris 15000 -o small.glb"}},
		{"", "", "inspect god.sculpt.yaml", []string{"there is good.sculpt.yaml"}},
		{"", "", "remesh good.glb -o a.glb", []string{"good.glb was not built: build it with kiln sculpt good.sculpt.yaml -o good.glb"}},
		{"", "", "texture -auto built/good.glb", []string{"built/good.glb was not built: build it with kiln sculpt good.sculpt.yaml -o built/good.glb"}},
		{"a.scene.yaml", scene("id: ball, model: built/good.glb"), "check a.scene.yaml", []string{`"built/good.glb" was not built`, "build it with kiln sculpt good.sculpt.yaml -o built"}},
		{"", "", "union good.glb good.glb -o a.glb", []string{"did you mean kiln boolean?"}},
		{"", "", "spec sculpts", []string{"did you mean sculpt?"}},
	} {
		if tc.file != "" {
			if err := os.WriteFile(tc.file, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		code, stdout, stderr := clitest1.RunCapture(t, strings.Fields(tc.args)...)
		out := stdout + stderr
		if code == clicore.ExitOK && !strings.Contains(out, "warning") {
			t.Errorf("kiln %s took\n%s", tc.args, tc.src)
		}
		for _, want := range tc.want {
			if !strings.Contains(out, want) {
				t.Errorf("kiln %s\n%s\nlacks %q:\n%s", tc.args, tc.src, want, out)
			}
		}
		if len(out) > 1500 {
			t.Errorf("kiln %s: %d bytes for one mistake:\n%s", tc.args, len(out), out)
		}
	}
}
