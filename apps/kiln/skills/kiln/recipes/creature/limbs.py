# python3 limbs.py octopus.sculpt.yaml: adds the joints of limbs that stand all round a body to the file. Run it again after a change of N or J.
import sys
from math import *
N = 8                                       # limbs
J = [(.1,.2), (.26,.1), (.42,.05), (.6,.1)]  # joints of one limb: distance from the middle, height
body = '- {name: Body, head: [0,.2,0], tail: [0,.6,0]}'
bones = ['skinBlend: .08', 'bones:', body]
limbs = [(i, j, 2*pi*(i+.5)/N) for i in range(N) for j in range(len(J)-1)]  # angle from +Z towards +X
at = lambda a, p: '[%.3f,%.3f,%.3f]' % (p[0]*sin(a), p[1], p[0]*cos(a))
for i, j, a in limbs:
    bones.append('- {name: L%d_%d, parent: %s, head: %s, tail: %s}' % (i, j, 'L%d_%d' % (i, j-1) if j else 'Body', at(a, J[j]), at(a, J[j+1])))
text = open(sys.argv[1]).read().split('skinBlend:')[0]
open(sys.argv[1], 'w').write(text + '\n'.join(bones) + '\n')
