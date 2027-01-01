package clitests15

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// nodeRun is one run of a command that edits a model: args follow its name, split at spaces, with CRATE or HERO for the input model (modelNodesFixture), GLTF for the crate as a .gltf, DIR for a folder holding box.glb, sound.wav and the like, and the output added.
type nodeRun struct {
	args string
	// out is the flag that names the model written, -o when empty.
	out string
	// adds matches the paths of the nodes the command adds on purpose, and why says what they are.
	adds, why string
	// moves is set when the command moves or scales nodes on purpose, cameras and lights with them.
	moves bool
	// rigid says why the command leaves out the skins, which its output must say too.
	rigid string
	// drops says why the command leaves out the clips, which its output must say too.
	drops string
	// clips says why the clips it writes are not the input's.
	clips string
	// once is set when the command refuses, or makes nothing more of, a model it already wrote.
	once bool
}

// nodeRuns are the commands that edit a model and write it to a .glb, each with the runs that make it do its work.
var nodeRuns = map[string][]nodeRun{
	"animadd":       {{args: "CRATE"}},
	"animbreakdown": {{args: "CRATE -t 0.5"}},
	"animclamp":     {{args: "CRATE -max-rot 40"}},
	"animcompress":  {{args: "CRATE"}},
	"animconcat":    {{args: "CRATE -clips open,open"}},
	"animcopy":      {{args: "CRATE"}},
	"animfilter":    {{args: "CRATE"}, {args: "CRATE -collapse-constant"}},
	"animloop":      {{args: "CRATE"}},
	"animmerge":     {{args: "CRATE DIR/crate.glb"}},
	"animmirror":    {{args: "CRATE"}},
	"animoffset":    {{args: "-phase 0.5 CRATE"}},
	"animpose":      {{args: "CRATE", once: true}},
	"animprop":      {{args: "CRATE"}},
	"animpropagate": {{args: "CRATE -mode next -t 0"}},
	"animquatfix":   {{args: "CRATE"}},
	"animrename":    {{args: "CRATE"}},
	"animresample":  {{args: "CRATE"}},
	"animreverse":   {{args: "CRATE"}},
	"animscale":     {{args: "-rot-scale 0.5 CRATE"}},
	"animshift":     {{args: "-tx 0.1 CRATE"}},
	"animsmooth":    {{args: "CRATE"}},
	"animsnap":      {{args: "CRATE"}},
	"animspeed":     {{args: "CRATE"}},
	"animsplit":     {{args: "CRATE -ranges a:0-0.5", once: true, clips: "its clips are the ranges"}},
	"animstagger":   {{args: "CRATE"}},
	"animtrim":      {{args: "CRATE"}},
	"atlas":         {{args: "CRATE"}},
	"bbone":         {{args: "HERO -joints spine", adds: `/spine\.bbone\.\d+$`, why: "the bones of the segments", once: true}},
	"audiobake":     {{args: "CRATE -sound DIR/sound.wav -target lid/translation.y"}, {args: "CRATE -signal band -sound DIR/sound.wav -target lid/translation.y"}},
	"cardfit":       {{args: "CRATE"}, {args: "HERO"}},
	"dynpaint":      {{args: "-canvas CRATE -path 0,1,0;0.1,1,0 -format vertex"}},
	"gridfill":      {{args: "HERO", once: true}},
	"ikchain":       {{args: "HERO -clip wave -ik tip=spine;target=0,3,1"}},
	"matanim":       {{args: "CRATE -key material:iron.roughnessFactor=0:0.1;1:0.9"}},
	"meshbridge":    {{args: "HERO", once: true}},
	"morph":         {{args: "CRATE -pack damage", once: true}},
	"occluder":      {{args: "CRATE -min-size 0.1", adds: `occluder`, why: "the occlusion mesh", once: true}},
	"project":       {{args: "CRATE -view front=DIR/front.png"}},
	"texture":       {{args: "CRATE", once: true}, {args: "HERO", once: true}},
	"trim":          {{args: "map CRATE -sheet DIR/wall.trim.yaml"}},
	"bakemaps":      {{args: "-low CRATE -size 64 DIR/crate.glb"}},
	"beautify":      {{args: "CRATE"}},
	"bend":          {{args: "CRATE"}},
	"bevel":         {{args: "CRATE"}, {args: "HERO"}},
	"bisect":        {{args: "CRATE -plane x -offset 0.1"}, {args: "HERO"}},
	"buildmod":      {{args: "CRATE -attr uv1"}},
	"cage":          {{args: "CRATE"}, {args: "HERO"}},
	"cap":           {{args: "CRATE"}},
	"cast":          {{args: "CRATE"}},
	"check":         {{args: "CRATE -budget nsgo -fix", moves: true, drops: "the lid's scale is baked into its vertices", once: true}},
	"chip":          {{args: "CRATE"}},
	"clothmask":     {{args: "HERO -anchor-joints hips"}},
	"clothproxy":    {{args: "HERO -anchor-joints hips", adds: `_ClothProxy$`, why: "the proxy the garment is simulated with", once: true}},
	"collision":     {{args: "CRATE -mode box", adds: `boxcolonly$`, why: "the collider"}},
	"convert":       {{args: "CRATE"}, {args: "HERO"}},
	"decalstamp":    {{args: "CRATE -texture DIR/front.png -o DIR/stamped.png", out: "-out-glb"}, {args: "HERO -texture DIR/front.png -o DIR/stamped.png", out: "-out-glb"}},
	"dismember":     {{args: "HERO -cuts spine", adds: `(^|/)spine_(piece|stump|cap)$`, why: "the severed part, its stump and its cap", once: true}},
	"displace":      {{args: "CRATE"}},
	"dissolve":      {{args: "HERO -vgroup joint:spine"}},
	"edgemark":      {{args: "CRATE -crease 0.5 -select angle:30"}},
	"edgesplit":     {{args: "CRATE"}},
	"enginenames":   {{args: "CRATE -engine godot"}},
	"export":        {{args: "CRATE"}, {args: "HERO"}},
	"fcurve":        {{args: "HERO -mod stepped:step=2"}},
	"foliage":       {{args: "CRATE"}},
	"glbopt":        {{args: "CRATE"}, {args: "HERO"}},
	"glbtex":        {{args: "CRATE -mode pack -tex-dir DIR"}},
	"helperbone":    {{args: "HERO -joints spine", adds: `/spine\.helper$`, why: "the helper bone", once: true}},
	"hidemask":      {{args: "HERO -outfit DIR/crate.glb"}},
	"hook":          {{args: "CRATE -hook lid"}},
	"inset":         {{args: "CRATE"}, {args: "HERO"}},
	"interact":      {{args: "CRATE", adds: `^socket_`, why: "the interaction sockets"}},
	"interiormap":   {{args: "-facade CRATE -glass wood,iron -min-window 0.01", once: true}},
	"knife":         {{args: "CRATE -axis z -outline -0.2,0.2;0.2,0.2;0.2,0.6;-0.2,0.6"}},
	"laplacian":     {{args: "CRATE -anchor box:-1,-1,-1,1,0.2,1 -handle box:-1,1,-1,1,3,1 -translate 0,0.1,0"}},
	"lattice":       {{args: "-top-scale-x 0.8 CRATE"}},
	"lightmapuv":    {{args: "CRATE"}},
	"lip":           {{args: "HERO -text hello"}},
	"loopcut":       {{args: "CRATE -axis y -at 0.5", once: true}},
	"lowpoly":       {{args: "CRATE"}, {args: "HERO"}},
	"mask":          {{args: "HERO -joints spine"}},
	"maskextract":   {{args: "CRATE -mask box:-1,-1,-1,1,3,1"}, {args: "HERO -mask box:-1,-1,-1,1,3,1"}},
	"mataudit":      {{args: "CRATE"}},
	"matops":        {{args: "merge CRATE"}, {args: "assign CRATE -part body -material iron"}},
	"matswap":       {{args: "CRATE -roughness 0.5"}},
	"mesh": {
		{args: "CRATE"}, {args: "HERO"}, {args: "CRATE -weld 0.001 -bend y:30"}, {args: "CRATE -lods 1,0.5", once: true},
		{args: "CRATE -ground -center", moves: true, drops: "the nodes are baked into the vertices"}, {args: "CRATE -normalize-size 3", moves: true, drops: "the nodes are baked into the vertices"}, {args: "HERO -normalize-size 3", moves: true, drops: "the nodes are baked into the vertices"},
		{args: "CRATE -collision box", adds: `boxcolonly$`, why: "the collider", once: true},
	},
	"meshboundsfix": {{args: "CRATE"}},
	"meshclean":     {{args: "CRATE"}, {args: "CRATE -all"}, {args: "HERO -all"}},
	"meshdecimate":  {{args: "CRATE"}, {args: "HERO"}},
	"meshdeform":    {{args: "CRATE -cage DIR/crate.glb -deformed DIR/crate.glb"}},
	"meshdirtskirt": {{args: "CRATE", adds: `^dirt_skirt(#\d+)?$`, why: "the skirt"}},
	"meshdouble":    {{args: "CRATE"}, {args: "HERO"}},
	"meshexplode":   {{args: "CRATE"}},
	"meshextrude":   {{args: "CRATE"}, {args: "HERO"}},
	"meshflatten":   {{args: "CRATE"}},
	"meshflip":      {{args: "CRATE"}},
	"meshformula":   {{args: "CRATE y=y+0.1*x"}, {args: "HERO y=y+0.1*x"}},
	"meshground":    {{args: "CRATE"}},
	"meshinflate":   {{args: "CRATE"}},
	"meshjitter":    {{args: "CRATE"}},
	"meshnodes":     {{args: "DIR/lift.geonodes.yaml CRATE"}, {args: "DIR/lift.geonodes.yaml HERO"}},
	"meshoutline":   {{args: "CRATE"}, {args: "HERO"}},
	"meshquantize":  {{args: "CRATE"}},
	"meshsculpt":    {{args: "CRATE -stroke 0,1,0.5;0.2,1,0.5 -radius 0.3"}},
	"meshskinfix":   {{args: "CRATE"}, {args: "HERO"}},
	"meshskirt":     {{args: "CRATE"}, {args: "HERO"}},
	"meshstrip":     {{args: "CRATE -drop-tangents"}},
	"meshtangent":   {{args: "CRATE"}},
	"mirror":        {{args: "CRATE"}, {args: "HERO"}},
	"morphanim":     {{args: "HERO"}},
	"multires":      {{args: "CRATE -target DIR/crate.glb"}},
	"namelint":      {{args: "HERO -engine godot -fix"}},
	"normaledit":    {{args: "CRATE"}},
	"optimize":      {{args: "CRATE"}},
	"physprop":      {{args: "CRATE", once: true}},
	"pivot":         {{args: "CRATE", moves: true}},
	"playbounds":    {{args: "GLTF -agent-radius 0.05 -min-area 0.01", out: "-glb", adds: `^playbounds_`, why: "the blocking volumes", once: true}},
	"planar":        {{args: "CRATE"}, {args: "HERO"}},
	"quadify":       {{args: "CRATE"}},
	"quadremesh":    {{args: "CRATE -faces 600"}},
	"ragdoll":       {{args: "HERO", once: true}},
	"retarget":      {{args: "-from DIR/hero.glb -to HERO"}},
	"rigidbody":     {{args: "CRATE", once: true}},
	"rootmotion":    {{args: "CRATE"}},
	"shape":         {{args: "compress HERO"}, {args: "rename HERO -map smile=grin", once: true}, {args: "normalize HERO -scale 2"}},
	"shrinkwrap":    {{args: "CRATE DIR/crate.glb"}},
	"slopemat":      {{args: "CRATE"}, {args: "HERO"}},
	"smear":         {{args: "CRATE"}},
	"smooth":        {{args: "CRATE"}},
	"snow":          {{args: "CRATE", adds: `^snow(#\d+)?$`, why: "the snow cover"}},
	"socket":        {{args: "CRATE"}},
	"solidify":      {{args: "CRATE"}, {args: "HERO"}},
	"spawns":        {{args: "CRATE", adds: `^socket_`, why: "the spawn sockets"}, {args: "GLTF", adds: `^socket_`, why: "the spawn sockets", once: true}},
	"splineik":      {{args: "HERO -chain spine -clip wave -points 0,0,0;0,1,0.2;0,2,0"}},
	"split":         {{args: "CRATE"}, {args: "CRATE -by material"}},
	"spring":        {{args: "HERO -clip wave -joints spine"}},
	"stack":         {{args: "CRATE -stack DIR/solid.modifiers.yaml"}, {args: "HERO -stack DIR/solid.modifiers.yaml"}},
	"subdiv":        {{args: "CRATE"}, {args: "HERO"}},
	"surfacedeform": {{args: "CRATE -target DIR/crate.glb -target-deformed DIR/crate.glb"}},
	"surfacetype":   {{args: "CRATE -auto"}},
	"texel":         {{args: "CRATE -mode equalize"}},
	"transfer":      {{args: "CRATE -from DIR/crate.glb -attrs normals"}},
	"triplanar":     {{args: "CRATE"}},
	"udim":          {{args: "CRATE -pack"}},
	"ugc":           {{args: "HERO -platform roblox -fix", moves: true}},
	"unsubdiv":      {{args: "CRATE"}},
	"unwrap":        {{args: "CRATE"}},
	"uv":            {{args: "CRATE -pack"}, {args: "HERO -generate-uv2"}},
	"uvfix":         {{args: "CRATE"}},
	"vbake":         {{args: "HERO"}},
	"vcolor":        {{args: "CRATE -bake ao"}},
	"vweight":       {{args: "edit HERO -vgroup joint:spine"}},
	"warp":          {{args: "CRATE -from 0,1,0 -to 0,1.4,0"}},
	"wave":          {{args: "CRATE"}},
	"weld":          {{args: "CRATE"}, {args: "HERO"}},
	"wire":          {{args: "CRATE"}, {args: "HERO", rigid: "the struts have no joint weights"}},
	"wnormals":      {{args: "CRATE"}},
	"wrap":          {{args: "CRATE DIR/crate.glb"}},
}

