package clitests8

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// helpOverviewBudget is the most bytes the kiln help overview may take, so an agent harness that cuts tool output short still shows all of it.
const helpOverviewBudget = 8000

// helpEvalTasks are tasks as a user asks an agent for them, each with the commands that do the job; kiln help -search must rank one of them in its top five.
var helpEvalTasks = []struct {
	task string
	want []string
}{
	{"reduce the triangle count of this model for mobile", []string{"lodgen", "budgetfit", "meshdecimate", "mesh"}},
	{"make the texture tile without seams", []string{"texseamless"}},
	{"add a walk cycle to my rigged character", []string{"clip"}},
	{"check the glb fits a web budget", []string{"check"}},
	{"convert an fbx from mixamo to glb", []string{"convert"}},
	{"unwrap the UVs of my mesh", []string{"uv", "unwrap"}},
	{"render a turnaround sheet of my model from every side", []string{"views"}},
	{"make a 360 degree spinning gif of the model", []string{"turntable"}},
	{"rig my character mesh with a humanoid skeleton", []string{"rig", "skinbind"}},
	{"retarget a mocap bvh onto my character", []string{"retarget"}},
	{"export the scene to fbx for unity", []string{"export"}},
	{"bake the high poly detail into a normal map on the low poly mesh", []string{"bakemaps"}},
	{"generate LODs for my game asset", []string{"lodgen"}},
	{"fix holes and non-manifold geometry in a scanned mesh", []string{"meshclean", "cap", "mesh"}},
	{"turn concept art into reference images", []string{"reference"}},
	{"compare my model's silhouette to the concept art", []string{"compare"}},
	{"make a sprite sheet of the character for a 2D game", []string{"sprite"}},
	{"create collision hulls for physics", []string{"hull", "collision"}},
	{"bake a navmesh for the level", []string{"navmesh"}},
	{"pack the occlusion roughness metallic maps into one texture", []string{"texpack"}},
	{"create a tileable procedural PBR material", []string{"texture"}},
	{"preview a material on a shader ball", []string{"material"}},
	{"import an obj file into a scene", []string{"import"}},
	{"smooth a lumpy mesh", []string{"smooth"}},
	{"mirror the left half of the mesh to the right", []string{"mirror"}},
	{"boolean subtract one mesh from another", []string{"boolean"}},
	{"bevel the hard edges of the prop", []string{"bevel"}},
	{"subdivide the mesh for a smoother surface", []string{"subdiv"}},
	{"set the pivot to the bottom center of the model", []string{"pivot"}},
	{"make the model watertight with a uniform remesh", []string{"remesh"}},
	{"retopologize the sculpt into quads", []string{"quadremesh"}},
	{"find free HDRIs and models to download", []string{"assets"}},
	{"check the rig's skin weights for errors", []string{"rigcheck"}},
	{"add lip sync to the character from dialogue", []string{"lip"}},
	{"extract root motion from the run animation", []string{"rootmotion"}},
	{"create blendshapes for facial expressions", []string{"shape", "morph"}},
	{"bake lightmaps for the static level geometry", []string{"bake", "lightbake"}},
	{"give my scene an atmospheric lighting mood", []string{"mood", "lighting"}},
	{"make a physical sky hdr", []string{"sky"}},
	{"generate a procedural tree", []string{"gen mesh tree"}},
	{"scatter rocks across the terrain", []string{"scatter", "ecosystem"}},
	{"make an app icon from my model", []string{"appicon"}},
	{"make inventory item icons for an rpg", []string{"icon"}},
	{"validate a gltf file against the specification", []string{"gltfcheck"}},
	{"measure the wall thickness for 3d printing", []string{"inspect", "check"}},
	{"build a hard-surface part from a cad file", []string{"cad"}},
	{"sculpt an organic creature", []string{"sculpt"}},
	{"combine sculpted and cad parts into one model", []string{"assemble"}},
	{"trim dead frames at the start of an animation clip", []string{"animtrim"}},
	{"shrink the textures inside a glb to save memory", []string{"glbopt"}},
	{"make the character's hair swing with spring bones", []string{"spring"}},
	{"render the cutscene's frames to an mp4", []string{"frames"}},
	{"fit the sculpt's numbers to match the reference silhouettes", []string{"fit"}},
	{"paint the concept art onto the model's textures", []string{"project"}},
	{"merge several glb files into one", []string{"merge"}},
	{"reduce draw calls by combining materials into an atlas", []string{"atlas", "matops", "glbopt"}},
	{"paint a noise mask into vertex colours", []string{"vcolor"}},
	{"apply a calibrated gold material preset to a model", []string{"matswap"}},
	{"rename skeleton bones", []string{"animrename", "retargetmap"}},
	{"simulate cloth draping over a character", []string{"clothsim", "garment"}},
	{"break a mesh into voronoi fracture pieces", []string{"destruct"}},
	{"show the yaml format reference for sculpt files", []string{"spec"}},
	{"start a new character project from a template", []string{"init"}},
	{"generate a wooden barrel prop", []string{"gen mesh barrel"}},
	{"generate a red clay texture", []string{"gen tex dirt"}},
	{"rug", []string{"gen tex carpet"}},
	{"fur", []string{"fur"}},
	{"plush", []string{"fur", "sculpt"}},
	{"fluffy", []string{"fur"}},
	{"carpet", []string{"gen tex carpet"}},
}

