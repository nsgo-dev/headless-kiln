package uiscreens

import (
	"bytes"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/uikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/gameui/gamewidget"
	"github.com/nsgo-dev/nsgo-game/pkg/l10n"
	"github.com/nsgo-dev/nsgo/core"
)

// kitTheme writes a kiln uikit kit's NSGo Game files under ui/ in a project and loads its theme.
func kitTheme(t *testing.T, style string) *Theme {
	t.Helper()
	kit, err := uikit.Generate(uikit.Options{Style: style})
	if err != nil {
		t.Fatal(err)
	}
	files, err := kit.Files(style, []string{"nsgo"}, "ui", nil)
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	for _, f := range files {
		fsys["ui/"+f.Name] = &fstest.MapFile{Data: f.Data}
	}
	th, err := LoadTheme(fsys, "ui/"+style+".theme.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func generate(t *testing.T, th *Theme, orientation string, width float32) *Set {
	t.Helper()
	set, err := Generate(Options{Orientation: orientation, DesignWidth: width, Theme: th})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func stringsOf(t *testing.T, set *Set) map[string]string {
	t.Helper()
	table, err := l10n.ParseYAML(set.Strings)
	if err != nil {
		t.Fatalf("string table: %v\n%s", err, set.Strings)
	}
	return table.Strings
}

func walk(nodes []gamewidget.ScreenNodeDoc, fn func(n gamewidget.ScreenNodeDoc)) {
	for _, n := range nodes {
		fn(n)
		walk(n.Children, fn)
		if n.Child != nil {
			walk([]gamewidget.ScreenNodeDoc{*n.Child}, fn)
		}
	}
}

func focusable(t gamewidget.ScreenNodeType) bool {
	return t == gamewidget.NodeButton || t == gamewidget.NodeSlider || t == gamewidget.NodeToggle || t == gamewidget.NodeTextField || t == gamewidget.NodeTouchButton
}

// TestScreensParseBuildAndCheck parses every screen of every uikit style in both orientations back with ParseScreen, builds it through BuildScreen with the theme it names and a callback for every control the manifest lists, which BuildScreen refuses when a callback names no such control, and runs NSGo Game's own CheckScreen over it: no touch target under 44 points, no text overflow, no low contrast, nothing outside a reference device's safe area or under a desktop title bar, and no variation the theme lacks.
func TestScreensParseBuildAndCheck(t *testing.T) {
	for _, style := range uikit.Styles {
		th := kitTheme(t, style)
		for _, orientation := range Orientations {
			set := generate(t, th, orientation, 0)
			strs := stringsOf(t, set)
			if len(set.Screens) != len(Screens) {
				t.Fatalf("%s %s: %d screens", style, orientation, len(set.Screens))
			}
			for _, is := range set.Check(th) {
				if is.Severity == "error" {
					t.Errorf("%s/%s/%s: %s %s: %s", style, orientation, is.Screen, is.Code, is.Node, is.Message)
				}
			}
			for _, sc := range set.Screens {
				name := style + "/" + orientation + "/" + sc.Name
				doc, err := gamewidget.ParseScreen(sc.Data)
				if err != nil {
					t.Fatalf("%s: %v\n%s", name, err, sc.Data)
				}
				again, err := gamewidget.EncodeScreen(doc)
				if err != nil || !bytes.Equal(again, sc.Data) {
					t.Errorf("%s: does not encode back byte for byte (%v)", name, err)
				}
				if doc.Theme != th.Path {
					t.Errorf("%s: theme %q", name, doc.Theme)
				}
				actions := map[string]string{}
				opts := gamewidget.ScreenBuildOptions{Themes: th.Themes, Sprites: th.Sprites, SpriteInsets: th.SpriteInsets, OnClick: map[string]func(){}, OnChange: map[string]func(float32){}, OnToggle: map[string]func(bool){}}
				for _, c := range sc.Spec.Buttons {
					if c.Action == "" {
						t.Errorf("%s: button %s has no action", name, c.ID)
					}
					actions[c.ID] = c.Action
					opts.OnClick[c.ID] = func() {}
				}
				for _, c := range sc.Spec.Sliders {
					opts.OnChange[c.ID] = func(float32) {}
				}
				for _, c := range sc.Spec.Toggles {
					opts.OnToggle[c.ID] = func(bool) {}
				}
				walk(doc.Nodes, func(n gamewidget.ScreenNodeDoc) {
					if n.Type == gamewidget.NodeButton && actions[n.ID] == "" {
						t.Errorf("%s: button %s is not in the manifest", name, n.ID)
					}
					if n.TextKey != "" && strs[n.TextKey] == "" {
						t.Errorf("%s: %s names text key %s, which the string table lacks", name, n.ID, n.TextKey)
					}
				})
				built, err := gamewidget.BuildScreen(doc, opts)
				if err != nil {
					t.Fatalf("%s: BuildScreen: %v", name, err)
				}
				if built.Root.Theme == nil || built.Root.Theme.PanelBackground != th.UI.PanelBackground {
					t.Errorf("%s: built without the theme", name)
				}
			}
		}
	}
}

// TestFocusOrder walks every screen's focus order with the gamepad's down and up: it reaches every focusable control, in the order the manifest lists, and wraps around with no dead end; tabbing through the root's focusables finds none outside the order.
func TestFocusOrder(t *testing.T) {
	th := kitTheme(t, "flat")
	for _, orientation := range Orientations {
		set := generate(t, th, orientation, 0)
		for _, sc := range set.Screens {
			name := orientation + "/" + sc.Name
			built, err := Build(sc.Doc, th, nil, set.Width, set.Height, core.Edges{})
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			walk(sc.Doc.Nodes, func(n gamewidget.ScreenNodeDoc) {
				if focusable(n.Type) {
					ids = append(ids, n.ID)
					if n.FocusOrder == 0 {
						t.Errorf("%s: %s has no focus order", name, n.ID)
					}
				}
			})
			if len(built.FocusOrder) != len(ids) || len(sc.Spec.Focus) != len(ids) {
				t.Fatalf("%s: %d focusable nodes, %d ordered, %d in the manifest", name, len(ids), len(built.FocusOrder), len(sc.Spec.Focus))
			}
			idOf := map[gamewidget.Widget]string{}
			for id, w := range built.Nodes {
				idOf[w] = id
			}
			for i, w := range built.FocusOrder {
				if idOf[w] != sc.Spec.Focus[i] {
					t.Errorf("%s: focus %d is %s, the manifest says %s", name, i, idOf[w], sc.Spec.Focus[i])
				}
			}
			nav := built.Navigator
			// A lone control, such as the HUD's pause button, keeps focus whichever way the stick moves.
			for _, dir := range []gamewidget.NavAction{gamewidget.NavDown, gamewidget.NavUp} {
				if len(ids) == 1 {
					break
				}
				nav.SetFocus(built.FocusOrder[0])
				seen := map[string]bool{}
				for range ids {
					seen[idOf[nav.Focused()]] = true
					if !nav.Move(dir) {
						t.Fatalf("%s: focus stops at %s", name, idOf[nav.Focused()])
					}
				}
				if len(seen) != len(ids) || nav.Focused() != built.FocusOrder[0] {
					t.Errorf("%s: moving %v reaches %d of %d controls and ends on %s", name, dir, len(seen), len(ids), idOf[nav.Focused()])
				}
			}
			root := built.Root
			root.ClearFocus()
			for range len(ids) + 1 {
				root.FocusNext()
				if !slices.Contains(built.FocusOrder, root.Focused()) {
					t.Errorf("%s: %T outside the focus order is focusable", name, root.Focused())
				}
			}
		}
	}
}

// TestLayoutFits builds every screen on each reference device of its orientation, including a notched phone, and checks that every control is inside the safe area, that root nodes other than the backdrop do not overlap, and that everything fits the design canvas.
func TestLayoutFits(t *testing.T) {
	for _, style := range []string{"flat", "scifi"} {
		th := kitTheme(t, style)
		for _, orientation := range Orientations {
			set := generate(t, th, orientation, 0)
			devices := gamewidget.ReferenceDevicesFor(set.Width, set.Height)
			if orientation == "portrait" {
				devices = gamewidget.PortraitReferenceDevicesFor(set.Width, set.Height)
			}
			devices = append(devices, gamewidget.DeviceProfile{ID: "design", Width: set.Width, Height: set.Height})
			for _, sc := range set.Screens {
				for _, dev := range devices {
					name := style + "/" + orientation + "/" + sc.Name + "@" + dev.ID
					built, err := Build(sc.Doc, th, nil, dev.Width, dev.Height, dev.SafeArea)
					if err != nil {
						t.Fatal(err)
					}
					safe := image.Rect(int(dev.SafeArea.Left), int(dev.SafeArea.Top), int(dev.Width-float32(dev.SafeArea.Right)), int(dev.Height-float32(dev.SafeArea.Bottom)))
					rect := func(id string) image.Rectangle {
						b := built.Nodes[id].Bounds()
						return image.Rect(int(b.Origin.X+0.5), int(b.Origin.Y+0.5), int(b.Origin.X+b.Size.Width+0.5), int(b.Origin.Y+b.Size.Height+0.5))
					}
					walk(sc.Doc.Nodes, func(n gamewidget.ScreenNodeDoc) {
						if focusable(n.Type) {
							if r := rect(n.ID); !r.In(safe) || r.Empty() {
								t.Errorf("%s: %s at %v is outside the safe area %v", name, n.ID, r, safe)
							}
						}
					})
					var roots []string
					for _, n := range sc.Doc.Nodes {
						if n.ID != "backdrop" {
							roots = append(roots, n.ID)
						}
					}
					for i, a := range roots {
						if r := rect(a); !r.In(safe) {
							t.Errorf("%s: %s at %v leaves %v", name, a, r, safe)
						}
						for _, b := range roots[i+1:] {
							if rect(a).Overlaps(rect(b)) {
								t.Errorf("%s: %s %v overlaps %s %v", name, a, rect(a), b, rect(b))
							}
						}
					}
				}
			}
		}
	}
}

// TestDesignWidth scales the layout with -design-width and keeps controls at least 44 points tall when it shrinks.
func TestDesignWidth(t *testing.T) {
	th := kitTheme(t, "flat")
	for _, c := range []struct {
		orientation string
		width       float32
		w, h        float32
	}{{"landscape", 1280, 1280, 720}, {"portrait", 720, 720, 1280}, {"landscape", 480, 480, 270}} {
		set := generate(t, th, c.orientation, c.width)
		if set.Width != c.w || set.Height != c.h {
			t.Errorf("%s %v: design %vx%v", c.orientation, c.width, set.Width, set.Height)
		}
		for _, sc := range set.Screens {
			walk(sc.Doc.Nodes, func(n gamewidget.ScreenNodeDoc) {
				if focusable(n.Type) && (n.Height < gamewidget.MinTouchTargetSize || n.TouchHitSize < gamewidget.MinTouchTargetSize) {
					t.Errorf("%s %v %s: %s is %v tall", c.orientation, c.width, sc.Name, n.ID, n.Height)
				}
			})
		}
	}
	for _, w := range []float32{100, 5000, 640.5} {
		if _, err := Generate(Options{DesignWidth: w, Theme: th}); err == nil {
			t.Errorf("design width %v accepted", w)
		}
	}
	if _, err := Generate(Options{Orientation: "square", Theme: th}); err == nil {
		t.Error("orientation square accepted")
	}
	set, err := Generate(Options{Screens: []string{"hud"}, Theme: th})
	if err != nil || len(set.Screens) != 1 || strings.Contains(string(set.Strings), "title.start") {
		t.Errorf("hud only: %v %+v", err, set)
	}
}

// TestDeterministic generates a set and its previews twice and expects every byte.
func TestDeterministic(t *testing.T) {
	a := generate(t, kitTheme(t, "fantasy"), "landscape", 0)
	th := kitTheme(t, "fantasy")
	b := generate(t, th, "landscape", 0)
	if !bytes.Equal(a.Strings, b.Strings) || !bytes.Equal(a.Manifest, b.Manifest) {
		t.Error("strings or manifest differ")
	}
	strs := stringsOf(t, b)
	for i := range a.Screens {
		if !bytes.Equal(a.Screens[i].Data, b.Screens[i].Data) {
			t.Errorf("%s differs", a.Screens[i].Name)
		}
		p1, err := Preview(a.Screens[i].Doc, th, strs)
		if err != nil {
			t.Fatal(err)
		}
		p2, _ := Preview(b.Screens[i].Doc, th, strs)
		if !bytes.Equal(p1.Pix, p2.Pix) {
			t.Errorf("%s preview differs", a.Screens[i].Name)
		}
		if p1.Bounds().Dx() != PreviewLongSide || p1.Bounds().Dy() != 720 {
			t.Errorf("%s preview is %v", a.Screens[i].Name, p1.Bounds())
		}
	}
}

// TestHUDBarsKeepTheirFrame draws the HUD of every style and checks that the health bar shows the theme's frame around its fill as the energy bar does, with a red fill.
func TestHUDBarsKeepTheirFrame(t *testing.T) {
	for _, style := range uikit.Styles {
		th := kitTheme(t, style)
		set := generate(t, th, "landscape", 0)
		i := slices.IndexFunc(set.Screens, func(sc Screen) bool { return sc.Name == "hud" })
		doc := set.Screens[i].Doc
		walk(doc.Nodes, func(n gamewidget.ScreenNodeDoc) {
			if n.ID == "health" && (n.FillColor != "" || n.Variation != "danger_bar") {
				t.Errorf("%s: health bar has fill colour %q and variation %q", style, n.FillColor, n.Variation)
			}
		})
		built, err := Build(doc, th, nil, doc.DesignWidth, doc.DesignHeight, core.Edges{})
		if err != nil {
			t.Fatal(err)
		}
		img, err := renderAt(doc, th, nil, 1)
		if err != nil {
			t.Fatal(err)
		}
		// Both bars have the same size and are filled at a quarter of their width, so where one shows its frame the other shows the same pixels.
		health, energy := built.Nodes["health"].Bounds(), built.Nodes["energy"].Bounds()
		x := int(health.Origin.X + health.Size.Width/4)
		for dy := range 2 {
			a, b := img.RGBAAt(x, int(health.Origin.Y)+dy), img.RGBAAt(x, int(energy.Origin.Y)+dy)
			if a != b {
				t.Errorf("%s: row %d of the health bar is %v, of the energy bar %v", style, dy, a, b)
			}
		}
		if c := img.RGBAAt(x, int(health.Origin.Y+health.Size.Height/2)); c.R <= c.G || c.R <= c.B {
			t.Errorf("%s: the health bar's fill is %v, not red", style, c)
		}
	}
}

// TestPreviewGolden draws each landscape screen at 64x36 with NSGo Game's renderer, and checks the portrait previews' size.
func TestPreviewGolden(t *testing.T) {
	th := kitTheme(t, "scifi")
	set := generate(t, th, "landscape", 0)
	strs := stringsOf(t, set)
	// Bitmap text at 64x36 moves by whole pixels with rounding that differs between architectures, so the goldens hold the layout without text.
	blank := map[string]string{}
	for k := range strs {
		blank[k] = ""
	}
	for _, sc := range set.Screens {
		img, err := renderAt(sc.Doc, th, blank, 0.1)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 36 {
			t.Fatalf("%s: %v", sc.Name, img.Bounds())
		}
		gametest.AssertGoldenTolerant(t, filepath.Join("testdata", sc.Name+".png"), img, gametest.GoldenTolerance{Channel: 8, MaxRatio: 0.02})
	}
	portrait := generate(t, th, "portrait", 0)
	for _, sc := range portrait.Screens {
		img, err := Preview(sc.Doc, th, strs)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 720 || img.Bounds().Dy() != PreviewLongSide {
			t.Errorf("portrait %s preview is %v", sc.Name, img.Bounds())
		}
	}
}