// otherOutput is a command that reads a model and writes a .glb without being in nodeRuns.
type otherOutput struct {
	// why says why its nodes are not the input's or no run of it on the fixtures is in nodeRuns.
	why string
	// runs are the runs whose clips TestOtherOutputsKeepOrNameTheClips checks, and clips says why there are none.
	runs  []clipRun
	clips string
}

// clipRun is a run of a command as nodeRun has it, with OUT for an empty folder, in which out is the .glb to read; without OUT the output is -o.
type clipRun struct {
	args, out string
	// drops is set when the clips are left out, which the output must say.
	drops bool
}

// otherOutputs are the commands that read a model and write a .glb whose nodes are not the input's.
var otherOutputs = map[string]otherOutput{
	"acoustics":   {why: "its output is the acoustic mesh alone", clips: "the model is left as it is"},
	"array":       {why: "its output is one mesh of the copies", runs: []clipRun{{args: "CRATE", drops: true}, {args: "HERO", drops: true}}},
	"billboard":   {why: "its output is the cards alone", clips: "the cards are flat"},
	"boolean":     {why: "its output is the one solid the two models make", runs: []clipRun{{args: "CRATE DIR/box.glb", drops: true}}},
	"budgetfit":   {why: "it writes a file per platform", runs: []clipRun{{args: "HERO -profile mobile -out-dir OUT", out: "hero.mobile.glb"}}},
	"clip":        {why: "it adds a clip to a rig file that must have a whole humanoid or quadruped, and never loads it as a scene", clips: "TestClip* of the clip packages check that it adds to the clips there"},
	"clothsim":    {why: "its output is the simulated cloth alone", runs: []clipRun{{args: "HERO -frames 2", drops: true}}},
	"corrective":  {why: "its output is the rest pose with a corrective shape per pose, as one unskinned part per mesh", clips: "its input is the one pose or clip its flags name"},
	"crowd":       {why: "each variant hangs from a node that scales it", runs: []clipRun{{args: "HERO -count 1 -out-dir OUT", out: "variant_000.glb"}}},
	"damage":      {why: "each stage is a file of its own", runs: []clipRun{{args: "CRATE -out-dir OUT", out: "damaged.glb"}}},
	"destruct":    {why: "its output is the closed solid as one mesh and in pieces", clips: "it reads the triangles of the solid and nothing else"},
	"dqs":         {why: "its output is the rest pose with a corrective shape per pose, as one unskinned part per mesh", clips: "its input is the one pose or clip its flags name"},
	"driver":      {why: "it keys the channels of the input file and never loads it as a scene", clips: "it edits the clip its flags name in the bytes of the file"},
	"ecosystem":   {why: "its output is a scene of plants and rocks on the terrain", clips: "the terrain model is left as it is"},
	"fur":         {why: "its output is the shells alone", clips: "the model is left as it is"},
	"grip":        {why: "it edits the clip its flags name in the bytes of the file", clips: "it edits the clip its flags name in the bytes of the file"},
	"hull":        {why: "its output is the colliders alone", clips: "the model is left as it is"},
	"kitbash":     {why: "its output is one mesh of the parts a spec picks", runs: []clipRun{{args: "DIR/clips.kitbash.yaml", drops: true}}},
	"lightbake":   {why: "the lightmap is embedded in the model, whose nodes the model tests check", runs: []clipRun{{args: "DIR/bare.glb -auto-uv2 -glb OUT/lit.glb", out: "lit.glb"}}},
	"link":        {why: "its input is a link document", clips: "its input has no clips"},
	"liquidsim":   {why: "its output is the liquid's frames, one node each", clips: "its clip is the flipbook"},
	"lodgen":      {why: "each part becomes one node per level, named <part>_LOD<n>", runs: []clipRun{{args: "CRATE"}, {args: "HERO"}}},
	"lodpack":     {why: "it writes a bundle of levels, a collider and an icon", runs: []clipRun{{args: "HERO -skip-icon -out-dir OUT", out: "mesh_lod0.glb"}}},
	"merge":       {why: "its output is one mesh of all the inputs, or with -keep-parts the parts of each under a node named after it (TestPartsWriteNoWrapper)", runs: []clipRun{{args: "HERO DIR/crate.glb", drops: true}}},
	"meshcache":   {why: "its input is a cache made for the model", clips: "its clip is the cache"},
	"meshshadow":  {why: "its output is the shadow proxy alone", clips: "the model is left as it is"},
	"navcollide":  {why: "its output is the collision mesh alone", clips: "the model is left as it is"},
	"partition":   {why: "each file is one mesh of the parts in its cell", runs: []clipRun{{args: "HERO -out-dir OUT", out: "chunk_0_0.glb", drops: true}}},
	"parts":       {why: "filter writes the kept parts under their own parents (TestPartsWriteNoWrapper)", runs: []clipRun{{args: "filter CRATE -keep lid", drops: true}}},
	"pose":        {why: "its bake is one unskinned part per mesh, in the pose; the other operations write a pose file or edit the skeleton on purpose", clips: "bake writes the one pose its flags name"},
	"realize":     {why: "each instance of its input becomes a node", clips: "it copies the nodes in the bytes of the file"},
	"remesh":      {why: "its output is one new mesh", runs: []clipRun{{args: "CRATE", drops: true}, {args: "HERO", drops: true}, {args: "HERO -mode isotropic"}}},
	"retargetmap": {why: "it renames the bones to the convention", runs: []clipRun{{args: "HERO -to unreal"}}},
	"review":      {why: "one model keeps its bytes, and several become one mesh a material, or the parts of each under a node named after it when one is rigged", runs: []clipRun{{args: "HERO -glb OUT/seen.glb -o OUT/look.png -size 40 -device cpu", out: "seen.glb"}, {args: "HERO DIR/box.glb -glb OUT/seen.glb -o OUT/look.png -size 40 -device cpu", out: "seen.glb", drops: true}}},
	"rig":         {why: "it fits a new skeleton to an unskinned humanoid", runs: []clipRun{{args: "HERO -smooth-weights 1"}, {args: "CRATE -transfer-weights DIR/hero.glb", drops: true}}},
	"rigik":       {why: "it needs a humanoid with a walk clip, and keys the input file without loading it as a scene", clips: "it edits the clip its flags name in the bytes of the file"},
	"simbones":    {why: "its output is one skeleton for the motion of every part", clips: "its clip is the one its flags name, moved by the new skeleton"},
	"skinbind":    {why: "it adds a skeleton and binds the parts to it", runs: []clipRun{{args: "CRATE", drops: true}, {args: "HERO", drops: true}}},
	"skinmesh":    {why: "its input is a skin spec", clips: "its input has no clips"},
	"softbody":    {why: "its output is the simulated parts alone, in world space", clips: "its clip is the simulation of the one its flags name"},
	"swatch":      {why: "its output is one mesh with a colour swatch", runs: []clipRun{{args: "CRATE", drops: true}, {args: "HERO", drops: true}}},
	"vat":         {why: "its output is the mesh its textures move", clips: "the textures hold the clips"},
	"vehiclerig":  {why: "it splits the wheels off and hangs them from new bones", clips: "it needs a vehicle with round wheels; it warns as array does"},
	"viewmodel":   {why: "its output is the arms and the weapon, under the eye", clips: "it needs a rigged humanoid; its notes name the clips it drops"},
	"voxelize":    {why: "its output is the voxels as one mesh", runs: []clipRun{{args: "CRATE", drops: true}, {args: "HERO", drops: true}, {args: "CRATE -keep-materials", drops: true}}},
	"warpwin":     {why: "its input is a list of windows, which it writes into the extras of the clip", clips: "its input has no clips"},
}

