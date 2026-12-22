# Generates euler_compat_golden.json: Blender's compatible XYZ Euler conversion (mathutils Quaternion.to_euler with a compatible Euler), in degrees.
# Run: blender --background --factory-startup --python euler_compat_golden.py -- <out.json>
import json, math, random, sys
from mathutils import Euler, Quaternion

random.seed(7)
cases = []
for i in range(64):
    q = Quaternion([random.gauss(0, 1) for _ in range(4)])
    q.normalize()
    e = q.to_euler('XYZ')
    k = i % 4
    if k == 0:  # within about a turn of e
        prev = Euler([a + random.uniform(-1, 1) * math.radians(400) for a in e])
    elif k == 1:  # near the other angle set of the same rotation
        prev = Euler([e[0] + math.pi + random.uniform(-.3, .3), math.pi - e[1] + random.uniform(-.3, .3), e[2] + math.pi + random.uniform(-.3, .3)])
    elif k == 2:  # whole turns away
        prev = Euler([a + random.choice([-2, -1, 1, 2, 3]) * 2 * math.pi + random.uniform(-.5, .5) for a in e])
    else:  # anywhere
        prev = Euler([random.uniform(-12, 12) for _ in range(3)])
    c = q.to_euler('XYZ', prev)
    cases.append({"e": [math.degrees(a) for a in e], "prev": [math.degrees(a) for a in prev], "want": [math.degrees(a) for a in c]})
json.dump(cases, open(sys.argv[sys.argv.index("--") + 1], "w"))
