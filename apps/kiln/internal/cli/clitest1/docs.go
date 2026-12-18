package clitest1

import (
	"path/filepath"
	"regexp"
)

// Paths of the documents the tests read, from this package's directory.
var (
	RepoRoot     = filepath.Join("..", "..", "..", "..")
	ModuleRoot   = filepath.Join("..", "..")
	AuthoringDoc = filepath.Join(RepoRoot, "docs", "public", "en", "authoring.md")
	AssetsDoc    = filepath.Join(RepoRoot, "docs", "public", "en", "assets.md")
	GenerateDoc  = filepath.Join(RepoRoot, "docs", "public", "en", "generate.md")
	PublicDocs   = filepath.Join(RepoRoot, "docs", "public")
	ReadmeEN     = filepath.Join(RepoRoot, "README.md")
	ReadmeZH     = filepath.Join(RepoRoot, "docs", "readme", "README.zh-CN.md")
	PelicanDoc   = filepath.Join(ModuleRoot, "examples", "pelican", "README.md")
	HopDoc       = filepath.Join(ModuleRoot, "examples", "hop", "README.md")
)

// mdBlock is one fenced code block of a Markdown document.
type MdBlock struct {
	Lang   string `json:"-" yaml:"-" xml:"-"`
	Marker string `json:"-" yaml:"-" xml:"-"` // the text of a <!-- kiln: ... --> comment on the line before the fence, if any
	Body   string `json:"-" yaml:"-" xml:"-"`
	Line   int    `json:"-" yaml:"-" xml:"-"` // 1-based line of the opening fence
}

var MarkerRE = regexp.MustCompile(`^<!-- kiln: (.+) -->$`)