// helpEverydayTasks are tasks worded by somebody who did not know how search works, as people talk rather than in the words of the summaries, each with every command that does the job; kiln help -search must rank one of them in its top three for most.
var helpEverydayTasks = []struct {
	task string
	want []string
}{
	{"some faces show up black or inside out", []string{"meshflip", "meshclean", "mesh"}},
	{"cut this down to 5000 triangles", []string{"meshdecimate", "mesh", "lowpoly", "budgetfit"}},
	{"I only modelled the left side, make the right", []string{"mirror", "mesh"}},
	{"round off the sharp corners of my crate", []string{"bevel", "stack"}},
	{"texture looks stretched on the sides of my rock", []string{"triplanar", "uv", "unwrap"}},
	{"get rid of the green screen behind my picture", []string{"texchroma", "spriteframes"}},
	{"change the blue shirt in this picture to red", []string{"texcolorize", "texpaletteswap"}},
	{"turn a photo into 8-bit art", []string{"texpixelate", "texquantize"}},
	{"make bumps from a black and white picture", []string{"texheight2normal", "texheightbake", "displace"}},
	{"split the wheels off my car so they turn", []string{"vehiclerig"}},
	{"put a skeleton inside my character", []string{"rig", "skinbind", "character"}},
	{"walk cycle jumps when it starts over", []string{"animloop"}},
	{"play the attack twice as fast", []string{"animspeed"}},
	{"her feet slide on the floor when walking", []string{"rigik"}},
	{"spinning gif of my sword", []string{"turntable"}},
	{"show the model from every side", []string{"views", "turntable", "showcase"}},
	{"flash white when an enemy gets hit", []string{"texspritetint"}},
	{"little pictures for the inventory slots", []string{"icon"}},
	{"show which xbox button to press", []string{"prompts"}},
	{"beep when you grab a coin", []string{"sfx"}},
	{"enemies need to know where they can walk", []string{"navmesh", "rtsmap"}},
	{"a road that follows the hills", []string{"road", "roadnet"}},
	{"players keep falling off the map edge", []string{"playbounds"}},
	{"cape and ponytail should swing as she runs", []string{"spring", "clip", "clothsim"}},
	{"make it load faster on a phone", []string{"glbopt", "budgetfit"}},
	{"can colour blind players tell the teams apart", []string{"palettecheck", "texcolorblind"}},
	{"bring in my photoshop layers", []string{"texatlas"}},
	{"open a blender file here", []string{"import", "convert"}},
	{"old pirate ship with sails", []string{"gen mesh galleon", "gen mesh ship", "gen mesh junkship", "gen kit ship"}},
	{"coop for my chickens", []string{"gen mesh henhouse"}},
	{"red street thing firemen plug hoses into", []string{"gen mesh hydrant", "gen kit firestation"}},
	{"player for old vinyl records", []string{"gen mesh recordplayer", "gen mesh gramophone", "gen kit recordshop"}},
	{"logs burning at a camp site", []string{"gen mesh campfire", "gen mesh bonfire", "gen mesh firepit", "gen kit camp"}},
	{"box full of gold coins", []string{"gen mesh chest", "gen mesh treasurepile", "gen kit loot"}},
	{"church window with coloured glass", []string{"gen tex stainedglass"}},
	{"wet street after rain", []string{"gen tex asphalt", "gen tex cobblestone"}},
	{"worn blue jeans", []string{"gen tex denim", "gen tex fabric"}},
	{"glowing melted rock", []string{"gen tex lava", "gen tex volcanicrock"}},
	{"rooms inside a space station", []string{"gen kit space"}},
	{"tunnels full of old bones", []string{"gen kit catacomb", "gen mesh catacombs", "gen mesh crypt"}},
	{"模型太大了，改成两米高", []string{"pivot", "mesh"}},
	{"把这根柱子拧成麻花", []string{"bend", "mesh"}},
	{"把模型摊平，方便画贴图", []string{"uv", "unwrap", "mesh"}},
	{"去掉照片里的阴影，好当贴图用", []string{"texdelight"}},
	{"像素图放大以后不要糊", []string{"texpixelscale"}},
	{"让角色的手握住剑柄", []string{"grip"}},
	{"一整段动画切成跑、跳、待机", []string{"animsplit"}},
	{"画一张带尺寸的图纸", []string{"draw"}},
	{"画卡牌游戏的牌面", []string{"cardface"}},
	{"做手机应用的图标", []string{"appicon"}},
	{"爆炸的时候让手柄震一下", []string{"rumble"}},
	{"旗子被风吹得飘起来", []string{"clothsim", "gen mesh flag"}},
	{"画面闪得太厉害会不会伤到玩家", []string{"flashcheck"}},
	{"看看这两个模型哪里不一样", []string{"meshdiff"}},
	{"村口的水井", []string{"gen mesh well", "gen kit farm"}},
	{"一把武士刀", []string{"gen mesh katana", "gen mesh sword"}},
	{"游乐园的过山车", []string{"gen mesh rollercoaster"}},
	{"生锈的铁皮", []string{"gen tex rust", "gen tex rustysteel"}},
	{"白色大理石地板", []string{"gen tex marble", "gen tex marbletile"}},
	{"寿司店里的摆设", []string{"gen kit izakaya"}},
	{"copy one fence post twenty times in a row", []string{"array", "mesh", "curve", "pathplace"}},
	{"my scan has gaps in it, close them up", []string{"cap", "meshclean", "gridfill", "mesh"}},
	{"cut the statue in half at the waist", []string{"bisect"}},
	{"drill holes through a metal plate", []string{"boolean", "knife", "cad", "stack"}},
	{"bricks look bigger on one wall than another", []string{"texel", "uvfix", "triplanar"}},
	{"put the sculpt's fine detail on the game mesh", []string{"bakemaps", "multires"}},
	{"bumps look inside out in Unreal", []string{"texnormalfix", "texchannel"}},
	{"it looks too shiny, make it duller", []string{"matswap", "texroughness"}},
	{"you can see the edges when my grass photo repeats", []string{"texseamless", "texsynth"}},
	{"elbow caves in when the arm bends", []string{"corrective", "dqs", "helperbone"}},
	{"smile and blink shapes for a face", []string{"morph", "shape", "mesh"}},
	{"put a mixamo dance on my own character", []string{"retarget"}},
	{"make the lips move to this recording", []string{"lip"}},
	{"hero should fall down limp when killed", []string{"ragdoll", "clip"}},
	{"save the cutscene as a video", []string{"frames"}},
	{"is my picture too dark", []string{"scopes", "texhist"}},
	{"clouds and hills scroll at different speeds", []string{"parallax"}},
	{"turn my 3d knight into 8 direction sprites", []string{"sprite"}},
	{"buttons and sliders for a game menu", []string{"uikit", "uiscreens"}},
	{"some clips are louder than others", []string{"audiopack"}},
	{"happy tune for the title screen", []string{"music"}},
	{"spread trees and rocks over a hillside", []string{"scatter", "ecosystem", "instancer"}},
	{"build my real neighbourhood from map data", []string{"osm"}},
	{"dump a pile of rocks on the ground", []string{"settle", "rigidbody"}},
	{"crate bursts into pieces when shot", []string{"destruct"}},
	{"which files in the project are never used", []string{"assetgraph"}},
	{"simpler copies for when it is far away", []string{"lodgen", "mesh", "lodpack", "billboard"}},
	{"save it as stl for my 3d printer", []string{"export", "mesh"}},
	{"house made of ice blocks", []string{"gen mesh igloo", "gen kit arctic"}},
	{"machine that sells cold drinks", []string{"gen mesh vending", "gen kit arcade", "gen kit izakaya"}},
	{"thing that throws rocks at castle walls", []string{"gen mesh catapult", "gen mesh trebuchet", "gen kit siege"}},
	{"alien flying disc", []string{"gen mesh ufo"}},
	{"rolling bed for patients", []string{"gen mesh gurney", "gen kit clinic"}},
	{"giant walking robot with guns", []string{"gen mesh mech", "gen mesh robot"}},
	{"gun from pirate times", []string{"gen mesh flintlock"}},
	{"dragon skin", []string{"gen tex scale", "gen tex skin"}},
	{"army uniform pattern", []string{"gen tex camo"}},
	{"spooky burial ground", []string{"gen kit graveyard", "gen mesh graveyard", "gen mesh grave"}},
	{"cake and pastry shop", []string{"gen kit patisserie", "gen kit bakery", "gen mesh bakery"}},
	{"everything for a small farm", []string{"gen kit farm"}},
	{"做成我的世界那种方块风格", []string{"voxelize"}},
	{"给石头盖上一层积雪", []string{"snow"}},
	{"把灯光和影子烤进贴图", []string{"bake", "lightbake", "bakemaps"}},
	{"卡车太新了，弄旧弄脏一点", []string{"texweather"}},
	{"皮肤老是从衣服里穿出来", []string{"hidemask", "mask"}},
	{"让金币一边转一边上下飘", []string{"animprop"}},
	{"动作左右反过来", []string{"animmirror"}},
	{"给模型拍张照片看看", []string{"render", "views", "showcase", "preview"}},
	{"把鼠标箭头换成自己的样式", []string{"cursor"}},
	{"汽车加速时发动机的声音", []string{"enginesound"}},
	{"从早到晚天色慢慢变化", []string{"daylight"}},
	{"做一片有山有谷的地面", []string{"terrain"}},
	{"一碰就晃的果冻", []string{"softbody"}},
	{"想把做好的人物放进 VRChat", []string{"ugc", "vrm"}},
	{"竹子做的篱笆", []string{"gen mesh bamboofence", "gen kit dojo"}},
	{"打麻将的桌子", []string{"gen mesh mahjong"}},
	{"消防车", []string{"gen mesh firetruck"}},
	{"踩满脚印的雪地", []string{"gen tex snow"}},
	{"日式榻榻米", []string{"gen tex tatami", "gen tex carpet"}},
	{"关犯人的牢房", []string{"gen kit prison", "gen mesh prison", "gen mesh dungeoncell", "gen mesh dungeon"}},
}

