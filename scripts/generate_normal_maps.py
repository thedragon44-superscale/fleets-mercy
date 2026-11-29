#!/usr/bin/env python3
"""
Generate tangent-space normal maps (src/assets/normals/<ship>_n.png) from the
aligned unit sprites in src/assets/.

Combines:
  1. Macro 3D hull bevel curvature from the alpha silhouette (rounded fuselage shading)
  2. Medium armor plate relief from smoothed luminance
  3. Fine panel seam & greeble detail from sharp luminance

Transparent background pixels are filled with neutral flat normal (128, 128, 255)
so GPU trilinear mipmapping never bleeds invalid normals across hull silhouettes.
"""

from pathlib import Path
import numpy as np
from PIL import Image, ImageFilter

REPO_ROOT = Path(__file__).resolve().parent.parent
SRC_ASSETS_DIR = REPO_ROOT / "src" / "assets"
NORMALS_DIR = SRC_ASSETS_DIR / "normals"

UNIT_FILES = [
    "aegis.png",
    "assault.png",
    "cryo.png",
    "flagship.png",
    "grav.png",
    "ion.png",
    "lancer.png",
    "mining.png",
    "phantom.png",
    "plasma.png",
    "recon.png",
    "specter.png",
    "supply.png",
    "torpedo.png",
    "turret.png",
    "viper.png",
    "vortex.png",
    "wall.png",
    "warp.png",
]

NORMAL_SIZE = 512


def sobel_xy(arr: np.ndarray) -> tuple[np.ndarray, np.ndarray]:
    """Compute 3x3 Sobel gradients (gx, gy) on a 2D float32 height field."""
    p = np.pad(arr, 1, mode="edge")
    gx = (
        -p[:-2, :-2] + p[:-2, 2:]
        - 2.0 * p[1:-1, :-2] + 2.0 * p[1:-1, 2:]
        - p[2:, :-2] + p[2:, 2:]
    ) * 0.25
    gy = (
        -p[:-2, :-2] - 2.0 * p[:-2, 1:-1] - p[:-2, 2:]
        + p[2:, :-2] + 2.0 * p[2:, 1:-1] + p[2:, 2:]
    ) * 0.25
    return gx, gy


def generate_normal_map(src_path: Path, dst_path: Path) -> None:
    with Image.open(src_path) as im:
        rgba = im.convert("RGBA")
        if rgba.size != (NORMAL_SIZE, NORMAL_SIZE):
            rgba = rgba.resize((NORMAL_SIZE, NORMAL_SIZE), Image.Resampling.LANCZOS)

        arr = np.asarray(rgba, dtype=np.float32) / 255.0
        alpha = arr[:, :, 3]
        lum = 0.299 * arr[:, :, 0] + 0.587 * arr[:, :, 1] + 0.114 * arr[:, :, 2]

        # 1. Macro fuselage bevel from blurred alpha silhouette (gives rounded 3D hull form)
        alpha_img = Image.fromarray((alpha * 255.0).astype(np.uint8), mode="L")
        bevel_near = np.asarray(alpha_img.filter(ImageFilter.GaussianBlur(radius=9)), dtype=np.float32) / 255.0
        bevel_far = np.asarray(alpha_img.filter(ImageFilter.GaussianBlur(radius=24)), dtype=np.float32) / 255.0
        bevel_h = (0.55 * bevel_near + 0.45 * bevel_far) * np.clip(alpha * 2.5, 0.0, 1.0)

        # 2. Medium armor plate relief
        lum_masked = lum * alpha
        lum_img = Image.fromarray((np.clip(lum_masked, 0.0, 1.0) * 255.0).astype(np.uint8), mode="L")
        mid_h = np.asarray(lum_img.filter(ImageFilter.GaussianBlur(radius=2.2)), dtype=np.float32) / 255.0

        # 3. Fine panel lines & surface micro-detail
        fine_h = lum_masked

        gx_b, gy_b = sobel_xy(bevel_h)
        gx_m, gy_m = sobel_xy(mid_h)
        gx_f, gy_f = sobel_xy(fine_h)

        # Blend macro bevel curvature + armor plates + crisp surface greebles
        dx = 6.5 * gx_b + 2.4 * gx_m + 1.35 * gx_f
        dy = 6.5 * gy_b + 2.4 * gy_m + 1.35 * gy_f

        # Screen Y-down tangent space: outward normal = normalize(-dx, -dy, 1)
        nx = -dx
        ny = -dy
        nz = np.ones_like(nx, dtype=np.float32)
        inv_len = 1.0 / np.sqrt(nx * nx + ny * ny + nz * nz + 1e-8)
        nx *= inv_len
        ny *= inv_len
        nz *= inv_len

        # Blend smoothly to neutral flat normal (0, 0, 1) outside the hull silhouette
        mask = np.clip(alpha * 3.0, 0.0, 1.0)
        nx = nx * mask
        ny = ny * mask
        nz = nz * mask + (1.0 - mask)

        out = np.empty((NORMAL_SIZE, NORMAL_SIZE, 3), dtype=np.uint8)
        out[:, :, 0] = np.clip(np.round((nx * 0.5 + 0.5) * 255.0), 0, 255).astype(np.uint8)
        out[:, :, 1] = np.clip(np.round((ny * 0.5 + 0.5) * 255.0), 0, 255).astype(np.uint8)
        out[:, :, 2] = np.clip(np.round((nz * 0.5 + 0.5) * 255.0), 0, 255).astype(np.uint8)

        Image.fromarray(out, mode="RGB").save(dst_path, format="PNG", optimize=True)


def main() -> None:
    NORMALS_DIR.mkdir(parents=True, exist_ok=True)
    total_bytes = 0
    for filename in UNIT_FILES:
        src = SRC_ASSETS_DIR / filename
        if not src.exists():
            print(f"[SKIP] Missing {src}")
            continue
        stem = src.stem
        dst = NORMALS_DIR / f"{stem}_n.png"
        generate_normal_map(src, dst)
        sz = dst.stat().st_size
        total_bytes += sz
        print(f"[OK] {dst.name:16s} -> {NORMAL_SIZE}x{NORMAL_SIZE} RGB ({sz/1024:5.1f} KB)")
    print(f"\nTotal normal maps: {total_bytes/1024/1024:.2f} MB")


if __name__ == "__main__":
    main()