// editFixtures returns a folder with the models and the other inputs the runs name.
func editFixtures(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("box.glb", boxGLB())
	write("wall.trim.yaml", []byte(trimSheet))
	write("sound.wav", soundWAV())
	img := image.NewNRGBA(image.Rect(0, 0, 32, 48))
	draw.Draw(img, image.Rect(8, 8, 24, 40), image.NewUniform(color.NRGBA{200, 120, 60, 255}), image.Point{}, draw.Src)
	var front bytes.Buffer
	if err := png.Encode(&front, img); err != nil {
		t.Fatal(err)
	}
	write("front.png", front.Bytes())
	write("lift.geonodes.yaml", []byte("inputs: {model: geometry}\nnodes:\n  lift: {type: Set Position, in: {Geometry: input.model, Offset: [0, 0, 0.1]}}\noutput: lift\n"))
	write("solid.modifiers.yaml", []byte("modifiers:\n  - type: solidify\n    thickness: 0.02\n"))
	for _, camera := range []bool{false, true} {
		sub := ""
		if camera {
			sub = "camera-"
		}
		write(sub+"crate.glb", modelNodesFixture(camera, false))
		write(sub+"hero.glb", modelNodesFixture(camera, true))
		write(sub+"crate.gltf", asGLTF(t, modelNodesFixture(camera, false)))
	}
	write("bare.glb", withoutCollider(t, modelNodesFixture(false, false)))
	write("clips.kitbash.yaml", []byte("name: clips\nslots:\n  - name: base\n    options: [{file: crate.glb}]\n"))
	return dir
}