// helpCommandExists reports whether kiln help -search may list name: a command of the table, or a generator of kiln gen such as gen mesh barrel.
func helpCommandExists(name string) bool {
	if f := strings.Fields(name); len(f) == 3 && f[0] == "gen" {
		return cligen.Lookup(f[1], f[2]) != nil
	}
	return cliassetgraph.Lookup(name) != nil
}

// helpSearchMatches runs kiln help -search query -json and returns the names it ranks, best first.
func helpSearchMatches(t *testing.T, query string) []string {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, "help", "-search", query, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln help -search %q: exit %d, stderr %q", query, code, stderr)
	}
	var doc struct {
		OK      bool   `json:"ok"`
		Command string `json:"command"`
		Query   string `json:"query"`
		Matches []struct {
			Name  string  `json:"name"`
			Score float64 `json:"score"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.OK || doc.Command != "help" || doc.Query != query {
		t.Fatalf("kiln help -search %q -json: %v\n%s", query, err, stdout)
	}
	names := make([]string, len(doc.Matches))
	for i, m := range doc.Matches {
		names[i] = m.Name
		if i > 0 && m.Score > doc.Matches[i-1].Score {
			t.Errorf("kiln help -search %q ranks %s (%g) below %s (%g)", query, m.Name, m.Score, names[i-1], doc.Matches[i-1].Score)
		}
	}
	return names
}

// TestHelpSearchEval holds kiln help -search to realistic tasks: for at least 90% of them, a command that does the job is in the top five. It logs the top-1 and top-5 hit rates and the tasks that miss.
func TestHelpSearchEval(t *testing.T) {
	if len(helpEvalTasks) < 40 {
		t.Fatalf("%d tasks; the eval needs at least 40", len(helpEvalTasks))
	}
	top1, top5 := 0, 0
	for _, task := range helpEvalTasks {
		for _, w := range task.want {
			if !helpCommandExists(w) {
				t.Errorf("task %q expects kiln %s, which is no command", task.task, w)
			}
		}
		got := helpSearchMatches(t, task.task)
		for _, name := range got {
			if _, merged := clicore.MergedInto(name); merged {
				t.Errorf("kiln help -search %q lists %s, which was merged", task.task, name)
			}
		}
		top := got[:min(5, len(got))]
		if len(top) > 0 && slices.Contains(task.want, top[0]) {
			top1++
		}
		if slices.ContainsFunc(top, func(n string) bool { return slices.Contains(task.want, n) }) {
			top5++
		} else {
			t.Logf("miss: %q wants %v, top five %v", task.task, task.want, top)
		}
	}
	n := len(helpEvalTasks)
	t.Logf("kiln help -search eval: top-1 %d/%d (%.1f%%), top-5 %d/%d (%.1f%%)", top1, n, 100*float64(top1)/float64(n), top5, n, 100*float64(top5)/float64(n))
	if top5*10 < n*9 {
		t.Errorf("top-5 hit rate %d/%d is below 90%%", top5, n)
	}
}

// TestHelpSearchEveryday holds kiln help -search to tasks in everyday English and Chinese: for at least 80% of those of each language, a command that does the job is in the top three.
func TestHelpSearchEveryday(t *testing.T) {
	hits, all := map[bool]int{}, map[bool]int{}
	for _, task := range helpEverydayTasks {
		for _, name := range task.want {
			if !helpCommandExists(name) {
				t.Errorf("%q wants %s, which is no command", task.task, name)
			}
		}
		got := helpSearchMatches(t, task.task)
		chinese := strings.ContainsFunc(task.task, func(r rune) bool { return unicode.Is(unicode.Han, r) })
		all[chinese]++
		if top := got[:min(3, len(got))]; slices.ContainsFunc(top, func(n string) bool { return slices.Contains(task.want, n) }) {
			hits[chinese]++
		} else {
			t.Logf("kiln help -search %q: the top three are %v, want one of %v", task.task, top, task.want)
		}
	}
	for chinese, n := range all {
		if 100*hits[chinese] < 80*n {
			t.Errorf("a right command is in the top three for %d of %d tasks (Chinese: %t), want 80%%", hits[chinese], n, chinese)
		}
	}
}

// TestSearchSaidNames holds internal/cli/clicore/searchsaid.tsv to the commands and generators: each has a line of everyday phrases, and each line names one.
func TestSearchSaidNames(t *testing.T) {
	said := map[string]bool{}
	for _, name := range clicore.SaidNames() {
		said[name] = true
		if !helpCommandExists(name) {
			t.Errorf("searchsaid.tsv has a line for %s, which is no command or generator: delete it, or give its phrases to the command it was merged into", name)
		}
	}
	for _, g := range cligen.Catalog {
		if !said[g.Name()] {
			t.Errorf("searchsaid.tsv has no line for %s: add its everyday English and Chinese phrases", g.Name())
		}
	}
	for _, c := range cliassetgraph.Commands {
		if !said[c.Name] {
			t.Errorf("searchsaid.tsv has no line for %s: add its everyday English and Chinese phrases", c.Name)
		}
	}
}

// TestHelpSearchWholeWordsFirst ranks a topic whose name or summary has the query as a whole word above one whose name only holds it inside a word: rug finds the carpets before corrugated.
func TestHelpSearchWholeWordsFirst(t *testing.T) {
	got := helpSearchMatches(t, "rug")
	carpet := slices.Index(got, "gen tex carpet")
	if carpet < 0 {
		t.Fatalf("kiln help -search rug: %v lacks gen tex carpet", got)
	}
	for i, name := range got {
		if strings.HasPrefix(name, "gen tex corrugated") && i < carpet {
			t.Errorf("kiln help -search rug ranks %s above gen tex carpet: %v", name, got)
		}
	}
}

// TestHelpSearchTasks holds the tasks worded in none of the words of the right command's summary to rank it in the top three.
func TestHelpSearchTasks(t *testing.T) {
	for _, c := range []struct {
		task string
		want []string
	}{
		{"recolour a material", []string{"matswap"}},
		{"recolor a material", []string{"matswap"}},
		{"change the colour of a model", []string{"matswap"}},
		{"change the car's paint color", []string{"matswap"}},
		{"human body", []string{"gen mesh mannequin"}},
		{"a base mesh to sculpt", []string{"gen mesh mannequin"}},
		{"drop shadow", []string{"texoutline"}},
		{"unwrap", []string{"uv"}},
		{"make a sword", []string{"gen mesh sword"}},
		{"make a wooden crate prop with beveled edges", []string{"gen mesh crate"}},
		{"make a normal map from a height map", []string{"texheight2normal"}},
		{"turn a normal map into a height map", []string{"texnormal2height"}},
		{"bake ambient occlusion into a texture", []string{"bakemaps"}},
		{"reduce triangle count to 5000", []string{"meshdecimate"}},
		{"lower the poly count of a model", []string{"meshdecimate"}},
		{"compress a glb file for the web", []string{"glbopt"}},
		{"make a cube", []string{"cad"}},
		{"make a simple box", []string{"cad"}},
		{"basic shapes", []string{"cad"}},
		{"model a table from boxes and cylinders", []string{"cad"}},
		{"make a hard surface part", []string{"cad"}},
		{"make a walk cycle animation", []string{"clip"}},
		{"attack animation", []string{"clip"}},
		{"ui buttons", []string{"uikit"}},
		{"mouse cursor", []string{"cursor"}},
		{"sound effect", []string{"sfx"}},
		{"game music", []string{"music"}},
		{"level of detail", []string{"lodgen"}},
		{"LOD", []string{"lodgen"}},
		{"thumbnail", []string{"render", "icon"}},
		{"modular level kit", []string{"modular"}},
		{"modular level kit", []string{"gen kit arch"}},
		{"fishing boat", []string{"gen mesh fishingboat"}},
		{"turn the model into lego style voxels", []string{"voxelize"}},
		{"scale a model to 1.8 metres tall", []string{"pivot"}},
		{"xbox controller button icons", []string{"prompts"}},
		{"place trees on the terrain", []string{"scatter", "ecosystem"}},
		{"把模型减面到一半", []string{"meshdecimate"}},
		{"生成一把剑", []string{"gen mesh sword"}},
		{"剑", []string{"gen mesh sword"}},
		{"草地", []string{"gen tex grass", "gen mesh grass"}},
		{"给角色绑定骨骼", []string{"rig", "skinbind"}},
		{"做一个走路动画", []string{"clip"}},
		{"压缩 glb 文件大小", []string{"glbopt"}},
		{"高度图转法线贴图", []string{"texheight2normal"}},
		{"背景音乐", []string{"music"}},
		{"挡浪墙", []string{"gen mesh seawall"}},
		{"护岸", []string{"gen mesh seawall"}},
		{"裁掉动画前半秒", []string{"animtrim"}},
		{"trim the start of an animation", []string{"animtrim"}},
		{"烟雾序列帧", []string{"gen tex flipbook"}},
		{"烟雾动画图", []string{"gen tex flipbook"}},
		{"give the character a weapon", []string{"socket"}},
		{"attach a sword to the hand", []string{"socket"}},
		{"attach a sword to a character's hand", []string{"socket"}},
		{"角色拿武器", []string{"socket"}},
		{"武器挂到手上", []string{"socket"}},
		{"补上模型的破洞", []string{"cap"}},
		{"让这个模型变光滑一点", []string{"smooth"}},
		{"让这个角色挥手", []string{"clip"}},
		{"让角色跳跃", []string{"clip"}},
		{"给箱子倒圆角", []string{"bevel"}},
		{"把动画拆开", []string{"animsplit"}},
		{"make this character wave", []string{"clip"}},
		{"wave hand", []string{"clip"}},
		{"make the character jump", []string{"clip"}},
		{"make him jump", []string{"clip"}},
		{"make the character attack", []string{"clip"}},
		{"把这个模型减到5000面", []string{"meshdecimate"}},
		{"模型减到5000个三角面", []string{"meshdecimate"}},
		{"降到一万面", []string{"meshdecimate"}},
		{"给模型换个颜色", []string{"matswap"}},
		{"换颜色", []string{"matswap"}},
		{"改颜色", []string{"matswap"}},
		{"make the surface shiny gold", []string{"matswap"}},
		{"blow up this mesh into fragments", []string{"destruct"}},
		{"explode mesh into fragments", []string{"destruct"}},
		{"break mesh into fragments", []string{"destruct"}},
		{"把模型炸成碎片", []string{"destruct"}},
		{"地形上撒树和石头", []string{"scatter"}},
		{"检查这个模型在手机上会不会太重", []string{"perf"}},
		{"把图片缩小一半", []string{"texpack"}},
		{"调整图片大小", []string{"texpack"}},
		{"把这张图去掉背景", []string{"texchroma"}},
		{"把椅子降到地面", []string{"meshground"}},
		{"缩小模型", []string{"pivot"}},
		{"make a bolt with threads", []string{"cad"}},
		{"hex bolt M8", []string{"cad"}},
		{"nut and bolt", []string{"cad"}},
		{"screw thread", []string{"cad"}},
		{"threaded hole", []string{"cad"}},
		{"螺丝", []string{"cad"}},
		{"螺纹孔", []string{"cad"}},
		{"depth map", []string{"render", "frames"}},
		{"depth pass", []string{"render", "frames"}},
		{"AOV", []string{"render", "frames"}},
		{"深度图", []string{"render", "frames"}},
		{"print the version", []string{"version"}},
		{"查看版本", []string{"version"}},
	} {
		got := helpSearchMatches(t, c.task)
		if top := got[:min(3, len(got))]; !slices.ContainsFunc(top, func(n string) bool { return slices.Contains(c.want, n) }) {
			t.Errorf("kiln help -search %q: the top three are %v, want one of %v", c.task, top, c.want)
		}
	}
}

// TestHelpSearchMotions puts the operation of kiln clip first for the name of a motion alone, before the command and the textures of that name, and leaves longer queries as they are.
func TestHelpSearchMotions(t *testing.T) {
	for _, op := range []string{"wave", "waves", "cheer", "walk", "turn"} {
		if got := helpSearchMatches(t, op); len(got) == 0 || got[0] != "clip "+strings.TrimSuffix(op, "s") {
			t.Errorf("kiln help -search %q: %v, want its clip first", op, got[:min(3, len(got))])
		}
	}
	if got := helpSearchMatches(t, "wave"); !slices.Contains(got[:3], "wave") {
		t.Errorf("kiln help -search wave lost the command wave: %v", got[:3])
	}
	if got := helpSearchMatches(t, "ripples and waves on water"); strings.HasPrefix(got[0], "clip") {
		t.Errorf("waves on water find %s", got[0])
	}
}

// TestHelpSearchFormats ranks first the command that turns one format into another, by which way round the query names them.
func TestHelpSearchFormats(t *testing.T) {
	for query, want := range map[string]string{
		"OBJ 转 GLB": "convert", "FBX转GLB": "convert", "convert obj to glb": "convert", "GLB转FBX": "export", "GLB to OBJ": "export",
	} {
		if got := helpSearchMatches(t, query); len(got) == 0 || got[0] != want {
			t.Errorf("kiln help -search %q: %v, want %s first", query, got[:min(3, len(got))], want)
		}
	}
}

// TestHelpSearchHomesAndAngles leads a house, a home or a village to the generators that make houses, a village scene to the commands that lay models out as well, and several angles to views.
func TestHelpSearchHomesAndAngles(t *testing.T) {
	for _, c := range []struct {
		task string
		want []string
		top  int
	}{
		{"house", []string{"gen mesh cabin", "gen mesh building"}, 3},
		{"home", []string{"gen mesh cabin", "gen mesh building"}, 3},
		{"village", []string{"gen mesh cabin", "gen mesh building"}, 3},
		{"village house", []string{"gen mesh cabin", "gen mesh building"}, 3},
		{"village", []string{"gen kit viking"}, 5},
		{"village scene", []string{"gen mesh cabin", "gen mesh building", "merge", "scatter"}, 8},
		{"several angles", []string{"views"}, 1},
		{"see my model from several angles", []string{"views"}, 3},
	} {
		got := helpSearchMatches(t, c.task)
		for _, want := range c.want {
			if top := got[:min(c.top, len(got))]; !slices.Contains(top, want) {
				t.Errorf("kiln help -search %q: the top %d are %v, want %s among them", c.task, c.top, top, want)
			}
		}
	}
}

// TestHelpSearchKinds searches for every generator by its kind alone: kiln help -search and kiln gen -search rank it in the top three.
func TestHelpSearchKinds(t *testing.T) {
	for _, g := range cligen.Catalog {
		if top := helpSearchMatches(t, g.Kind); !slices.Contains(top[:min(3, len(top))], g.Name()) {
			t.Errorf("kiln help -search %s: kiln %s is not in the top three of %v", g.Kind, g.Name(), top)
		}
		var top []string
		for _, m := range cligen.Search(g.Kind, "") {
			top = append(top, m.Name())
		}
		if !slices.Contains(top[:min(3, len(top))], g.Name()) {
			t.Errorf("kiln gen -search %s: kiln %s is not in the top three of %v", g.Kind, g.Name(), top)
		}
	}
}

// TestHelpSearchReading checks what kiln help -search and kiln gen -search say about a query in another script, the English a Chinese one was read as or that search works best in English, and that each names the other search.
func TestHelpSearchReading(t *testing.T) {
	const note = "Search works best in English"
	for _, c := range []struct {
		query, readAs string
		note          bool
	}{
		{"把模型减面到一半", "model reduce triangle count", false},
		{"压缩glb文件", "compress glb", false},
		{"嗯嗯", "", true},
		{"剣を作る", "", true},
		{"武士刀", "", false},
		{"zzqqzz", "", false},
		{"wooden crate", "", false},
	} {
		for _, s := range []struct{ command, next string }{{"help", "kiln gen -search "}, {"gen", "kiln help -search "}} {
			code, stdout, _ := clitest1.RunCapture(t, s.command, "-search", c.query, "-json")
			var doc struct {
				ReadAs string `json:"readAs"`
				Note   string `json:"note"`
				Next   string `json:"next"`
			}
			if err := json.Unmarshal([]byte(stdout), &doc); code != clicore.ExitOK || err != nil {
				t.Fatalf("kiln %s -search %q -json: exit %d, %v", s.command, c.query, code, err)
			}
			if doc.ReadAs != c.readAs || strings.HasPrefix(doc.Note, note) != c.note || !strings.HasPrefix(doc.Next, s.next) {
				t.Errorf("kiln %s -search %q -json: %+v, want readAs %q, a note %v and next %q", s.command, c.query, doc, c.readAs, c.note, s.next)
			}
			code, text, _ := clitest1.RunCapture(t, s.command, "-search", c.query)
			if code != clicore.ExitOK || strings.Contains(text, note) != c.note || c.readAs != "" && !strings.Contains(text, "read as \""+c.readAs+"\"") {
				t.Errorf("kiln %s -search %q: exit %d\n%s", s.command, c.query, code, text)
			}
			if !strings.Contains(text, s.next) && !strings.Contains(text, "kiln help -all") {
				t.Errorf("kiln %s -search %q names no next step:\n%s", s.command, c.query, text)
			}
		}
	}
}

// TestHelpGroups holds kiln help -all to a group for every command: none is left under other, no mesh or tex tool is listed as a generator, and the commands whose summaries misled the word rules are where an agent looks for them. A name another command has since taken over is skipped.
func TestHelpGroups(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "help", "-all", "-json")
	var doc struct {
		Groups []struct {
			ID       string `json:"id"`
			Commands []struct {
				Name string `json:"name"`
			} `json:"commands"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); code != clicore.ExitOK || err != nil {
		t.Fatalf("kiln help -all -json: exit %d, %v, stderr %q", code, err, stderr)
	}
	group := map[string]string{}
	for _, g := range doc.Groups {
		for _, c := range g.Commands {
			group[c.Name] = g.ID
			if g.ID == "other" {
				t.Errorf("%s is in no group; place it in clicore's helpGroupPlaces", c.Name)
			}
			if g.ID == "generate" && (strings.HasPrefix(c.Name, "mesh") || strings.HasPrefix(c.Name, "tex")) {
				t.Errorf("%s works on an input and is listed under the generators", c.Name)
			}
		}
	}
	for name, want := range map[string]string{
		"texmip": "material", "meshoutline": "mesh", "matchset": "art2d", "facescore": "reference", "rig2d": "art2d", "vehiclerig": "rig", "settle": "scene", "occluder": "scene",
		"pathexport": "scene", "interact": "game", "physprop": "game", "spawnwaves": "game", "maskextract": "mesh", "camtrack": "animate", "triplanar": "uv", "help": "automate", "skinbind": "rig",
		"budgetfit": "game", "clothproxy": "rig", "clothmask": "rig", "colorcycle": "art2d", "sprite": "art2d", "uikit": "art2d", "uiscreens": "art2d", "prompts": "art2d", "touchkit": "art2d", "cursor": "art2d", "cropset": "art2d", "mergeset": "art2d",
		"abilityicons": "art2d", "aseprite": "art2d", "rotsprite": "art2d", "sfx": "audio", "music": "audio", "enginesound": "audio", "babble": "audio", "audiopack": "audio", "rumble": "audio", "movelist": "game", "loottable": "game",
	} {
		if got := group[name]; got != want && (got != "" || cliassetgraph.RemovedMessage(name) == "") {
			t.Errorf("%s is under %q, want %q", name, got, want)
		}
	}
}

