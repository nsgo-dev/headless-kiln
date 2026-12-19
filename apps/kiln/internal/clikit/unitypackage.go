package clikit

import (
	"flag"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
)

// UnityPackage is the -unitypackage and -unity-root flags of a command that writes Unity assets, packing them into one .unitypackage for Assets > Import Package; every command that has them checks and packs through it, so they mean the same everywhere.
type UnityPackage struct {
	// File is -unitypackage, empty when not asked for.
	File string
	// Root is -unity-root, the project folder the assets go in; Check fills in the command's default.
	Root string
	fs   *flag.FlagSet
}

// Define adds -unitypackage and -unity-root to fs with the command's usage texts, which say what it packs and the default root.
func (u *UnityPackage) Define(fs *flag.FlagSet, fileUsage, rootUsage string) {
	u.fs = fs
	fs.StringVar(&u.File, "unitypackage", "", fileUsage)
	fs.StringVar(&u.Root, "unity-root", "", rootUsage)
}

// Check validates the flags once parsed: -unity-root needs -unitypackage, and -unitypackage needs the run to write Unity files, which unity reports and needs names in the usage error, such as "-engine unity". It sets Root to defaultRoot when -unity-root is empty.
func (u *UnityPackage) Check(unity bool, needs, defaultRoot string) error {
	if u.File == "" {
		set := false
		u.fs.Visit(func(f *flag.Flag) { set = set || f.Name == "unity-root" })
		if set {
			return Usagef("-unity-root needs -unitypackage")
		}
		return nil
	}
	if !unity {
		return Usagef("-unitypackage needs %s", needs)
	}
	if u.Root == "" {
		u.Root = defaultRoot
	}
	if err := unitypackage.CheckRoot(u.Root); err != nil {
		return Usagef("-unity-root: %v", err)
	}
	return nil
}

// Pack writes the files named, slash-separated relative to dir, into the package under Root, each with the .meta beside it on disk when there is one (unitypackage.Pack).
func (u *UnityPackage) Pack(dir string, files []string) error {
	return unitypackage.Pack(u.File, dir, u.Root, files)
}

// PackFiles writes the sources into the package under Root (unitypackage.PackFiles).
func (u *UnityPackage) PackFiles(sources []unitypackage.Source) error {
	return unitypackage.PackFiles(u.File, u.Root, sources)
}