// withoutCollider is b, a modelNodesFixture without a camera, without its last node, the collider.
func withoutCollider(t *testing.T, b []byte) []byte {
	t.Helper()
	doc, bin, err := scenecore3.UnpackGLB(b)
	if err != nil {
		t.Fatal(err)
	}
	var nodes []map[string]any
	var meshes []any
	if err := cmp.Or(json.Unmarshal(doc["nodes"], &nodes), json.Unmarshal(doc["meshes"], &meshes)); err != nil {
		t.Fatal(err)
	}
	children := nodes[0]["children"].([]any)
	nodes[0]["children"] = children[:len(children)-1]
	for key, v := range map[string]any{"nodes": nodes[:len(nodes)-1], "meshes": meshes[:len(meshes)-1]} {
		if doc[key], err = json.Marshal(v); err != nil {
			t.Fatal(err)
		}
	}
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return scenecore1.PackGLB(text, bin)
}

// asGLTF is the .glb b as a .gltf that holds its buffer.
func asGLTF(t *testing.T, b []byte) []byte {
	t.Helper()
	doc, bin, err := scenecore3.UnpackGLB(b)
	if err == nil {
		doc["buffers"], err = json.Marshal([]any{map[string]any{"byteLength": len(bin), "uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(bin)}})
	}
	if err == nil {
		b, err = json.Marshal(doc)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b
}

var (
	// saysClipsDropped matches the warning of a command that leaves clips out.
	saysClipsDropped = regexp.MustCompile(`drops .*clip|clip .* drops`)
	// saysSkinsDropped matches the warning of a command that leaves skins out.
	saysSkinsDropped = regexp.MustCompile(`drops \d+ skin`)
	// saysShapesDropped matches the warning of a command whose new vertices have no morph targets, so that its clips keep all they move but the weights of those.
	saysShapesDropped = regexp.MustCompile(`drops the shape keys, .* clip.* keys`)
)

// TestEditsKeepTheNodesOfTheModel runs every command of nodeRuns on a model with a named root, children, an empty socket, a collider and no camera, then on one that also has its own camera and light, and compares the nodes, hierarchy, transforms, cameras and lights it writes with the input's: nothing may be added or lost but what the command adds on purpose. A second run on the output adds nothing either.
func TestEditsKeepTheNodesOfTheModel(t *testing.T) {
	dir := editFixtures(t)
	for _, name := range slices.Sorted(maps.Keys(nodeRuns)) {
		for _, r := range nodeRuns[name] {
			t.Run(name+" "+r.args, func(t *testing.T) {
				var adds *regexp.Regexp
				if r.adds != "" {
					if r.why == "" {
						t.Error("adds nodes with no reason given")
					}
					adds = regexp.MustCompile(r.adds)
				}
				for _, sub := range []string{"", "camera-"} {
					in := filepath.Join(dir, sub+"crate.glb")
					if strings.Contains(r.args, "HERO") {
						in = filepath.Join(dir, sub+"hero.glb")
					}
					was := readModelNodes(t, in)
					model := in
					if strings.Contains(r.args, "GLTF") {
						model = strings.TrimSuffix(in, ".glb") + ".gltf"
					}
					for i := range 2 {
						out := filepath.Join(t.TempDir(), "out.glb")
						args := []string{name}
						for _, a := range strings.Fields(r.args) {
							switch a {
							case "CRATE", "HERO", "GLTF":
								a = model
							default:
								a = strings.ReplaceAll(a, "DIR", dir)
							}
							args = append(args, a)
						}
						code, stdout, stderr := clitest1.RunCapture(t, append(args, cmp.Or(r.out, "-o"), out)...)
						if code != clicore.ExitOK {
							t.Fatalf("run %d on %s: exit %d: %s", i+1, filepath.Base(in), code, stderr)
						}
						if r.drops != "" && len(was.clips) > 0 && !saysClipsDropped.MatchString(stdout+stderr) {
							t.Errorf("run %d on %s: does not say that it drops the clips: %s", i+1, filepath.Base(in), stdout+stderr)
						}
						got := readModelNodes(t, out)
						for _, d := range was.diff(got, adds, r, stdout+stderr) {
							t.Errorf("run %d on %s: %s", i+1, filepath.Base(in), d)
						}
						if t.Failed() || r.once {
							break
						}
						in, model, was = out, out, got
					}
				}
			})
		}
	}
}

// TestEveryModelEditIsChecked holds that each command that reads a model and writes a .glb is in nodeRuns, or in otherOutputs with a reason.
func TestEveryModelEditIsChecked(t *testing.T) {
	for _, c := range cliassetgraph.Commands {
		set := cliassemble2.NewFlagSet(c, io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, set)
		writes := false
		for _, name := range []string{"o", "glb", "out-glb", "out-dir"} {
			f := set.Lookup(name)
			writes = writes || f != nil && strings.Contains(strings.ToLower(f.Usage+" "+f.DefValue), "glb") && strings.Contains(c.Args, "glb")
		}
		_, edit := nodeRuns[c.Name]
		out, other := otherOutputs[c.Name]
		switch {
		case edit && other:
			t.Errorf("%s is in both nodeRuns and otherOutputs", c.Name)
		case other && (out.why == "" || (out.clips == "") == (len(out.runs) == 0)):
			t.Errorf("%s is in otherOutputs with no reason, or without either runs or the reason its clips are not checked", c.Name)
		case writes && !edit && !other:
			t.Errorf("%s reads a model and writes a .glb: add it to nodeRuns, or to otherOutputs with the reason its nodes are not the model's", c.Name)
		}
	}
}

// modelNode is what a node of a .glb must keep.
type modelNode struct {
	local         [10]float64
	camera, light any
	extras        map[string]any
	skin          []string
}

// modelNodes are the nodes of a .glb by path, the names from its scene's root nodes down, and, by the name of each of its clips, what the clip moves.
type modelNodes struct {
	nodes   map[string]modelNode
	cameras int
	clips   map[string][]string
}

func readModelNodes(t *testing.T, file string) modelNodes {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := scenecore3.UnpackGLB(b)
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Scene  int
		Scenes []struct{ Nodes []int }
		Nodes  []struct {
			Name                         string
			Children                     []int
			Translation, Rotation, Scale []float64
			Matrix                       []float64
			Camera, Skin                 *int
			Extras                       map[string]any
			Extensions                   struct {
				Lights *struct{ Light int } `json:"KHR_lights_punctual"`
			}
		}
		Skins      []struct{ Joints []int }
		Cameras    []any
		Animations []struct {
			Name     string
			Channels []struct {
				Target struct {
					Node *int
					Path string
				}
			}
		}
		Extensions struct {
			Lights struct{ Lights []any } `json:"KHR_lights_punctual"`
		}
	}
	all, err := json.Marshal(doc)
	if err == nil {
		err = json.Unmarshal(all, &g)
	}
	if err != nil {
		t.Fatal(err)
	}
	m := modelNodes{nodes: map[string]modelNode{}, cameras: len(g.Cameras), clips: map[string][]string{}}
	for _, a := range g.Animations {
		moves := []string{}
		for _, c := range a.Channels {
			if c.Target.Node != nil {
				moves = append(moves, g.Nodes[*c.Target.Node].Name+"."+c.Target.Path)
			}
		}
		m.clips[a.Name] = moves
	}
	var visit func(i int, parent string)
	visit = func(i int, parent string) {
		n := g.Nodes[i]
		if n.Matrix != nil {
			t.Errorf("%s: node %q has a matrix", file, n.Name)
		}
		at := parent + n.Name
		for k := 2; m.nodes[at].extras != nil; k++ {
			at = fmt.Sprintf("%s%s#%d", parent, n.Name, k)
		}
		out := modelNode{local: [10]float64{6: 1, 7: 1, 8: 1, 9: 1}, extras: map[string]any{}}
		copy(out.local[:3], n.Translation)
		copy(out.local[3:7], n.Rotation)
		copy(out.local[7:], n.Scale)
		maps.Copy(out.extras, n.Extras)
		if n.Camera != nil {
			out.camera = g.Cameras[*n.Camera]
		}
		if l := n.Extensions.Lights; l != nil {
			out.light = g.Extensions.Lights.Lights[l.Light]
		}
		if n.Skin != nil {
			for _, j := range g.Skins[*n.Skin].Joints {
				out.skin = append(out.skin, g.Nodes[j].Name)
			}
		}
		m.nodes[at] = out
		for _, c := range n.Children {
			visit(c, at+"/")
		}
	}
	for _, r := range g.Scenes[g.Scene].Nodes {
		visit(r, "")
	}
	return m
}

// diff returns how got, written from the model m, differs from it in a way no edit may: nodes it lost, moved to another parent, or added other than those adds matches, and, unless the run moves them, transforms.
func (m modelNodes) diff(got modelNodes, adds *regexp.Regexp, r nodeRun, said string) []string {
	var out []string
	for _, at := range slices.Sorted(maps.Keys(m.nodes)) {
		was := m.nodes[at]
		is, ok := got.nodes[at]
		if !ok {
			out = append(out, "lost node "+at)
			continue
		}
		for i := range was.local {
			if !r.moves && math.Abs(was.local[i]-is.local[i]) > 1e-5 {
				out = append(out, fmt.Sprintf("node %s moved: %v, was %v", at, is.local, was.local))
				break
			}
		}
		if r.moves {
			is.camera, is.light = resized(was.camera, is.camera), resized(was.light, is.light)
		}
		if !reflect.DeepEqual(was.camera, is.camera) {
			out = append(out, fmt.Sprintf("node %s: camera %v, was %v", at, is.camera, was.camera))
		}
		if !reflect.DeepEqual(was.light, is.light) {
			out = append(out, fmt.Sprintf("node %s: light %v, was %v", at, is.light, was.light))
		}
		for k, v := range was.extras {
			if !reflect.DeepEqual(v, is.extras[k]) {
				out = append(out, fmt.Sprintf("node %s: extras.%s is %v, was %v", at, k, is.extras[k], v))
			}
		}
		for _, j := range was.skin {
			if !slices.Contains(is.skin, j) && !(r.rigid != "" && saysSkinsDropped.MatchString(said)) {
				out = append(out, fmt.Sprintf("node %s: joints %v, were %v", at, is.skin, was.skin))
				break
			}
		}
	}
	for _, at := range slices.Sorted(maps.Keys(got.nodes)) {
		if _, ok := m.nodes[at]; !ok && (adds == nil || !adds.MatchString(at)) {
			out = append(out, "added node "+at)
		}
	}
	if got.cameras != m.cameras {
		out = append(out, fmt.Sprintf("%d cameras, was %d", got.cameras, m.cameras))
	}
	switch {
	case r.drops != "" && len(got.clips) > 0:
		out = append(out, "kept clips it says it drops")
	case r.drops == "" && r.clips != "" && len(m.clips) > 0 && len(got.clips) == 0:
		out = append(out, "lost its clips")
	case r.drops == "" && r.clips == "":
		out = append(out, m.lostClips(got, said)...)
	}
	return out
}

// lostClips returns the clips of m that got lacks, and what those it has no longer move, but for the morph targets that said, the output of the command, says are gone.
func (m modelNodes) lostClips(got modelNodes, said string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(m.clips)) {
		is, ok := got.clips[name]
		if !ok {
			out = append(out, "lost the clip "+name)
			continue
		}
		for _, c := range m.clips[name] {
			if !slices.Contains(is, c) && !(strings.HasSuffix(c, ".weights") && saysShapesDropped.MatchString(said)) {
				out = append(out, fmt.Sprintf("the clip %s no longer moves %s", name, c))
			}
		}
	}
	return out
}

// TestOtherOutputsKeepOrNameTheClips runs the commands of otherOutputs on an animated or an animated and skinned model: each writes the model's clips or says that it drops them.
func TestOtherOutputsKeepOrNameTheClips(t *testing.T) {
	dir := editFixtures(t)
	for _, name := range slices.Sorted(maps.Keys(otherOutputs)) {
		for _, r := range otherOutputs[name].runs {
			t.Run(name+" "+r.args, func(t *testing.T) {
				outDir := t.TempDir()
				in, args := filepath.Join(dir, "crate.glb"), []string{name}
				for _, a := range strings.Fields(r.args) {
					switch {
					case a == "HERO":
						in = filepath.Join(dir, "hero.glb")
						a = in
					case a == "CRATE":
						a = in
					case strings.HasPrefix(a, "OUT"):
						a = outDir + a[len("OUT"):]
					default:
						a = strings.ReplaceAll(a, "DIR", dir)
					}
					args = append(args, a)
				}
				out := filepath.Join(outDir, cmp.Or(r.out, "out.glb"))
				if !strings.Contains(r.args, "OUT") {
					args = append(args, "-o", out)
				}
				code, stdout, stderr := clitest1.RunCapture(t, args...)
				if code != clicore.ExitOK {
					t.Fatalf("exit %d: %s", code, stderr)
				}
				was, got := readModelNodes(t, in), readModelNodes(t, out)
				if r.drops {
					if len(got.clips) > 0 || !saysClipsDropped.MatchString(stdout+stderr) {
						t.Errorf("wrote %d clips and said: %s", len(got.clips), stdout+stderr)
					}
					return
				}
				if name == "retargetmap" || name == "lodgen" {
					// The nodes have new names.
					for c := range got.clips {
						got.clips[c] = was.clips[c]
					}
				}
				for _, d := range was.lostClips(got, stdout+stderr) {
					t.Error(d)
				}
			})
		}
	}
}

// TestDownloadedModelKeepsItsClips holds that kiln assets, which packs a downloaded .gltf into a .glb, keeps the clips.
func TestDownloadedModelKeepsItsClips(t *testing.T) {
	dir := editFixtures(t)
	out := filepath.Join(dir, "out.glb")
	if ds, err := climesh.ConvertToGLB(filepath.Join(dir, "crate.gltf"), out); err != nil || len(ds) > 0 {
		t.Fatal(ds, err)
	}
	for _, d := range readModelNodes(t, filepath.Join(dir, "crate.glb")).lostClips(readModelNodes(t, out), "") {
		t.Error(d)
	}
}

// resized returns was when is is there too: a command that scales a model scales the clip planes of its cameras and the range of its lights.
func resized(was, is any) any {
	if was != nil && is != nil {
		return was
	}
	return is
}

// TestPartsWriteNoWrapper runs kiln parts filter and kiln merge -keep-parts, which write the parts they take under the nodes above them, without the object each input file is loaded as.
func TestPartsWriteNoWrapper(t *testing.T) {
	dir := t.TempDir()
	in, other, out := filepath.Join(dir, "crate.glb"), filepath.Join(dir, "other.glb"), filepath.Join(dir, "out.glb")
	for _, file := range []string{in, other} {
		if err := os.WriteFile(file, modelNodesFixture(false, false), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		args []string
		want []string
	}{
		{[]string{"parts", "filter", in, "-keep", "lid"}, []string{"prop", "prop/lid"}},
		{[]string{"merge", in, other, "-keep-parts"}, []string{"crate", "crate/prop", "crate/prop/body", "crate/prop/lid", "other", "other/prop", "other/prop/body", "other/prop/lid"}},
	} {
		if code, _, stderr := clitest1.RunCapture(t, slices.Concat(c.args, []string{"-o", out})...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d: %s", c.args, code, stderr)
		}
		if got := slices.Sorted(maps.Keys(readModelNodes(t, out).nodes)); !slices.Equal(got, c.want) {
			t.Errorf("%v wrote the nodes %v, want %v", c.args, got, c.want)
		}
	}
}

// TestSkinBindKeepsSocketsInPlace holds that kiln skinbind, which bakes the transforms above the parts it binds into them, leaves the sockets and cameras below those where they were.
func TestSkinBindKeepsSocketsInPlace(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "crate.glb"), filepath.Join(dir, "out.glb")
	if err := os.WriteFile(in, modelNodesFixture(true, false), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := clitest1.RunCapture(t, "skinbind", in, "-o", out); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	nodes := readModelNodes(t, out).nodes
	for at, want := range map[string][]float64{"prop": {0, 0, 0}, "prop/grip": {.6, .5, 0}, "prop/shot": {0, 1.5, 4}} {
		for i, w := range want {
			if n, ok := nodes[at]; !ok || math.Abs(n.local[i]-w) > 1e-5 {
				t.Errorf("node %s is at %v, want %v", at, n.local[:3], want)
				break
			}
		}
	}
}

// TestEditsKeepTheRigOfTheModel compares the skin, clips and morph targets a command writes with the input's.
func TestEditsKeepTheRigOfTheModel(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hero.glb"), modelNodesFixture(true, true), 0o600); err != nil {
		t.Fatal(err)
	}
	load := func(name string) *gltf.Document {
		t.Helper()
		doc, err := gltf.LoadFS(os.DirFS(dir), name)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	type rig struct {
		joints  []string
		binds   []math3d.Mat4
		clips   map[string][]float32
		targets []string
	}
	read := func(doc *gltf.Document) rig {
		r := rig{clips: map[string][]float32{}}
		for i := range doc.Nodes {
			n := &doc.Nodes[i]
			if n.Skin < 0 {
				continue
			}
			for _, j := range doc.Skins[n.Skin].Joints {
				r.joints = append(r.joints, doc.Nodes[j].Name)
			}
			r.binds, r.targets = doc.Skins[n.Skin].InverseBindMatrices, doc.Meshes[n.Mesh].TargetNames()
		}
		for _, a := range doc.Animations {
			for _, c := range a.Channels {
				r.clips[fmt.Sprint(a.Name, " ", doc.Nodes[c.TargetNode].Name, " ", c.Path)] = c.Values
			}
		}
		return r
	}
	want := read(load("hero.glb"))
	if len(want.joints) != 2 || len(want.targets) != 1 || len(want.clips) != 3 {
		t.Fatalf("the fixture has the rig %+v", want)
	}
	for _, args := range []string{"weld", "convert", "vcolor -bake ao", "mesh", "export"} {
		if code, _, stderr := clitest1.RunCapture(t, append(strings.Fields(args), filepath.Join(dir, "hero.glb"), "-o", filepath.Join(dir, "out.glb"))...); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d: %s", args, code, stderr)
		}
		if got := read(load("out.glb")); !reflect.DeepEqual(got, want) {
			t.Errorf("%s wrote the rig %+v, want %+v", args, got, want)
		}
	}
}

// TestModelObjectIsWrittenOnlyWhenItCarriesATransform holds that the turn and scale of an .stl go into its root node, and that a transform a command gives the object that draws a model keeps the object.
func TestModelObjectIsWrittenOnlyWhenItCarriesATransform(t *testing.T) {
	dir := t.TempDir()
	in, stl, out := filepath.Join(dir, "crate.glb"), filepath.Join(dir, "print.stl"), filepath.Join(dir, "out.glb")
	if err := os.WriteFile(in, modelNodesFixture(false, false), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"export", in, "-o", stl}, {"weld", stl, "-o", out}} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d: %s", args, code, stderr)
		}
	}
	nodes := readModelNodes(t, out).nodes
	got, want := nodes["print"].local, [10]float64{3: -math.Sqrt2 / 2, 6: math.Sqrt2 / 2, 7: .001, 8: .001, 9: .001}
	for i := range got {
		if len(nodes) != 1 || math.Abs(got[i]-want[i]) > 1e-6 {
			t.Fatalf("an .stl was written as %v, want the node print at %v", nodes, want)
		}
	}

	sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "crate.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	sc.Built.Objects["crate"].SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 2}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	b, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, b, 0o600); err != nil {
		t.Fatal(err)
	}
	nodes = readModelNodes(t, out).nodes
	if _, ok := nodes["crate/prop/lid"]; !ok || nodes["crate"].local[0] != 2 || nodes["cam"].camera != nil {
		t.Errorf("a moved model was written as %v, want its nodes under crate at x = 2 and no camera", nodes)
	}
}

