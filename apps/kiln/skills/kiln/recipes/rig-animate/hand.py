import json, subprocess, sys
rig, tip = sys.argv[1], [float(v) for v in sys.argv[2].split(',')]
run = lambda *a: subprocess.run(['kiln', 'pose', *a], check=True, capture_output=True, text=True).stdout
head = {b['name']: b['head'] for b in json.loads(run('bones', rig, '-json'))['skeleton']['bones']}
# first joint and tip as fractions of the hand's length: along it, toward the thumb (+Z), out of the palm
rows = {'Thumb': ((.19, .11, .1), (.47, .42, .16))}
for i, f in enumerate(['Index', 'Middle', 'Ring', 'Little']): rows[f] = ((.48, .21-.14*i, 0), (.98, .21-.14*i, 0))
for side, s in ('Left', 1), ('Right', -1):
    w = head[side + 'Hand']; d = [s*tip[0]-w[0], tip[1]-w[1], tip[2]-w[2]]; size = sum(v*v for v in d)**.5
    for finger, (a, b) in rows.items():
        parent, last = side + 'Hand', (0, 0, 0)
        for j, name in enumerate(['Metacarpal', 'Proximal', 'Distal'] if finger == 'Thumb' else ['Proximal', 'Intermediate', 'Distal']):
            at = [p + (q-p)*j*.36 for p, q in zip(a, b)]; u, f, n = [q-p for p, q in zip(last, at)]
            run('add-bone', rig, '-name', side+finger+name, '-parent', parent, '-o', rig, '-pos=%f,%f,%f' % (d[0]*u + s*d[1]*n, d[1]*u - s*d[0]*n, d[2]*u + size*f))
            parent, last = side+finger+name, at
