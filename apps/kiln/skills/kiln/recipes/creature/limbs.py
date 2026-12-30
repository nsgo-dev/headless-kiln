# python3 limbs.py octopus.sculpt.yaml: adds the joints of limbs that stand all round a body to the file and writes the swaying clip sway.tween.yaml. Run it again after a change of N or J.
import sys
from math import *
N = 8                                       # limbs
J = [(.1,.2), (.26,.1), (.42,.05), (.6,.1)]  # joints of one limb: distance from the middle, height
body = '- {name: Body, head: [0,.2,0], tail: [0,.6,0]}'
bones, clip = ['skinBlend: .08', 'bones:', body], ['name: sway', 'keys:']
limbs = [(i, j, 2*pi*(i+.5)/N) for i in range(N) for j in range(len(J)-1)]  # angle from +Z towards +X
at = lambda a, p: '[%.3f,%.3f,%.3f]' % (p[0]*sin(a), p[1], p[0]*cos(a))
for i, j, a in limbs:
    bones.append('- {name: L%d_%d, parent: %s, head: %s, tail: %s}' % (i, j, 'L%d_%d' % (i, j-1) if j else 'Body', at(a, J[j]), at(a, J[j+1])))
for k in range(9):
    turn = [14*sin(2*pi*(k/8 - 2*i/N - .15*j)) for i, j, a in limbs]  # degrees up
    clip.append('- {t: %.1f, bones: {%s}}' % (.2*k, ', '.join('L%d_%d: {rotation: [%.1f,0,%.1f]}' % (i, j, -d*cos(a), d*sin(a)) for d, (i, j, a) in zip(turn, limbs))))
text = open(sys.argv[1]).read().split('skinBlend:')[0]
open(sys.argv[1], 'w').write(text + '\n'.join(bones) + '\n')
open('sway.tween.yaml', 'w').write('\n'.join(clip) + '\n')
