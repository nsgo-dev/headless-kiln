package unitypackage

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// Importer blocks of a generated .meta, by lower-case extension. Each names the importer Unity picks for the extension and only the fields every importer serializes; Unity fills the ones left out with the importer's defaults when it reads the file, as it does for a .meta an older editor wrote. The extensions follow Unity's manual (https://docs.unity3d.com/Manual/BuiltInImporters.html, class-TextAsset.html for the text files) and the mainObjectFileID of a native asset is its main object's class id times 100000 (https://docs.unity3d.com/Manual/ClassIDReference.html).
var (
	textureExts = []string{".png", ".jpg", ".jpeg", ".tga", ".psd", ".tif", ".tiff", ".bmp", ".gif", ".exr", ".hdr", ".iff", ".pict"}
	modelExts   = []string{".fbx", ".obj", ".dae", ".3ds", ".dxf", ".blend", ".max", ".ma", ".mb"}
	textExts    = []string{".txt", ".json", ".yaml", ".xml", ".csv", ".bytes", ".html", ".htm", ".fnt", ".md"}
	audioExts   = []string{".wav", ".ogg", ".mp3", ".aif", ".aiff", ".flac", ".mod", ".it", ".s3m", ".xm"}
	// nativeIDs are the mainObjectFileID of NativeFormatImporter assets: Material 21, PhysicMaterial 134, PhysicsMaterial2D 62, AnimationClip 74, AnimatorController 91, MonoBehaviour 114 (a ScriptableObject .asset), Cubemap 89, AudioMixerController 241.
	nativeIDs = map[string]int{".mat": 2100000, ".physicmaterial": 13400000, ".physicsmaterial2d": 6200000, ".anim": 7400000, ".controller": 9100000, ".overridecontroller": 22100000, ".asset": 11400000, ".cubemap": 8900000, ".mixer": 24100000, ".mask": 31900000}
)

const tail = "  userData: \n  assetBundleName: \n  assetBundleVariant: \n"

// Meta is a minimal .meta for the asset at assetPath under guid: the folder's DefaultImporter with folderAsset set, or the importer Unity picks for the file's extension. A .glb or .gltf gets no importer block, since its importer is a package's ScriptedImporter (glTFast or UnityGLTF) whose script guid depends on which is installed; Unity picks it by the extension and keeps the guid.
func Meta(assetPath, guid string, folder bool) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "fileFormatVersion: 2\nguid: %s\n", guid)
	if folder {
		b.WriteString("folderAsset: yes\nDefaultImporter:\n  externalObjects: {}\n" + tail)
		return []byte(b.String())
	}
	ext := strings.ToLower(path.Ext(assetPath))
	switch {
	case ext == ".glb" || ext == ".gltf":
	case ext == ".cs":
		b.WriteString("MonoImporter:\n  externalObjects: {}\n  serializedVersion: 2\n  defaultReferences: []\n  executionOrder: 0\n  icon: {instanceID: 0}\n" + tail)
	case slices.Contains(textureExts, ext):
		b.WriteString("TextureImporter:\n  externalObjects: {}\n" + tail)
	case slices.Contains(modelExts, ext):
		b.WriteString("ModelImporter:\n  externalObjects: {}\n" + tail)
	case slices.Contains(textExts, ext):
		b.WriteString("TextScriptImporter:\n  externalObjects: {}\n" + tail)
	case slices.Contains(audioExts, ext):
		b.WriteString("AudioImporter:\n  externalObjects: {}\n" + tail)
	case ext == ".shader":
		b.WriteString("ShaderImporter:\n  externalObjects: {}\n  defaultTextures: []\n  nonModifiableTextures: []\n" + tail)
	case ext == ".hlsl" || ext == ".cginc" || ext == ".glslinc":
		b.WriteString("ShaderIncludeImporter:\n  externalObjects: {}\n" + tail)
	case ext == ".prefab":
		b.WriteString("PrefabImporter:\n  externalObjects: {}\n" + tail)
	case nativeIDs[ext] != 0:
		fmt.Fprintf(&b, "NativeFormatImporter:\n  externalObjects: {}\n  mainObjectFileID: %d\n"+tail, nativeIDs[ext])
	default:
		b.WriteString("DefaultImporter:\n  externalObjects: {}\n" + tail)
	}
	return []byte(b.String())
}
