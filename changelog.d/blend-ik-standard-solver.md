### Changed

- `.blend` import solves IK constraints as Blender's standard solver does, through the chain count, Use Tail, pole target, iterations, influence and the bones' IK stretch, stiffness and locked axes, and reports IK limits the chain reaches, locked axes on bones posed away from their rest, a pole target at an influence below 1, a target's rotation, the iTaSC solver, chains sharing bones and bones posed with uneven scales as approximated (#2809 by @houko)
