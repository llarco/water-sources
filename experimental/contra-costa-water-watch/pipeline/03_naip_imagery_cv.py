#!/usr/bin/env python3
"""
Step 3: High-Resolution 0.3 m USGS NAIP Aerial Imagery Acquisition &
Visual Water-Infrastructure Feature Scoring for Contra Costa County.

Fetches real 0.3 m NAIP RGB imagery chips via the USGS National Map ImageServer
for:
  (a) Calibration set of known small registered Contra Costa water systems (from SABL)
  (b) Top-ranked Candidate Unregistered Sites from Step 2

Extracts interpretable computer-vision features per chip:
  - Circular high-albedo tank / enclosure candidates (shape circularity + physical diameter 2.5–22 m)
  - Rectangular roof / structure count & impervious footprint fraction
  - Irrigated green oasis index (Excess Green ExG)
  - Fuses Vector Statutory Score (HSC § 116275) + Aerial Visual Score -> Composite Priority Score (0–100)
"""

import base64
import io
import json
import math
from collections import deque
from pathlib import Path
import numpy as np
from PIL import Image
import requests
from shapely.geometry import shape

BASE_DIR = Path(__file__).resolve().parent.parent
RAW_DIR = BASE_DIR / "data" / "raw"
PROC_DIR = BASE_DIR / "data" / "processed"
CHIP_DIR = BASE_DIR / "data" / "naip_chips"
CHIP_DIR.mkdir(parents=True, exist_ok=True)

NAIP_EXPORT_URL = "https://imagery.nationalmap.gov/arcgis/rest/services/USGSNAIPImagery/ImageServer/exportImage"
SESSION = requests.Session()
SESSION.headers.update({"User-Agent": "ContraCostaWaterWatch/1.0 (Regulator Pilot)"})

M_PER_DEG_LAT = 110996.0
M_PER_DEG_LON = 87780.0


def fetch_naip_chip(lat: float, lon: float, half_width_m: float = 110.0, size_px: int = 320) -> Image.Image:
    """Download a 0.3 m–0.7 m/px RGB aerial chip centered on (lat, lon) from USGS NAIP ImageServer."""
    dlat = half_width_m / M_PER_DEG_LAT
    dlon = half_width_m / M_PER_DEG_LON
    bbox = f"{lon - dlon},{lat - dlat},{lon + dlon},{lat + dlat}"
    params = {
        "bbox": bbox,
        "bboxSR": "4326",
        "imageSR": "4326",
        "size": f"{size_px},{size_px}",
        "format": "jpg",
        "f": "image",
    }
    r = SESSION.get(NAIP_EXPORT_URL, params=params, timeout=30)
    r.raise_for_status()
    return Image.open(io.BytesIO(r.content)).convert("RGB")


def connected_components_metrics(mask: np.ndarray, m_per_px: float):
    """Pure-numpy/Python BFS connected components on a boolean mask."""
    h, w = mask.shape
    visited = np.zeros_like(mask, dtype=np.bool_)
    tank_candidates = []
    roof_candidates = []

    ys, xs = np.nonzero(mask)
    for start_y, start_x in zip(ys, xs):
        if visited[start_y, start_x]:
            continue
        q = deque([(int(start_y), int(start_x))])
        visited[start_y, start_x] = True
        pixels = []
        border_px = 0
        min_y = max_y = int(start_y)
        min_x = max_x = int(start_x)

        while q:
            cy, cx = q.popleft()
            pixels.append((cy, cx))
            if cy < min_y: min_y = cy
            if cy > max_y: max_y = cy
            if cx < min_x: min_x = cx
            if cx > max_x: max_x = cx

            is_border = False
            for ny, nx in ((cy - 1, cx), (cy + 1, cx), (cy, cx - 1), (cy, cx + 1)):
                if 0 <= ny < h and 0 <= nx < w:
                    if mask[ny, nx]:
                        if not visited[ny, nx]:
                            visited[ny, nx] = True
                            q.append((ny, nx))
                    else:
                        is_border = True
                else:
                    is_border = True
            if is_border:
                border_px += 1

        area_px = len(pixels)
        if area_px < 12 or area_px > 4500:
            continue

        bh = max_y - min_y + 1
        bw = max_x - min_x + 1
        aspect = max(bh, bw) / max(min(bh, bw), 1)
        fill_ratio = area_px / max(bh * bw, 1)
        # Approximate perimeter & circularity (4*pi*A / P^2)
        perim = max(border_px * 1.12, 1.0)
        circularity = (4.0 * math.pi * area_px) / (perim * perim)
        area_sqm = area_px * (m_per_px ** 2)
        eq_diam_m = 2.0 * math.sqrt(area_sqm / math.pi)
        cx_px = (min_x + max_x) / 2.0
        cy_px = (min_y + max_y) / 2.0

        # Circular water storage tank / pressure-tank pad signature:
        # diameter ~2.5 m to 22 m, compact aspect ratio <= 1.38, high circularity & disk fill (~0.62–0.90)
        if 2.5 <= eq_diam_m <= 22.0 and aspect <= 1.38 and circularity >= 0.52 and 0.58 <= fill_ratio <= 0.92:
            tank_candidates.append({
                "x_pct": round(cx_px / w * 100, 1),
                "y_pct": round(cy_px / h * 100, 1),
                "diam_m": round(eq_diam_m, 1),
                "circularity": round(circularity, 2),
            })
        elif area_sqm >= 35.0 and fill_ratio >= 0.42:
            roof_candidates.append({
                "area_sqm": round(area_sqm, 1),
                "x_pct": round(cx_px / w * 100, 1),
                "y_pct": round(cy_px / h * 100, 1),
            })

    return tank_candidates, roof_candidates


