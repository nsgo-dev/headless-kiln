package clitests8

import (
	"flag"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
)

// differentSubjects are the pairs of kinds, in alphabetical order, that make different things although the styles of one are all styles of the other, each with what tells them apart.
var differentSubjects = map[[2]string]string{
	{"flakcannon", "submarine"}: "a gun and a boat, both by era",
}

// TestNoKindIsAnotherKindsStyles fails when every style of a mesh kind is also a style of another, which is how two kinds that make the same thing show: merge the one into the other with clikit.WithStyles, or say in clicore.Duplicates which to prefer and why, or in differentSubjects what tells them apart.
func TestNoKindIsAnotherKindsStyles(t *testing.T) {
	styles := map[string][]string{}
	var kinds []string
	for _, g := range cligen.Catalog {
		if g.Family != cligen.Mesh {
			continue
		}
		// A kind with a single style has no set to compare.
		if names := kindStyles(selectorUsage(g)); len(names) > 1 {
			styles[g.Kind] = names
			kinds = append(kinds, g.Kind)
		}
	}
	if len(kinds) < 700 {
		t.Fatalf("read the styles of %d mesh kinds, want at least 700", len(kinds))
	}
	within := func(a, b string) bool {
		return !slices.ContainsFunc(styles[a], func(s string) bool { return !slices.Contains(styles[b], s) })
	}
	explained := func(a, b string) bool {
		return slices.ContainsFunc(clicore.Duplicates, func(d clicore.Duplicate) bool {
			names := []string{strings.TrimPrefix(d.Name, "gen mesh "), strings.TrimPrefix(d.Preferred, "gen mesh ")}
			return slices.Contains(names, a) && slices.Contains(names, b)
		})
	}
	found := map[[2]string]bool{}
	for i, a := range kinds {
		for _, b := range kinds[i+1:] {
			if !within(a, b) && !within(b, a) {
				continue
			}
			pair := [2]string{a, b}
			found[pair] = true
			if differentSubjects[pair] == "" && !explained(a, b) {
				t.Errorf("the styles of kiln gen mesh %s (%s) and kiln gen mesh %s (%s) hold one another: merge them, or explain the pair in clicore.Duplicates or differentSubjects", a, strings.Join(styles[a], ", "), b, strings.Join(styles[b], ", "))
			}
		}
	}
	for pair := range differentSubjects {
		if !found[pair] {
			t.Errorf("differentSubjects explains %s and %s, whose styles do not hold one another", pair[0], pair[1])
		}
	}
}

// selectorUsage returns the help of the flag that picks what the generator makes, without its placeholder's quotes, or "" for one that has no such flag.
func selectorUsage(g cligen.Generator) string {
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	g.Command.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
	for _, name := range []string{"style", "type", "preset"} {
		if f := fs.Lookup(name); f != nil {
			return strings.ReplaceAll(f.Usage, "`", "")
		}
	}
	return ""
}

