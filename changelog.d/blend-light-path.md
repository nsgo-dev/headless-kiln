### Added

- `.blend` import evaluates the Light Path node as a Cycles bake does, a camera ray of length one at depth zero, with a report, and reports Camera Data, Raycast and Script nodes by name and a Vertex Weight modifier whose mask texture uses texture nodes, which it read as the texture's plain type before (#3085 by @houko)