// TestHelpSearchNeverListsMergedCommands searches for every merged command by its old name: the results hold only commands that exist.
func TestHelpSearchNeverListsMergedCommands(t *testing.T) {
	for _, m := range clicore.MergedCommands {
		for _, name := range helpSearchMatches(t, m.Name) {
			if name != "help" && !helpCommandExists(name) {
				t.Errorf("kiln help -search %s lists %s, which is no command", m.Name, name)
			}
		}
	}
}

// TestHelpSearchText checks the text form of kiln help -search: -s is short for it, words after it join the query, the same query always gives the same output, and no more than 20 commands are listed.
// TestHelpSearchUnmatched holds kiln help -search and kiln gen -search to naming the words of a query, and the runs of Chinese characters, that matched nothing, and to saying nothing about a query they know every word of.
func TestHelpSearchUnmatched(t *testing.T) {
	for _, c := range []struct {
		query     string
		help, gen []string
	}{
		{"a xylophone made of wood", []string{"xylophone"}, []string{"xylophone"}},
		{"wooden xylophone and a gazpacho bowl", []string{"xylophone", "gazpacho"}, []string{"xylophone", "gazpacho"}},
		{"会飞的鲸鱼动画", []string{"会飞", "鲸鱼"}, []string{"会飞", "鲸鱼"}},
		{"画猫", []string{"画猫"}, []string{"画猫"}},
		{"把模型减面到一半", nil, []string{"减面"}},
		{"wooden crate", nil, nil},
		{"make a sword", nil, nil},
		{"make me 3 wooden barrels, please", nil, nil},
		{"fishing boat", nil, nil},
		{"生成一把剑", nil, nil},
		{"挡浪墙", nil, nil},
		{"有烟雾的精灵动画图", nil, nil},
		{"reduce triangle count to 5000", nil, nil},
		{"裁掉动画前半秒", nil, nil},
	} {
		for command, want := range map[string][]string{"help": c.help, "gen": c.gen} {
			if command == "gen" && (strings.HasPrefix(c.query, "reduce") || strings.HasPrefix(c.query, "裁")) {
				continue // tasks for a tool, whose words the catalog need not know
			}
			_, stdout, _ := clitest1.RunCapture(t, command, "-search", c.query, "-json")
			var doc struct {
				Unmatched []string `json:"unmatched"`
				Note      string   `json:"note"`
			}
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
				t.Fatal(err)
			}
			_, text, _ := clitest1.RunCapture(t, command, "-search", c.query)
			if !slices.Equal(doc.Unmatched, want) || strings.Contains(text, "Nothing matches ") != (len(want) > 0) || !strings.Contains(text, doc.Note) {
				t.Errorf("kiln %s -search %q: unmatched %q, want %q; note %q\n%s", command, c.query, doc.Unmatched, want, doc.Note, text)
			}
			for _, w := range want {
				if !strings.Contains(doc.Note, `"`+w+`"`) || !strings.Contains(doc.Note, "try another word") {
					t.Errorf("kiln %s -search %q: the note %q does not name %s", command, c.query, doc.Note, w)
				}
			}
		}
	}
	// A search without a match says that itself.
	if _, text, _ := clitest1.RunCapture(t, "help", "-search", "zzqqzz"); strings.Contains(text, "Nothing matches") || !strings.Contains(text, "No command matches") {
		t.Errorf("kiln help -search zzqqzz:\n%s", text)
	}
}