var (
	parenthesized = regexp.MustCompile(`\([^)]*\)`)
	listSeparator = regexp.MustCompile(`[,;]| or | and `)
	styleName     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// kindStyles reads the styles that a selector's help lists after its colon, such as "bench style: bench, floor, or scifi; or benchtop or domed-scifi": the last word of each item, since a few lists have words between the names. A clause after a semicolon that does not go on with "or" is a note.
func kindStyles(usage string) []string {
	_, list, ok := strings.Cut(parenthesized.ReplaceAllString(usage, ""), ":")
	if !ok {
		return nil
	}
	clauses := strings.Split(list, ";")
	list = clauses[0]
	for _, c := range clauses[1:] {
		if strings.HasPrefix(c, " or ") {
			list += c
		}
	}
	var names []string
	for _, item := range listSeparator.Split(list, -1) {
		if words := strings.Fields(item); len(words) > 0 && styleName.MatchString(words[len(words)-1]) {
			names = append(names, words[len(words)-1])
		}
	}
	return names
}

// TestKindStyles pins how the list of styles is read from a selector's help.
func TestKindStyles(t *testing.T) {
	for usage, want := range map[string]string{
		"tavern bar style: medieval, saloon, or pirate":                                                           "medieval saloon pirate",
		"lighthouse style: coastal, or stone; or skeletal or paneled-scifi; kiln gen kit dock makes one on water": "coastal stone skeletal paneled-scifi",
		"submarine style: naval, one of the hulls wwii (WWII U-boat, yellow)":                                     "naval wwii",
		"overall height in meters": "",
	} {
		if got := strings.Join(kindStyles(usage), " "); got != want {
			t.Errorf("%q: styles %q, want %q", usage, got, want)
		}
	}
}

// TestSiblingKindsNameEachOther holds the generators that make part of the same things and were kept apart to telling so in both helps, each naming the other by the command that runs it.
func TestSiblingKindsNameEachOther(t *testing.T) {
	for _, pair := range [][2]string{
		{"mesh galleon", "mesh ship"},
		{"mesh ship", "kit ship"},
		{"mesh arena", "kit arena"},
		{"mesh crystal", "kit crystal"},
		{"mesh pagoda", "kit pagoda"},
		{"mesh bowling", "kit bowling"},
		{"mesh boxing", "kit boxing"},
		{"mesh circus", "kit circus"},
		{"mesh planetarium", "kit planetarium"},
		{"mesh skatepark", "kit skatepark"},
		{"mesh sewer", "kit sewer"},
		{"mesh graveyard", "kit graveyard"},
		{"mesh windmill", "kit windmill"},
		{"mesh distillery", "kit distillery"},
		{"mesh gasstation", "kit gasstation"},
		{"mesh greenhouse", "kit greenhouse"},
		{"mesh greenhouse", "kit botanical"},
		{"kit greenhouse", "kit botanical"},
		{"mesh commtower", "mesh radiotower"},
		{"mesh sunclock", "mesh sundial"},
		{"mesh portal", "mesh teleporter"},
		{"mesh crypt", "mesh catacombs"},
		{"mesh jetty", "mesh seawall"},
		{"mesh reactorcore", "mesh reactorroom"},
		{"mesh smith", "mesh blacksmithforge"},
		{"mesh radar", "mesh radararray"},
		{"tex anodized", "tex brushedtitanium"},
		{"tex ceramicglaze", "tex ceramic"},
		{"tex ceramicmosaic", "tex ceramic"},
		{"tex hexpaver", "tex terracotta"},
		{"tex leaf", "tex forestfloor"},
		{"tex mossyrock", "tex stonewall"},
		{"mesh pier", "kit dock"},
		{"mesh arena", "mesh colosseum"},
		{"mesh crane", "mesh harborcrane"},
		{"mesh gazebo", "mesh bandstand"},
		{"mesh pier", "mesh floatingdock"},
		{"mesh pier", "mesh jetty"},
		{"mesh podium", "mesh pulpit"},
		{"mesh wagon", "mesh horsewagon"},
		{"mesh barricade", "mesh roadbarrier"},
		{"mesh barricade", "mesh spikewall"},
		{"mesh bandsaw", "mesh sawmill"},
		{"mesh bonfire", "mesh campfire"},
		{"mesh dumpsterbin", "mesh trashcan"},
		{"mesh sailboat", "mesh yacht"},
		{"mesh tiki", "mesh torch"},
		{"mesh treadmill", "mesh vrmachine"},
		{"mesh colosseum", "kit forum"},
		{"kit dojo", "kit pagoda"},
		{"tex metalgrid", "tex chainlink"},
		{"tex metalgrid", "tex perforatedmetal"},
	} {
		for i, name := range pair {
			family, kind, _ := strings.Cut(name, " ")
			g := cligen.Lookup(family, kind)
			if g == nil {
				t.Errorf("kiln gen %s is not a generator", name)
				continue
			}
			if usage := selectorUsage(*g); !regexp.MustCompile(`kiln gen ` + pair[1-i] + `\b`).MatchString(usage) {
				t.Errorf("the help of kiln gen %s does not say what kiln gen %s makes: %q", name, pair[1-i], usage)
			}
		}
	}
}

// settingStyles are the kinds of mesh, all of them places or trades, that name as a style of another kind where the model belongs, such as the castle style of a gatehouse.
var settingStyles = strings.Fields(`apothecary arcade arena bakery bank barn baseball bazaar bunker canal carnival castle cathedral cinema crypt dungeon factory football fortress foundry gym hangar hospital inn library museum prison shrine soccer stadium stage tavern temple theater warehouse`)

// otherSense are the other styles, each as kind/style, that have the name of a mesh kind and make something else than it does.
var otherSense = []struct{ why, styles string }{
	{"what the thing is for, sits on or comes from", `anvil/stump log/bench bell/ship console/bridge satellitedish/telescope solararray/outpost gurney/ambulance crater/bomb airfield/bush cargoplane/bush micstand/boxing strengthtester/boxing metaldetector/checkpoint cargoship/container forklift/container reachstacker/container bell/desk globe/desk orrery/desk candelabra/floor centrifuge/floor drillpress/floor globe/floor loom/floor spikewall/floor hopper/forklift theater/globe tennis/grass speakerstack/guitar boattrailer/jetski spacesuit/locker cockpit/mech tunnel/mine gasstation/outpost drumkit/rock missilepod/rocket manholecover/sewer missile/silo airlock/submarine periscope/submarine sonarstation/submarine altar/table candelabra/table chessboard/table periscope/tank satellite/telescope hovercar/truck carwash/truck slideset/water tanktruck/water trampoline/water workbench/weapon buoy/weather radarvan/weather satellite/weather airconditioner/window clockworkgear/train`},
	{"a part of it, or what it carries, holds or shows", `book/altar canopybed/dais portal/crystal kayakrack/canoe bollard/chain winerack/barrel winerack/cooler gym/cable shipwheel/airship shipwheel/galleon weathervane/ship chandelier/crystal manaforge/crystal firealarm/bell buoy/bell buoy/gong dartboard/cabinet lifering/cabinet floatingdock/barrel monolith/portal vrmachine/chair beertap/bridge loggingtruck/grapple catacombs/sarcophagus catacombs/stairs showerstall/locker bookbindery/press baseball/roof bamboofence/roof football/sled haybale/wagon catwalk/refinery`},
	{"its shape or build", `beehive/log cabin/log alchemystand/workbench ammobox/crate conveyor/carousel crane/tower lathe/turret mailbox/pillar portal/astrolabe chain/anchor dam/arch metaldetector/arch teleporter/arch trellis/arch butterchurn/barrel kiln/beehive pagoda/belltower biolab/bench centrifuge/bench drillpress/bench glassblower/bench lathe/bench sandbox/boat brasspipe/boiler bunkbed/cabin plasmagun/cannon screw/cannon cryopodrack/carousel projector/carousel cottoncandy/cart flowerstall/cart popcorn/cart climbingwall/cave waterfall/cave recordplayer/console recordplayer/crate spikewall/crusher bunker/dugout canoe/dugout railswitch/harp silo/hopper hologram/kiosk parkingmeter/kiosk phonebooth/kiosk vending/kiosk cabletray/ladder firetruck/ladder crystallamp/lantern cannonball/mortar cannonball/pyramid museum/pyramid pagodalantern/pagoda roof/pagoda snowplow/pickup truck/pickup coin/pickup screw/pillar dolmen/portal shotgun/pump observatory/radio plasmagun/rifle railgun/rifle lawnmower/robot cheesepress/screw compressor/screw volcano/shield boiler/tank container/tank building/tower climbingframe/tower climbingwall/tower divingboard/tower hydroponics/tower lifeguardchair/tower shield/tower henhouse/tractor plow/tractor cementmixer/truck mininglaser/turret clawmachine/ufo solartower/beacon bonfire/beacon`},
	{"a blade or weight swinging as a trap", `pendulumtrap/axe pendulumtrap/flail pendulumtrap/scythe`},
	{"a word of what the list says about its styles", `blacksmithforge/anvil blacksmithforge/barrel blacksmithforge/grindstone serverrack/cabinet gondolalift/car welder/cart shoppingcart/cart kayak/crate kiln/door jetski/ski helipad/stairs garbage/truck`},
	{"a pad that lifts by gravity, not a lift", `gravitywell/lift`},
}

// TestStylesNamedAfterKindsSayWhich fails when a mesh kind has a style with the name of another mesh kind and its help does not say which of the two to run. Who asks for a "warpcore" reads the list of kinds and takes the first that fits, so a style that makes what another kind makes in full points to it after a semicolon ("; kiln gen mesh canoe is the full version of canoe"), and one that means something else is in settingStyles or otherSense.
func TestStylesNamedAfterKindsSayWhich(t *testing.T) {
	usages := map[string]string{}
	var kinds []string
	for _, g := range cligen.Catalog {
		if g.Family == cligen.Mesh {
			usages[g.Kind] = selectorUsage(g)
			kinds = append(kinds, g.Kind)
		}
	}
	senses := map[string]bool{}
	for _, s := range otherSense {
		for _, pair := range strings.Fields(s.styles) {
			if senses[pair] {
				t.Errorf("otherSense has %s twice", pair)
			}
			senses[pair] = true
		}
	}
	found := map[string]bool{}
	for _, kind := range kinds {
		for _, style := range kindStyles(usages[kind]) {
			other := style
			if _, ok := usages[other]; !ok {
				other = strings.ReplaceAll(style, "-", "")
			}
			if _, ok := usages[other]; !ok || other == kind || pointsTo(usages[kind], other, style) {
				continue
			}
			pair := kind + "/" + style
			found[style], found[pair] = true, true
			if !senses[pair] && !slices.Contains(settingStyles, style) {
				t.Errorf("kiln gen mesh %s has a style %s and its help does not name kiln gen mesh %s: say there which is the full version, or give the style's meaning in otherSense: %q", kind, style, other, usages[kind])
			}
		}
	}
	for _, style := range settingStyles {
		if !found[style] {
			t.Errorf("settingStyles has %s, which is no style with the name of another kind", style)
		}
	}
	for pair := range senses {
		if !found[pair] {
			t.Errorf("otherSense has %s, which is no style with the name of another kind that the help leaves unexplained", pair)
		}
	}
}

// pointsTo reports whether the help of a style flag names the mesh kind that makes other in full, or says about style, in a note that names a generator, which one does.
func pointsTo(usage, other, style string) bool {
	if regexp.MustCompile(`kiln gen mesh ` + other + `\b`).MatchString(usage) {
		return true
	}
	_, notes, _ := strings.Cut(usage, ";")
	return slices.ContainsFunc(strings.Split(notes, ";"), func(note string) bool {
		return strings.Contains(note, "kiln gen ") && regexp.MustCompile(`\b`+style+`\b`).MatchString(note)
	})
}

// TestPointsTo pins what counts as a note about a style.
func TestPointsTo(t *testing.T) {
	for _, c := range []struct {
		usage, other, style string
		want                bool
	}{
		{"boat style: canoe or raft; kiln gen mesh canoe is the full version of canoe", "canoe", "canoe", true},
		{"boat style: canoe or raft; kiln gen mesh canoe is the full version of canoe", "raft", "raft", false},
		{"silo style: grain or missile; kiln gen mesh silobunker is the full version of missile", "missile", "missile", true},
		{"silo style: grain or missile; missile is a tall one", "missile", "missile", false},
		{"station style: quench or grindstone (kiln gen mesh grindstone builds full wheels)", "grindstone", "grindstone", true},
	} {
		if got := pointsTo(c.usage, c.other, c.style); got != c.want {
			t.Errorf("pointsTo(%q, %s) = %v, want %v", c.usage, c.style, got, c.want)
		}
	}
}
