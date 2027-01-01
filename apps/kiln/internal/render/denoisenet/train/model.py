"""The denoising network, as denoisenet's Go and WGSL code run it. A change here needs the same one there."""

import torch
import torch.nn as nn
import torch.nn.functional as F

CHANNELS = 19  # of a .guides file; see Guides in guides.go
WIDTHS = (48, 64, 80, 96)  # of the features at 1/2, 1/4, 1/8 and 1/16 of the size
TAPS = 25  # a 5x5 kernel
LEVELS = 5  # kernels at the full size and at each of those
EPS = 0.02
LUMA = (0.2126, 0.7152, 0.0722)


def luminance(x):
    return x[:, 0:1] * LUMA[0] + x[:, 1:2] * LUMA[1] + x[:, 2:3] * LUMA[2]


def exposure(g):
    """The factor that brings each picture to the brightness the network knows."""
    l = luminance(g[:, 0:3] + g[:, 3:6]).clamp_min(0)
    return 0.2 / l.sqrt().mean((1, 2, 3), keepdim=True).square().clamp_min(1e-8)


def split(g):
    """The light of each lobe at that brightness without the color it is tinted by, those colors, and the network's input."""
    k = exposure(g)
    da, ra = g[:, 6:9] + EPS, g[:, 9:12] + EPS
    d, r = g[:, 0:3] * k / da, g[:, 3:6] * k / ra
    dist = g[:, 17:18]
    far = dist.sum((2, 3), keepdim=True) / (dist > 0).float().sum((2, 3), keepdim=True).clamp_min(1)
    x = torch.cat(
        [
            torch.log1p(d),
            torch.log1p(r),
            torch.log1p(4 * g[:, 15:16] * k / luminance(da)),
            torch.log1p(4 * g[:, 16:17] * k / luminance(ra)),
            g[:, 6:9],
            g[:, 9:12],
            g[:, 12:15],
            dist / (dist + far.clamp_min(1e-6)),
            g[:, 18:19],
        ],
        1,
    )
    return k, d, r, da, ra, x


def conv(a, b, k=3):
    return nn.Conv2d(a, b, k, padding=k // 2)


class Net(nn.Module):
    def __init__(self, widths=WIDTHS):
        super().__init__()
        w = widths
        self.enc = nn.ModuleList()
        before = CHANNELS * 4
        for c in w:
            self.enc.append(nn.ModuleList([conv(before, c), conv(c, c)]))
            before = c
        self.dec = nn.ModuleList()
        for i in range(len(w) - 2, -1, -1):
            self.dec.append(nn.ModuleList([conv(w[i + 1] + w[i], w[i]), conv(w[i], w[i])]))
        # For each of the two lobes a kernel, the share of the next level and how far to trust a pixel there.
        out = 2 * (TAPS + 2)
        self.heads = nn.ModuleList([conv(w[0], 4 * out, 1)] + [conv(c, out, 1) for c in w])

    def forward(self, x):
        """The outputs for each level, the full size first."""
        x = F.pixel_unshuffle(x, 2)
        skips = []
        for i, (a, b) in enumerate(self.enc):
            if i:
                x = F.max_pool2d(x, 2)
            x = F.relu(b(F.relu(a(x))))
            skips.append(x)
        outs = [self.heads[len(skips)](x)]
        for i, (a, b) in zip(range(len(skips) - 2, -1, -1), self.dec):
            x = torch.cat([F.interpolate(x, scale_factor=2, mode="nearest"), skips[i]], 1)
            x = F.relu(b(F.relu(a(x))))
            outs.insert(0, self.heads[i + 1](x))
        outs.insert(0, F.pixel_shuffle(self.heads[0](x), 2))
        return outs


def apply_kernel(x, logits):
    n, c, h, w = x.shape
    inside = F.unfold(torch.ones_like(x[:1, :1]), 5, padding=2).view(1, TAPS, h, w)
    k = torch.softmax(logits.masked_fill(inside == 0, -1e4), 1)
    return (F.unfold(x, 5, padding=2).view(n, c, TAPS, h, w) * k[:, None]).sum(2)


def up(x):
    return F.interpolate(x, scale_factor=2, mode="bilinear", align_corners=False)


def filter_lobe(x, outs, lobe):
    """Filters x with the kernels of one lobe at every level and joins the levels, the coarsest first."""
    parts, filtered = [], []
    for i, o in enumerate(outs):
        o = o[:, lobe * (TAPS + 2) : (lobe + 1) * (TAPS + 2)]
        parts.append(torch.sigmoid(o[:, TAPS : TAPS + 1]))
        filtered.append(apply_kernel(x, o[:, :TAPS]))
        if i + 1 < len(outs):
            trust = torch.sigmoid(o[:, TAPS + 1 :]) + 1e-4
            x = F.avg_pool2d(x * trust, 2) / F.avg_pool2d(trust, 2)
    y = filtered[-1]
    for i in range(len(outs) - 2, -1, -1):
        y = filtered[i] + parts[i] * (up(y) - up(F.avg_pool2d(filtered[i], 2)))
    return y


def denoise(net, g):
    """The clean diffuse light and the rest of the guides g, whose sides are multiples of 32, at the network's brightness, and that brightness."""
    k, d, r, da, ra, x = split(g)
    outs = net(x)
    return filter_lobe(d, outs, 0).clamp_min(0) * da, filter_lobe(r, outs, 1).clamp_min(0) * ra, k