// glbBuilder collects the accessors of a .glb.
type glbBuilder struct {
	bin              []byte
	views, accessors []any
}

func (g *glbBuilder) add(kind string, component int, values any, width int, bounds bool) int {
	for len(g.bin)%4 != 0 {
		g.bin = append(g.bin, 0)
	}
	at := len(g.bin)
	g.bin, _ = binary.Append(g.bin, binary.LittleEndian, values)
	a := map[string]any{"bufferView": len(g.views), "componentType": component, "count": reflect.ValueOf(values).Len() / width, "type": kind}
	if f, ok := values.([]float32); ok && bounds {
		lo, hi := slices.Clone(f[:width]), slices.Clone(f[:width])
		for i, v := range f {
			lo[i%width], hi[i%width] = min(lo[i%width], v), max(hi[i%width], v)
		}
		a["min"], a["max"] = lo, hi
	}
	g.views = append(g.views, map[string]any{"buffer": 0, "byteOffset": at, "byteLength": len(g.bin) - at})
	g.accessors = append(g.accessors, a)
	return len(g.accessors) - 1
}

func (g *glbBuilder) floats(kind string, width int, bounds bool, values ...float32) int {
	return g.add(kind, 5126, values, width, bounds)
}

// box adds a unit cube about its centre, with flat normals and one UV tile per face, and returns its attributes and indices.
func (g *glbBuilder) box() (attributes map[string]any, indices int) {
	var pos, nor, uv []float32
	var idx []uint16
	for k, f := range [][3][3]float32{
		{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, {{-1, 0, 0}, {0, 0, 1}, {0, 1, 0}}, {{0, 1, 0}, {0, 0, 1}, {1, 0, 0}},
		{{0, -1, 0}, {1, 0, 0}, {0, 0, 1}}, {{0, 0, 1}, {1, 0, 0}, {0, 1, 0}}, {{0, 0, -1}, {0, 1, 0}, {1, 0, 0}},
	} {
		b := uint16(4 * k)
		for _, c := range [][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			for i := range 3 {
				pos = append(pos, (f[0][i]+c[0]*f[1][i]+c[1]*f[2][i])/2)
			}
			nor = append(nor, f[0][:]...)
			uv = append(uv, (float32(k%3)+.05+.45*(c[0]+1))/3, (float32(k/3)+.05+.45*(c[1]+1))/2)
		}
		idx = append(idx, b, b+1, b+2, b, b+2, b+3)
	}
	return map[string]any{"POSITION": g.floats("VEC3", 3, true, pos...), "NORMAL": g.floats("VEC3", 3, false, nor...), "TEXCOORD_0": g.floats("VEC2", 2, false, uv...)}, g.add("SCALAR", 5123, idx, 1, false)
}

// pack returns doc with what g collected as a .glb.
func (g *glbBuilder) pack(doc map[string]any) []byte {
	doc["asset"] = map[string]any{"version": "2.0"}
	doc["scene"] = 0
	doc["scenes"] = []any{map[string]any{"name": "Scene", "nodes": []int{0}}}
	doc["bufferViews"], doc["accessors"], doc["buffers"] = g.views, g.accessors, []any{map[string]any{"byteLength": len(g.bin)}}
	b, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return scenecore1.PackGLB(b, g.bin)
}

func material(name string, r, g, b, metal float64) any {
	return map[string]any{"name": name, "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{r, g, b, 1}, "metallicFactor": metal}}
}

// boxGLB is a closed cube that reaches into the top of the crate of modelNodesFixture.
func boxGLB() []byte {
	var g glbBuilder
	attributes, indices := g.box()
	return g.pack(map[string]any{
		"nodes":     []any{map[string]any{"name": "cutter", "mesh": 0, "translation": []float64{.3, .9, .1}, "scale": []float64{.4, .5, .6}}},
		"meshes":    []any{map[string]any{"name": "cutter", "primitives": []any{map[string]any{"attributes": attributes, "indices": indices, "material": 0}}}},
		"materials": []any{material("cut", .5, .5, .5, 0)},
	})
}

const trimSheet = `width: 2.0
size: 1024
padding: 2
strips:
  - {name: top_cap, v0: 0.0, v1: 0.45, match: top}
  - {name: wall_panel, v0: 0.45, v1: 0.85, match: sides, tileU: true}
  - {name: baseboard, v0: 0.85, v1: 1.0, match: bottom}
`

// soundWAV is a second of a tone that fades in twice, at 8 kHz in 16 bits.
func soundWAV() []byte {
	pcm := make([]int16, 8000)
	for i := range pcm {
		pcm[i] = int16(9000 * math.Sin(float64(i)*.3) * float64(i%4000) / 4000)
	}
	size := uint32(2 * len(pcm))
	b := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, 36+size)...)
	b = append(b, "WAVEfmt "...)
	b, _ = binary.Append(b, binary.LittleEndian, struct {
		Size                 uint32
		Format, Channels     uint16
		Rate, BytesPerSecond uint32
		BytesPerFrame, Bits  uint16
	}{16, 1, 1, 8000, 16000, 2, 16})
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, size)
	b, _ = binary.Append(b, binary.LittleEndian, pcm)
	return b
}

