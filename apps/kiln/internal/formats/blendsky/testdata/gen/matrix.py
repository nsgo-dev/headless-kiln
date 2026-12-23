# Derives the XYZ to scene-linear matrix Cycles builds from Blender's colour config (scene_linear to aces_interchange, then ACES AP0 to XYZ); run with the Python of a Blender whose PyOpenColorIO loads that config.
import PyOpenColorIO as OCIO, numpy as np
cfg = OCIO.GetCurrentConfig()
p = cfg.getProcessor("scene_linear", "aces_interchange").getDefaultCPUProcessor()
rows = np.eye(3, dtype=np.float32)
out = np.array([p.applyRGB(list(map(float, r))) for r in rows], dtype=np.float64)  # row i = M e_i
aces_to_rgb = np.linalg.inv(out.T)   # transposed inverse of rows = inv(M)
ap0_to_xyz = np.array([[0.938280,-0.004451,0.016628],[0.337369,0.729522,-0.066890],[0.001174,-0.003711,1.091595]], dtype=np.float32).astype(np.float64)
m = aces_to_rgb @ np.linalg.inv(ap0_to_xyz)
np.set_printoptions(precision=9, suppress=True)
print(m.astype(np.float32).tolist())
print(m)
