package climesh

import (
	"flag"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// DefinePose defines -pose, the pose a .blend model is converted in.
func DefinePose(fs *flag.FlagSet, v *string) {
	fs.StringVar(v, "pose", sceneimport.PoseRest, "pose of a .blend model: rest, the scene at frame 0 with its armatures in rest pose, as Blender's glTF exporter writes it, or current, the scene and its armatures as Blender shows them at the frame the file was saved on, with its active actions and unmuted NLA tracks")
}

// BlendOptions checks -pose for the file it applies to and returns the options a .blend file is read with; it refuses -pose for any other file.
func BlendOptions(fs *flag.FlagSet, file, pose string) (sceneimport.BlendOptions, error) {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "pose" })
	if !IsBlend(file) {
		if set {
			return sceneimport.BlendOptions{}, clicore.Usagef("-pose applies only to a .blend file")
		}
		return sceneimport.BlendOptions{}, nil
	}
	if pose != sceneimport.PoseRest && pose != sceneimport.PoseCurrent {
		return sceneimport.BlendOptions{}, clicore.Usagef("-pose must be %s or %s, got %q", sceneimport.PoseRest, sceneimport.PoseCurrent, pose)
	}
	return sceneimport.BlendOptions{Pose: pose}, nil
}