// modelNodesFixture is a model with one named root node, children, an empty socket node with extras, a collision-only node and an animation: a crate with a lid, or, with rigged, a box column skinned to two bones with a morph target and two clips. With camera its root also holds a camera and a light.
func modelNodesFixture(camera, rigged bool) []byte {
	var g glbBuilder
	doc := map[string]any{"materials": []any{material("wood", .6, .4, .2, 0), material("iron", .4, .4, .45, 1)}}
	key := func(kind string, width int, values ...float32) any {
		return map[string]any{"input": g.floats("SCALAR", 1, true, 0, 1), "output": g.floats(kind, width, false, values...)}
	}
	channel := func(sampler, node int, path string) any {
		return map[string]any{"sampler": sampler, "target": map[string]any{"node": node, "path": path}}
	}
	socket := map[string]any{"name": "grip", "translation": []float64{.6, 0, 0}, "extras": map[string]any{"slot": "hand"}}
	var root map[string]any
	var nodes []any
	if !rigged {
		attributes, indices := g.box()
		mesh := func(name string, material int) any {
			return map[string]any{"name": name, "primitives": []any{map[string]any{"attributes": attributes, "indices": indices, "material": material}}}
		}
		doc["meshes"] = []any{mesh("body", 0), mesh("lid", 1)}
		root = map[string]any{"name": "prop", "translation": []float64{0, .5, 0}, "children": []int{1, 2, 3}, "extras": map[string]any{"tag": "root"}}
		nodes = []any{root, map[string]any{"name": "body", "mesh": 0}, map[string]any{"name": "lid", "mesh": 1, "translation": []float64{0, .8, 0}, "scale": []float64{.5, .5, .5}}, socket}
		doc["animations"] = []any{map[string]any{"name": "open", "samplers": []any{key("VEC3", 3, 0, .8, 0, 0, 1.2, 0)}, "channels": []any{channel(0, 2, "translation")}}}
	} else {
		var pos, nor, uv, weights, smile []float32
		var joints, idx []uint16
		for side := range 4 {
			sin, cos := math.Sincos(float64(side) * math.Pi / 2)
			n := [2]float32{float32(math.Round(sin)), float32(math.Round(cos))}
			b := uint16(len(pos) / 3)
			for row := range 5 {
				for _, c := range []float32{-1, 1} {
					y := float32(row) / 2
					w := min(1, max(0, y-.5))
					pos = append(pos, .2*(n[0]+c*n[1]), y, .2*(n[1]-c*n[0]))
					nor = append(nor, n[0], 0, n[1])
					uv = append(uv, (float32(side)+.5+.45*c)/4, .05+.225*float32(row))
					weights = append(weights, 1-w, w, 0, 0)
					joints = append(joints, 0, 1, 0, 0)
					smile = append(smile, 0, 0, max(0, y-1.5)/5)
				}
			}
			for row := range uint16(4) {
				i := b + 2*row
				idx = append(idx, i, i+1, i+3, i, i+3, i+2)
			}
		}
		doc["meshes"] = []any{map[string]any{"name": "body", "weights": []float64{0}, "extras": map[string]any{"targetNames": []string{"smile"}}, "primitives": []any{map[string]any{
			"attributes": map[string]any{
				"POSITION": g.floats("VEC3", 3, true, pos...), "NORMAL": g.floats("VEC3", 3, false, nor...), "TEXCOORD_0": g.floats("VEC2", 2, false, uv...),
				"JOINTS_0": g.add("VEC4", 5123, joints, 4, false), "WEIGHTS_0": g.floats("VEC4", 4, false, weights...),
			},
			"indices": g.add("SCALAR", 5123, idx, 1, false), "material": 0,
			"targets": []any{map[string]any{"POSITION": g.floats("VEC3", 3, true, smile...)}},
		}}}}
		doc["skins"] = []any{map[string]any{"name": "rig", "joints": []int{2, 3}, "inverseBindMatrices": g.floats("MAT4", 16, false,
			1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
			1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, -1, 0, 1)}}
		root = map[string]any{"name": "hero", "children": []int{1, 2}}
		nodes = []any{root, map[string]any{"name": "body", "mesh": 0, "skin": 0}, map[string]any{"name": "hips", "children": []int{3}}, map[string]any{"name": "spine", "translation": []float64{0, 1, 0}, "children": []int{4}}, socket}
		doc["animations"] = []any{
			map[string]any{"name": "wave", "samplers": []any{key("VEC4", 4, 0, 0, 0, 1, 0, 0, .28, .96), key("SCALAR", 1, 0, 1)}, "channels": []any{channel(0, 3, "rotation"), channel(1, 1, "weights")}},
			map[string]any{"name": "turn", "samplers": []any{key("VEC4", 4, 0, 0, 0, 1, 0, .28, 0, .96)}, "channels": []any{channel(0, 2, "rotation")}},
		}
	}
	hull, corners := g.box()
	doc["meshes"] = append(doc["meshes"].([]any), map[string]any{"name": "hull", "primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": hull["POSITION"]}, "indices": corners}}})
	root["children"] = append(root["children"].([]int), len(nodes))
	nodes = append(nodes, map[string]any{"name": "body-convcolonly", "mesh": len(doc["meshes"].([]any)) - 1})
	if camera {
		root["children"] = append(root["children"].([]int), len(nodes), len(nodes)+1)
		nodes = append(nodes,
			map[string]any{"name": "shot", "camera": 0, "translation": []float64{0, 1, 4}},
			map[string]any{"name": "lamp", "translation": []float64{0, 2, 0}, "extensions": map[string]any{"KHR_lights_punctual": map[string]any{"light": 0}}})
		doc["cameras"] = []any{map[string]any{"name": "Hero lens", "type": "perspective", "perspective": map[string]any{"yfov": .7, "znear": .05, "aspectRatio": 1.5}}}
		doc["extensionsUsed"] = []string{"KHR_lights_punctual"}
		doc["extensions"] = map[string]any{"KHR_lights_punctual": map[string]any{"lights": []any{map[string]any{"name": "Bulb", "type": "point", "color": []float64{1, .8, .5}, "intensity": 20, "range": 4}}}}
	}
	doc["nodes"] = nodes
	return g.pack(doc)
}
