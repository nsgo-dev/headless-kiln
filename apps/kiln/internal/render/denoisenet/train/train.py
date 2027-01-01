"""Trains the denoiser on what scenes.py rendered.

    python train.py DIR --hours 3 --out weights.bin

Every tenth scene is held back to choose between runs. The run goes on from DIR/last.pt when that exists. See README.md.
"""

import argparse
import glob
import os
import time

import numpy as np
import torch
import torch.nn.functional as F

import model


def read(path):
    head = np.fromfile(path, "<u4", 4)
    w, h, c = (int(v) for v in head[1:])
    return np.memmap(path, "<f2", "r", 16, (c, h, w))


class Data:
    def __init__(self, folders, seed):
        self.rng = np.random.default_rng(seed)
        self.train, self.test = [], []
        for ref in (ref for folder in folders for ref in sorted(glob.glob(os.path.join(folder, "renders", "*.ref.guides")))):
            noisy = [read(p) for p in sorted(glob.glob(ref.replace(".ref.guides", ".n*.guides")))]
            index = int(os.path.basename(ref)[1:5])
            if noisy:
                (self.test if index % 10 == 9 else self.train).append((read(ref), noisy))

    def batch(self, n, size):
        xs, ys = [], []
        r = self.rng
        while len(xs) < n:
            ref, noisy = self.train[r.integers(len(self.train))]
            x = noisy[r.integers(len(noisy))]
            _, h, w = x.shape
            # Of a few places take the noisiest, since much of a picture is plain.
            best = None
            for _ in range(2):
                t, l = r.integers(0, h - size + 1), r.integers(0, w - size + 1)
                part = np.asarray(x[15:17, t : t + size, l : l + size], "f4")
                score = np.sqrt(np.minimum(part, 4)).mean()
                if best is None or score > best[0]:
                    best = (score, t, l)
            _, t, l = best
            cut = np.s_[:, t : t + size, l : l + size]
            a, b = np.asarray(x[cut], "f4"), np.asarray(ref[:6][cut], "f4")
            if r.random() < 0.5:
                a, b = a[:, :, ::-1], b[:, :, ::-1]
            if r.random() < 0.5:
                a, b = a[:, ::-1], b[:, ::-1]
            if r.random() < 0.5:
                a, b = a.transpose(0, 2, 1), b.transpose(0, 2, 1)
            order = r.permutation(3)
            a, b = a.copy(), b.copy()
            for g in (0, 3, 6, 9):
                a[g : g + 3] = a[g : g + 3][order]
                if g < 6:
                    b[g : g + 3] = b[g : g + 3][order]
            turn = np.linalg.qr(r.normal(size=(3, 3)))[0].astype("f4")
            a[12:15] = np.einsum("ij,jhw->ihw", turn, a[12:15])
            xs.append(a)
            ys.append(b)
        return torch.from_numpy(np.stack(xs)), torch.from_numpy(np.stack(ys))


def tone(x):
    return torch.log1p(8 * x) / 2.2


def loss_of(d, r, k, ref):
    dr, rr = ref[:, 0:3] * k, ref[:, 3:6] * k
    total = 0.0
    y, t = tone(d + r), tone(dr + rr)
    for level in range(4):
        e = (y - t).abs()
        total = total + e.mean() * (1.0, 0.5, 0.5, 0.5)[level]
        if level == 0:
            total = total + 0.5 * ((y[..., 1:] - y[..., :-1] - t[..., 1:] + t[..., :-1]).abs().mean() + (y[..., 1:, :] - y[..., :-1, :] - t[..., 1:, :] + t[..., :-1, :]).abs().mean())
        y, t = F.avg_pool2d(y, 2), F.avg_pool2d(t, 2)
    shown = ((d + r).clamp_max(2) - (dr + rr).clamp_max(2)).square().mean((1, 2, 3)).add(1e-6).sqrt().mean()
    lobes = (tone(d) - tone(dr)).abs().mean() + (tone(r) - tone(rr)).abs().mean()
    return total + 0.5 * shown + 0.2 * lobes