def analyze_naip_chip(img: Image.Image, half_width_m: float = 110.0) -> dict:
    """Extract interpretable visual infrastructure features from a NAIP RGB chip."""
    arr = np.asarray(img, dtype=np.float32)
    h, w, _ = arr.shape
    m_per_px = (2.0 * half_width_m) / float(w)

    r, g, b = arr[:, :, 0], arr[:, :, 1], arr[:, :, 2]
    lum = 0.299 * r + 0.587 * g + 0.114 * b
    cmax = np.maximum(np.maximum(r, g), b)
    cmin = np.minimum(np.minimum(r, g), b)
    sat = (cmax - cmin) / np.maximum(cmax, 1.0)

    # Excess Green index for irrigated vegetation / oasis landscaping
    exg = (2.0 * g - r - b) / 255.0
    green_frac = float(np.mean(exg > 0.09))

    # Bright neutral surfaces (galvanized/white water tanks, metal/composite roofs, concrete pads)
    bright_neutral = (lum > 168.0) & (sat < 0.24)
    impervious_frac = float(np.mean((lum > 135.0) & (sat < 0.22)))

    # Local brightness contrast (structures popping out above surrounding ground/trees)
    tanks, roofs = connected_components_metrics(bright_neutral, m_per_px)
    # Keep top 5 cleanest tank candidates
    tanks.sort(key=lambda t: t["circularity"], reverse=True)
    tanks = tanks[:5]

    # Visual infrastructure score (0–20 pts)
    cv_score = 0
    cv_signals = []
    if len(tanks) >= 2:
        cv_score += 9
        cv_signals.append(f"{len(tanks)} circular bright tank/pad candidates (diam {tanks[0]['diam_m']} m)")
    elif len(tanks) == 1:
        cv_score += 5
        cv_signals.append(f"1 circular tank/enclosure candidate (diam {tanks[0]['diam_m']} m)")

    if len(roofs) >= 8:
        cv_score += 8
        cv_signals.append(f"Dense roof cluster ({len(roofs)} bright structure footprints detected)")
    elif len(roofs) >= 3:
        cv_score += 5
        cv_signals.append(f"{len(roofs)} structure roofs detected in 220 m NAIP window")
    elif len(roofs) >= 1:
        cv_score += 2
        cv_signals.append(f"{len(roofs)} primary structure footprint detected")

    if impervious_frac >= 0.18:
        cv_score += 3
        cv_signals.append(f"High impervious/built-up surface ({impervious_frac*100:.0f}%)")
    if green_frac >= 0.15 and len(roofs) >= 2:
        cv_signals.append(f"Active irrigated canopy/landscaping ({green_frac*100:.0f}% ExG)")

    if not cv_signals:
        cv_signals.append("Low visible above-ground infrastructure (pipes/wellheads may be buried or tree-covered)")

    return {
        "cv_score": min(cv_score, 20),
        "tank_candidates": tanks,
        "tank_count": len(tanks),
        "roof_count": len(roofs),
        "impervious_pct": round(impervious_frac * 100.0, 1),
        "green_pct": round(green_frac * 100.0, 1),
        "cv_signals": cv_signals,
        "window_m": int(half_width_m * 2),
        "m_per_px": round(m_per_px, 2),
    }


def img_to_b64(img: Image.Image, thumb_px: int = 240, quality: int = 74) -> str:
    thumb = img.resize((thumb_px, thumb_px), Image.Resampling.LANCZOS)
    buf = io.BytesIO()
    thumb.save(buf, format="JPEG", quality=quality, optimize=True)
    return "data:image/jpeg;base64," + base64.b64encode(buf.getvalue()).decode("ascii")