func TestHelpSearchText(t *testing.T) {
	code, long, stderr := clitest1.RunCapture(t, "help", "-search", "decimate a mesh")
	if code != clicore.ExitOK || !strings.HasPrefix(long, `Commands for "decimate a mesh", best first:`) {
		t.Fatalf("kiln help -search: exit %d, stderr %q, stdout:\n%s", code, stderr, long)
	}
	if _, short, _ := clitest1.RunCapture(t, "help", "-s", "decimate a mesh"); short != long {
		t.Errorf("kiln help -s differs from -search:\n%s", short)
	}
	if _, split, _ := clitest1.RunCapture(t, "help", "-s", "decimate", "a", "mesh"); split != long {
		t.Errorf("kiln help -s with the query in several arguments differs:\n%s", split)
	}
	if _, again, _ := clitest1.RunCapture(t, "help", "-search", "decimate a mesh"); again != long {
		t.Errorf("kiln help -search is not deterministic")
	}
	if n := len(regexp.MustCompile(`(?m)^  \S`).FindAllString(long, -1)); n == 0 || n > 20 {
		t.Errorf("kiln help -search lists %d commands:\n%s", n, long)
	}
	if code, _, stderr := clitest1.RunCapture(t, "help", "-search", "x", "-all"); code != clicore.ExitUsage {
		t.Errorf("kiln help -search -all: exit %d, stderr %q", code, stderr)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "help", "-search", "zzzzqqq"); code != clicore.ExitOK || !strings.HasPrefix(stdout, "No command matches") {
		t.Errorf("kiln help -search with no match: exit %d, stdout %q", code, stdout)
	}
}