def score(net, data, dev):
    """The geometric mean of the relative RMSE of the held-back scenes, in percent, for each sample count; a plain mean would be that of the two or three hardest scenes."""
    out = []
    with torch.no_grad():
        for ref, noisy in data.test:
            for x in noisy:
                h, w = (s // 32 * 32 for s in x.shape[1:])
                g = torch.from_numpy(np.asarray(x[:, :h, :w], "f4"))[None].to(dev)
                t = torch.from_numpy(np.asarray(ref[:6, :h, :w], "f4"))[None].to(dev)
                d, r, k = model.denoise(net, g)
                y, t = ((d + r) / k).clamp_max(1), (t[:, :3] + t[:, 3:]).clamp_max(1)
                out.append(float((y - t).square().mean().sqrt() / t.mean().clamp_min(1e-3)))
    out = np.array(out).reshape(len(data.test), -1)
    return 100 * np.exp(np.log(out.clip(1e-4)).mean(0))


def export(net, path):
    """Writes the weights as half floats in the order of net's parameters: for each layer its kernels, then its biases."""
    parts = [np.frombuffer(b"KDN1", "u1").tobytes(), np.array(model.WIDTHS, "<u4").tobytes()]
    parts += [p.detach().cpu().numpy().astype("<f2").tobytes() for p in net.parameters()]
    with open(path, "wb") as f:
        f.write(b"".join(parts))


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("dir", nargs="+", help="what scenes.py rendered; the first one keeps last.pt")
    p.add_argument("--hours", type=float, default=3)
    p.add_argument("--steps", type=int, default=0, help="stop the schedule after this many steps instead of by time")
    p.add_argument("--batch", type=int, default=8)
    p.add_argument("--crop", type=int, default=256)
    p.add_argument("--rate", type=float, default=4e-4)
    p.add_argument("--seed", type=int, default=1)
    p.add_argument("--out", default="weights.bin")
    p.add_argument("--fresh", action="store_true")
    a = p.parse_args()
    dev = "mps" if torch.backends.mps.is_available() else "cuda" if torch.cuda.is_available() else "cpu"
    torch.manual_seed(a.seed)
    data = Data(a.dir, a.seed)
    print(f"{len(data.train)} scenes to train on, {len(data.test)} held back, on {dev}", flush=True)
    net = model.Net().to(dev)
    print(f"{sum(p.numel() for p in net.parameters())} weights", flush=True)
    opt = torch.optim.AdamW(net.parameters(), lr=a.rate, betas=(0.9, 0.99), weight_decay=1e-4)
    mean = {k: v.detach().clone() for k, v in net.state_dict().items()}
    last, start, step = os.path.join(a.dir[0], "last.pt"), 0.0, 0
    if os.path.exists(last) and not a.fresh:
        s = torch.load(last, map_location=dev)
        net.load_state_dict(s["net"]), opt.load_state_dict(s["opt"])
        mean, start, step = s["mean"], 0.0, s["step"]
    t0, first, run = time.time(), step, []
    while True:
        done = (step - first) / a.steps if a.steps else (time.time() - t0) / (3600 * a.hours)
        if done >= 1:
            break
        for g in opt.param_groups:
            g["lr"] = float(a.rate * min(1, (step - first + 1) / 500) * max(0.01, (1 + np.cos(np.pi * done)) / 2))
        x, y = data.batch(a.batch, a.crop)
        x, y = x.to(dev), y.to(dev)
        d, r, k = model.denoise(net, x)
        loss = loss_of(d, r, k, y)
        opt.zero_grad()
        loss.backward()
        torch.nn.utils.clip_grad_norm_(net.parameters(), 1.0)
        opt.step()
        with torch.no_grad():
            for n, v in net.state_dict().items():
                mean[n].lerp_(v, 0.001 if step > 2000 else 0.01)
        step += 1
        if step % 50 == 0:
            run.append(loss.item())
        if step % 1000 == 0:
            live = {n: v.clone() for n, v in net.state_dict().items()}
            net.load_state_dict(mean)
            print(f"{step} {time.time() - t0:.0f}s loss {np.mean(run):.4f} held back {np.round(score(net, data, dev), 2)}", flush=True)
            export(net, a.out)
            net.load_state_dict(live)
            torch.save({"net": live, "opt": opt.state_dict(), "mean": mean, "step": step}, last)
            run = []
    net.load_state_dict(mean)
    print("held back", np.round(score(net, data, dev), 2))
    export(net, a.out)


if __name__ == "__main__":
    main()
