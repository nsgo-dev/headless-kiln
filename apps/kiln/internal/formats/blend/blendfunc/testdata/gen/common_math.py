"""Shared input sets for the math, vector math, mix and map range suites."""

from harness import N


def edge_floats(h):
    """Three float inputs a, b, c that hit the operations' edge cases: zeros, negatives, integers, equal pairs, values past 1 and tiny values."""
    a, b, c = h.uniform(-10, 10), h.uniform(-10, 10), h.uniform(-10, 10)
    special = [0.0, -0.0, 1.0, -1.0, 0.5, -0.5, 2.0, -2.0, 3.0, -3.0, 1e-7, -1e-7, 0.25, 7.5, -7.5, 100.0]
    for i, v in enumerate(special):
        a[i] = v
        b[16 + i] = v
        c[32 + i] = v
    for i in range(48, 64):  # b == 0
        b[i] = 0.0
    for i in range(64, 80):  # a == b, and nearly equal
        b[i] = a[i] if i % 2 else a[i] + 1e-6
    for i in range(80, 96):  # integer exponents with negative bases
        a[i] = -abs(a[i])
        b[i] = float(int(b[i]))
    for i in range(96, 112):  # values in [-1.2, 1.2] for asin/acos/tanh
        a[i] = a[i] / 8.0
    for i in range(112, 128):  # min > max for wrap/clamp
        b[i], c[i] = -abs(b[i]), abs(c[i])
    return a, b, c


def colors(h, alpha=True):
    """RGBA colours in [-0.2, 1.5] plus greys, black, white and pure hues."""
    vals = []
    for i in range(N):
        if i < 16:
            g = i / 15.0
            rgb = [g, g, g]
        elif i < 32:
            k = i - 16
            rgb = [[1, 0, 0], [0, 1, 0], [0, 0, 1], [1, 1, 0], [0, 1, 1], [1, 0, 1]][k % 6]
            rgb = [x * (0.3 + 0.1 * k) for x in rgb]
        else:
            rgb = [h.rng.uniform(-0.2, 1.5) for _ in range(3)]
        vals += rgb + [h.rng.uniform(0, 1) if alpha else 1.0]
    return vals


def drop_alpha(c):
    return [c[j] for j in range(len(c)) if j % 4 != 3]
