package scenecore3

// MaxTextureSize is the largest side of a synthesized texture: 4096, the 2D texture size every WebGL 2 and OpenGL ES 3.0 device NSGo Game targets supports in practice.
const MaxTextureSize = 4096

// MaxBakeSize is the largest side of a map kiln bakemaps writes: 16384, the 2D texture size desktop GPUs reach. A map above MaxTextureSize has to be scaled down for phones and WebGL.
const MaxBakeSize = 16384
