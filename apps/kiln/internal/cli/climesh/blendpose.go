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

// DefineBakeSize defines -bake-size, the size of the maps a .blend material's node tree is baked to.
func DefineBakeSize(fs *flag.FlagSet, v *int) {
	fs.IntVar(v, "bake-size", 0, "width and height in `pixels` of the maps a .blend material's node tree is baked to where glTF cannot draw it from the material's own images; 0 takes the material's largest image, grown where a Mapping node repeats it, or 1024")
}

// DefinePointCloud defines -point-cloud, how a .blend file's point clouds are drawn.
func DefinePointCloud(fs *flag.FlagSet, v *string) {
	fs.StringVar(v, "point-cloud", sceneimport.PointCloudPoints, "how a .blend file's point cloud objects and emitted particles are written: points, as glTF points with their radii and attributes, or spheres, each point a sphere of its radius (80 triangles) drawn with the object's material")
}

// DefineExtras defines -extras, which writes a .blend file's custom properties to glTF extras.
func DefineExtras(fs *flag.FlagSet, v *bool) {
	fs.BoolVar(v, "extras", false, "write a .blend file's custom properties to the extras of the glTF nodes, meshes, materials, cameras, lights, joints, animations and scenes made from its objects, mesh data, materials, cameras, lights, bones, actions and scenes, as Blender's glTF exporter does with Custom Properties on")
}

// DefineEvaluate defines -evaluate, which of a .blend file's settings its modifiers, curves and visibility are evaluated with.
func DefineEvaluate(fs *flag.FlagSet, v *string) {
	fs.StringVar(v, "evaluate", sceneimport.EvaluateViewport, "settings a .blend file is evaluated with: viewport, as Blender's glTF exporter evaluates it, or render, as Blender renders it, with each modifier on or off as in renders, the render levels of Subdivision Surface and Multiresolution, the render steps and resolutions of Screw and Ocean, the render resolutions of curves, surfaces, texts and metaballs, Geometry Nodes' Is Viewport off, and the objects and collections disabled in renders left undrawn")
}

// BlendOptions checks -pose, -bake-size, -point-cloud, -extras and -evaluate for the file they apply to and returns the options a .blend file is read with; it refuses them for any other file.
func BlendOptions(fs *flag.FlagSet, file, pose string, bakeSize int, pointCloud string, extras bool, evaluate string) (sceneimport.BlendOptions, error) {
	set := ""
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "pose" || f.Name == "bake-size" || f.Name == "point-cloud" || f.Name == "extras" || f.Name == "evaluate" {
			set = f.Name
		}
	})
	if !IsBlend(file) {
		if set != "" {
			return sceneimport.BlendOptions{}, clicore.Usagef("-%s applies only to a .blend file", set)
		}
		return sceneimport.BlendOptions{}, nil
	}
	if pose != sceneimport.PoseRest && pose != sceneimport.PoseCurrent {
		return sceneimport.BlendOptions{}, clicore.Usagef("-pose must be %s or %s, got %q", sceneimport.PoseRest, sceneimport.PoseCurrent, pose)
	}
	if bakeSize < 0 || bakeSize > sceneimport.MaxBakeSize {
		return sceneimport.BlendOptions{}, clicore.Usagef("-bake-size must be from 0 to %d pixels, got %d", sceneimport.MaxBakeSize, bakeSize)
	}
	if pointCloud != sceneimport.PointCloudPoints && pointCloud != sceneimport.PointCloudSpheres {
		return sceneimport.BlendOptions{}, clicore.Usagef("-point-cloud must be %s or %s, got %q", sceneimport.PointCloudPoints, sceneimport.PointCloudSpheres, pointCloud)
	}
	if evaluate != sceneimport.EvaluateViewport && evaluate != sceneimport.EvaluateRender {
		return sceneimport.BlendOptions{}, clicore.Usagef("-evaluate must be %s or %s, got %q", sceneimport.EvaluateViewport, sceneimport.EvaluateRender, evaluate)
	}
	return sceneimport.BlendOptions{Pose: pose, BakeSize: bakeSize, PointCloud: pointCloud, Extras: extras, Evaluate: evaluate}, nil
}