// TestHelpOverview holds the overview to its budget and to clicore.HelpGroups: it lists every group's core commands, each core command exists, is in one group only and is not merged, and the overview points at -search and -all.
func TestHelpOverview(t *testing.T) {
	code, stdout, _ := clitest1.RunCapture(t, "help")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d", code)
	}
	t.Logf("kiln help overview: %d bytes, %d lines", len(stdout), strings.Count(stdout, "\n"))
	if len(stdout) > helpOverviewBudget {
		t.Errorf("the overview takes %d bytes, over its budget of %d", len(stdout), helpOverviewBudget)
	}
	if strings.Contains(stdout, " ,") {
		t.Errorf("the overview has a space before a comma:\n%s", stdout)
	}
	for _, c := range cliassetgraph.Commands {
		if s := clicore.ShortSummary(c.Summary, 1000); strings.Contains(s, " ,") || strings.Contains(c.Summary, " ,") {
			t.Errorf("the summary of %s has a space before a comma: %s", c.Name, s)
		}
	}
	if !strings.Contains(clicore.ShortSummary(cliassetgraph.Lookup("clip").Summary, 62), "walk, run") {
		t.Errorf("the overview's line for clip names no walk: %s", clicore.ShortSummary(cliassetgraph.Lookup("clip").Summary, 62))
	}
	seen := map[string]string{}
	for _, g := range clicore.HelpGroups {
		for _, name := range g.Core {
			if cliassetgraph.Lookup(name) == nil {
				t.Errorf("group %s lists %s as core, which is no command", g.ID, name)
			}
			if other, ok := seen[name]; ok {
				t.Errorf("%s is core in groups %s and %s", name, other, g.ID)
			}
			seen[name] = g.ID
			if !regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(name) + `\s`).MatchString(stdout) {
				t.Errorf("the overview does not list %s", name)
			}
		}
	}
	for _, want := range []string{"kiln help -search", "kiln help -all", "kiln help <command>", "kiln gen -search"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the overview does not mention %s", want)
		}
	}
}