def main():
    candidates = json.load(open(PROC_DIR / "candidates_vector.json"))
    sabl_feats = json.load(open(RAW_DIR / "swrcb_sabl_cc.geojson"))["features"]

    # 1. Fetch & analyze calibration set of known small registered Contra Costa systems
    print("[1/2] Fetching 0.3 m NAIP calibration chips for known small registered Contra Costa water systems...")
    target_cal_ids = {
        "CA0706004",  # Oakley Mutual Water Co (Failing CWS)
        "CA0707573",  # Delta Mutual Water Co (Failing CWS)
        "CA0707613",  # Willow Mobile Home Park (CWS)
        "CA0707507",  # Willow Park Marina (Failing CWS)
        "CA0706028",  # Knightsen Elementary School (At-Risk NTNCWS)
        "CA0707589",  # Bella Vista Water Sys (Failing CWS)
    }
    calibration_results = []
    for f in sabl_feats:
        p = f["properties"]
        pid = (p.get("SABL_PWSID") or "").strip()
        if pid not in target_cal_ids:
            continue
        g = shape(f["geometry"])
        pt = g.representative_point()
        try:
            chip = fetch_naip_chip(pt.y, pt.x, half_width_m=110.0, size_px=320)
            chip.save(CHIP_DIR / f"cal_{pid}.jpg", quality=85)
            metrics = analyze_naip_chip(chip, half_width_m=110.0)
            calibration_results.append({
                "pwsid": pid,
                "name": p.get("WATER_SYSTEM_NAME"),
                "federal_type": p.get("FEDERAL_CLASSIFICATION"),
                "population": p.get("POPULATION"),
                "connections": p.get("SERVICE_CONNECTIONS"),
                "lat": round(pt.y, 6),
                "lon": round(pt.x, 6),
                "naip_cv": metrics,
                "naip_thumb": img_to_b64(chip, thumb_px=200, quality=70),
            })
            print(f"  Calibrated {pid} ({p.get('WATER_SYSTEM_NAME')}): cv={metrics['cv_score']} tanks={metrics['tank_count']} roofs={metrics['roof_count']}")
        except Exception as e:
            print(f"  Calibration fetch failed for {pid}: {e}")

    # 2. Fetch & analyze NAIP chips for top 32 candidate unregistered sites
    top_n = min(32, len(candidates))
    print(f"[2/2] Fetching & analyzing 0.3 m NAIP chips for top {top_n} Contra Costa candidates...")
    for i, c in enumerate(candidates):
        if i < top_n:
            half_w = 120.0 if c["source_track"] != "Assessor Facility" else 95.0
            try:
                chip = fetch_naip_chip(c["lat"], c["lon"], half_width_m=half_w, size_px=320)
                chip_path = CHIP_DIR / f"{c['candidate_id']}.jpg"
                chip.save(chip_path, quality=85)
                metrics = analyze_naip_chip(chip, half_width_m=half_w)
                c["naip_cv"] = metrics
                c["naip_thumb"] = img_to_b64(chip, thumb_px=240, quality=72)
                c["naip_chip_file"] = str(chip_path.relative_to(BASE_DIR))
                # Fuse Vector Score (0–85 weighted) + Aerial CV Score (0–20) -> Composite (0–100)
                composite = int(round(min(100, c["vector_score"] * 0.85 + metrics["cv_score"] * 0.95)))
                c["composite_score"] = composite
                print(
                    f"  [{i+1:2d}/{top_n}] {c['candidate_id']} | vec={c['vector_score']:2d} + cv={metrics['cv_score']:2d} "
                    f"-> total={composite:2d} | tanks={metrics['tank_count']} roofs={metrics['roof_count']} | {c['name'][:36]}"
                )
            except Exception as e:
                print(f"  NAIP fetch failed for {c['candidate_id']}: {e}")
                c["naip_cv"] = None
                c["naip_thumb"] = None
                c["composite_score"] = int(round(c["vector_score"] * 0.85))
        else:
            c["naip_cv"] = None
            c["naip_thumb"] = None
            c["composite_score"] = int(round(c["vector_score"] * 0.85))

        # Assign Priority Tier
        if c["composite_score"] >= 68:
            c["priority_tier"] = "High"
        elif c["composite_score"] >= 48:
            c["priority_tier"] = "Medium"
        else:
            c["priority_tier"] = "Low"

    # Re-sort by composite score
    candidates.sort(key=lambda c: (c["composite_score"], c["vector_score"]), reverse=True)
    for i, c in enumerate(candidates):
        c["rank"] = i + 1

    with open(PROC_DIR / "candidates_scored.json", "w", encoding="utf-8") as f:
        json.dump(candidates, f, indent=2)

    with open(PROC_DIR / "naip_calibration.json", "w", encoding="utf-8") as f:
        json.dump(calibration_results, f, indent=2)

    high = sum(1 for c in candidates if c["priority_tier"] == "High")
    med = sum(1 for c in candidates if c["priority_tier"] == "Medium")
    low = sum(1 for c in candidates if c["priority_tier"] == "Low")
    print(f"\n=== NAIP CV Fusion Complete: High={high}, Medium={med}, Low={low} (Total={len(candidates)}) ===")


if __name__ == "__main__":
    main()
