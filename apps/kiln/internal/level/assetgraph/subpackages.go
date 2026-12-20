package assetgraph

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/nsgo-game/pkg/project"
	toolingassets "github.com/nsgo-dev/nsgo-game/pkg/tooling/assets"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// MiniGamePlatform is a mini game platform with the package limits nsgo build holds its packages to, in bytes; 0 sets no limit.
type MiniGamePlatform struct {
	Name, Title string

	// Main limits the main package, Total every package together and Subpackage each subpackage.
	Main, Total, Subpackage int64
}

// MiniGamePlatforms are the limits NSGo v0.7.0 checks in cmd/nsgo/minigame.go (miniGamePlatforms), which its main package keeps to itself: WeChat holds the main package to 4 MB and all packages to 30 MB with no limit on a subpackage, Douyin the main package to 4 MB and a subpackage and the whole game to 20 MB, each MB being 1 MiB. https://github.com/nsgo-dev/nsgo/issues/5170
var MiniGamePlatforms = []MiniGamePlatform{
	{Name: "wechat", Title: "WeChat", Main: 4 << 20, Total: 30 << 20},
	{Name: "douyin", Title: "Douyin", Main: 4 << 20, Total: 20 << 20, Subpackage: 20 << 20},
}

// MiniGamePlatformNamed returns the platform called name.
func MiniGamePlatformNamed(name string) (MiniGamePlatform, bool) {
	i := slices.IndexFunc(MiniGamePlatforms, func(p MiniGamePlatform) bool { return p.Name == name })
	if i < 0 {
		return MiniGamePlatform{}, false
	}
	return MiniGamePlatforms[i], true
}

// SubpackagePlan is how NSGo Game's game release would lay a project's resources out in packages for one mini game target.
type SubpackagePlan struct {
	// Target is the NSGo build target, such as minigame_wechat.
	Target string `json:"target"`

	// Preset names the game.yaml export preset whose delivery placed the groups, "" when none matched and every group stays in main.
	Preset string `json:"preset,omitempty"`

	// Packages are main and then the subpackages by name; Path is the package's name.
	Packages    []Size `json:"packages"`
	RemoteBytes int64  `json:"remoteBytes"`

	// TotalBytes sums the packages, without the remote files.
	TotalBytes int64 `json:"totalBytes"`
}

// ParseByteSize reads a byte count as game.yaml's delivery caps take one: integer bytes or a size such as 512KiB, 4MiB or 4MB. https://github.com/nsgo-dev/nsgo-game/issues/4170
func ParseByteSize(s string) (int64, error) {
	var caps project.AssetCaps
	err := caps.UnmarshalYAML(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "main"},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: s},
	}})
	return caps.Main, err
}

// PlanSubpackages lays out the project in dir for the mini game platform as game release does: the delivery groups are the top-level folders of resources/ (pkg/tooling/assets.MeasureDir), filtered by the export preset's include and exclude, placed by the first minigame preset of game.yaml that builds the target, and laid out by LayoutWithOptions. It reports the preset's caps and the platform's limits that a package passes (subpackage-too-large) and what NSGo Game or NSGo would refuse (subpackage-invalid); each diagnostic's File is game.yaml or resources, relative to dir. The packages hold resources alone: the game's code, which nsgo build adds, also counts toward the main and total limits.
func PlanSubpackages(dir string, platform MiniGamePlatform) (*SubpackagePlan, []diag.Diagnostic, error) {
	target := "minigame_" + platform.Name
	plan := &SubpackagePlan{Target: target, Packages: []Size{}}
	var ds []diag.Diagnostic
	file := "resources"
	var preset *project.Preset
	data, err := os.ReadFile(filepath.Join(dir, "game.yaml"))
	switch {
	case err == nil:
		f, err := project.Parse(data)
		if err != nil {
			return nil, nil, fmt.Errorf("game.yaml: %w", err)
		}
		if f.Export != nil {
			for i := range f.Export.Presets {
				p := &f.Export.Presets[i]
				if p.Platform == "minigame" && (len(p.Targets) == 0 || slices.Contains(p.Targets, target)) {
					preset = p
					break
				}
			}
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, nil, err
	}
	groups, loose, err := toolingassets.MeasureDir(filepath.Join(dir, "resources"))
	if err != nil {
		return nil, nil, err
	}
	opts := toolingassets.LayoutOptions{Platform: target, Groups: groups, MainExtras: loose}
	if preset != nil {
		file, plan.Preset = "game.yaml", preset.Name
		opts.Delivery = preset.Delivery
		opts.Groups, opts.MainExtras = filterResources(groups, loose, preset)
	}
	invalid := func(err error) diag.Diagnostic {
		return diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSubpackageInvalid, Stage: diag.StageInspect, File: file, Message: err.Error()}
	}
	rep, err := toolingassets.LayoutWithOptions(opts)
	if capErr := (*toolingassets.CapExceededError)(nil); errors.As(err, &capErr) {
		for _, v := range capErr.Report.Violations {
			ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSubpackageTooLarge, Stage: diag.StageInspect, File: file, Field: "delivery.caps", Message: "the delivery caps: " + v})
		}
	} else if err != nil {
		return plan, append(ds, invalid(err)), nil
	}
	if _, err := toolingassets.MiniGameSubpackages(rep); err != nil {
		ds = append(ds, invalid(err))
	}
	over := func(what string, n, limit int64) {
		if limit > 0 && n > limit {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeSubpackageTooLarge, Stage: diag.StageInspect, File: file,
				Message: fmt.Sprintf("%s is %s, past the %s a %s mini game holds", what, FormatBytes(n), FormatBytes(limit), platform.Title),
				Fix:     "move groups to subpackages or remote in the preset's delivery",
			})
		}
	}
	over("the main package", rep.Main.Bytes, platform.Main)
	plan.Packages = append(plan.Packages, Size{Path: rep.Main.Name, Files: len(rep.Main.Files), Bytes: rep.Main.Bytes})
	for _, sub := range rep.Subpackages {
		over("subpackage "+sub.Name, sub.Bytes, platform.Subpackage)
		plan.Packages = append(plan.Packages, Size{Path: sub.Name, Files: len(sub.Files), Bytes: sub.Bytes})
	}
	over("the whole game", rep.TotalBytes, platform.Total)
	plan.RemoteBytes, plan.TotalBytes = rep.RemoteBytes, rep.TotalBytes
	return plan, ds, nil
}

// filterResources keeps the measured files preset ships, as NSGo Game's internal/releaseplan filterMeasuredResources does before it lays them out: a resource's path from the project root, resources/<path>, must pass the preset's include and exclude globs. https://github.com/nsgo-dev/nsgo-game/issues/4170
func filterResources(groups []toolingassets.Group, loose []toolingassets.File, preset *project.Preset) ([]toolingassets.Group, []toolingassets.File) {
	if len(preset.Include) == 0 && len(preset.Exclude) == 0 {
		return groups, loose
	}
	keep := func(files []toolingassets.File) []toolingassets.File {
		var out []toolingassets.File
		for _, f := range files {
			if project.MatchAssetFilter(preset.Include, preset.Exclude, "resources/"+f.Path) {
				out = append(out, f)
			}
		}
		return out
	}
	var kept []toolingassets.Group
	for _, g := range groups {
		if files := keep(g.Files); len(files) > 0 {
			kept = append(kept, toolingassets.Group{Name: g.Name, Files: files})
		}
	}
	return kept, keep(loose)
}