// TestHelpJSON checks that every form of kiln help writes one JSON document with -json: the overview, the full listing, which holds every command once, and one command's usage.
func TestHelpJSON(t *testing.T) {
	type list struct {
		OK     bool `json:"ok"`
		All    bool `json:"all"`
		Total  int  `json:"total"`
		Groups []struct {
			ID       string `json:"id"`
			Count    int    `json:"count"`
			Commands []struct {
				Name string `json:"name"`
			} `json:"commands"`
		} `json:"groups"`
	}
	for _, all := range []bool{false, true} {
		args := []string{"help", "-json"}
		if all {
			args = append(args, "-all")
		}
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		var doc list
		if err := json.Unmarshal([]byte(stdout), &doc); code != clicore.ExitOK || err != nil || !doc.OK || doc.All != all {
			t.Fatalf("kiln %v: exit %d, %v, stderr %q\n%.400s", args, code, err, stderr, stdout)
		}
		if doc.Total != len(cliassetgraph.Commands)+1 {
			t.Errorf("kiln %v: total %d, want %d", args, doc.Total, len(cliassetgraph.Commands)+1)
		}
		listed := map[string]int{}
		counted := 0
		for _, g := range doc.Groups {
			counted += g.Count
			for _, c := range g.Commands {
				listed[c.Name]++
			}
		}
		if counted != doc.Total {
			t.Errorf("kiln %v: the group counts add up to %d, not %d", args, counted, doc.Total)
		}
		if all {
			for _, c := range cliassetgraph.Commands {
				if listed[c.Name] != 1 {
					t.Errorf("kiln help -all -json lists %s %d times", c.Name, listed[c.Name])
				}
			}
			if listed["help"] != 1 {
				t.Errorf("kiln help -all -json does not list help")
			}
		}
	}
	code, stdout, _ := clitest1.RunCapture(t, "help", "render", "-json")
	var usage struct {
		OK    bool   `json:"ok"`
		Name  string `json:"name"`
		Usage string `json:"usage"`
		Flags []struct {
			Name string `json:"name"`
		} `json:"flags"`
	}
	if err := json.Unmarshal([]byte(stdout), &usage); code != clicore.ExitOK || err != nil || !usage.OK || usage.Name != "render" || !strings.HasPrefix(usage.Usage, "kiln render ") || len(usage.Flags) == 0 {
		t.Errorf("kiln help render -json: exit %d, %v\n%.400s", code, err, stdout)
	}
	usage.Name, usage.Usage, usage.Flags = "", "", nil
	code, stdout, _ = clitest1.RunCapture(t, "help", "gen", "mesh", "barrel", "-json")
	if err := json.Unmarshal([]byte(stdout), &usage); code != clicore.ExitOK || err != nil || !usage.OK || usage.Name != "gen mesh barrel" || !strings.HasPrefix(usage.Usage, "kiln gen mesh barrel ") || len(usage.Flags) == 0 {
		t.Errorf("kiln help gen mesh barrel -json: exit %d, %v\n%.400s", code, err, stdout)
	}
	code, stdout, _ = clitest1.RunCapture(t, "help", "bogus", "-json")
	var failure struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &failure); code != clicore.ExitUsage || err != nil || failure.OK || !strings.Contains(failure.Error, `"bogus"`) {
		t.Errorf("kiln help bogus -json: exit %d, %v\n%s", code, err, stdout)
	}
}
