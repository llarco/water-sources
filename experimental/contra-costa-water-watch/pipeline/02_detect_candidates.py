#!/usr/bin/env python3
"""
Step 2: Geospatial Subtraction & Candidate Unregistered Water System Detection
for Contra Costa County, California.

Methodology (Vector-First Regulatory Funnel):
  1. Build unified registered service coverage mask:
       - All SWRCB SABL polygons intersecting Contra Costa (including cross-county EBMUD & DSRSD)
       - All SWRCB SAFER Outreach Tool polygons/buffers (covers active SDWIS systems missing SABL)
       - 120 m protective buffer around all 15 registered State Small Water Systems (SSWS)
  2. Track A — Institutional, Multi-Unit & Transient Assessor Parcels Outside Coverage:
       - Live Contra Costa County Assessor parcels with high-signal USE_CODEs
         (Mobile Home Parks/Motels, Apartments, Schools, Churches, Boat Harbors,
          Restaurants, Industrial Parks, Care Facilities, Recreational Clubs)
       - Subtract registered coverage mask + filter unimproved vacant land.
  3. Track B — Populated 2020 Census Block Clusters Outside Coverage:
       - Fetch all populated 2020 Census Blocks in Contra Costa (TIGERweb)
       - Subtract registered coverage mask (excluding <40 m boundary digitization slivers)
       - Cluster contiguous/nearby uncovered blocks (within 250 m) meeting HSC § 116275
         statutory floors (>= 5 HU or >= 15 residents).
       - Enrich clusters with Contra Costa Assessor parcel counts/use codes & addresses.
  4. Merge Track A + Track B, enrich with:
       - Distance to nearest Registered PWS (SB 88 / SAFER consolidation proximity)
       - SWRCB PLSS Domestic Well Groundwater Quality & Water Shortage Risk
       - Nearest City / CDP name
       - Auditable CA Health & Safety Code § 116275 classification & initial score.
"""

import json
import math
from pathlib import Path
from collections import Counter
import requests
from shapely.geometry import shape, mapping, Point
from shapely.ops import unary_union
from shapely.strtree import STRtree

BASE_DIR = Path(__file__).resolve().parent.parent
RAW_DIR = BASE_DIR / "data" / "raw"
PROC_DIR = BASE_DIR / "data" / "processed"
PROC_DIR.mkdir(parents=True, exist_ok=True)

SESSION = requests.Session()
SESSION.headers.update({"User-Agent": "ContraCostaWaterWatch/1.0 (Regulator Pilot)"})

# Meters per degree at Contra Costa latitude (~37.9° N)
M_PER_DEG_LAT = 110996.0
M_PER_DEG_LON = 87780.0
SQKM_PER_SQDEG = (M_PER_DEG_LAT * M_PER_DEG_LON) / 1e6
ACRES_PER_SQDEG = SQKM_PER_SQDEG * 247.105

# High-signal Contra Costa Assessor USE_CODEs mapped to CA HSC § 116275 regulatory category
HIGH_SIGNAL_USE_CODES = {
    44: ("Potential CWS (Mobile Home / Lodging)", "HSC § 116275(i)", 34),
    28: ("Potential CWS (Apartments 60+ Units)", "HSC § 116275(i)", 36),
    27: ("Potential CWS (Apartments 25-59 Units)", "HSC § 116275(i)", 34),
    26: ("Potential CWS (Apartments 13-24 Units)", "HSC § 116275(i)", 30),
    25: ("Potential SSWS/CWS (Apartments 5-12 Units)", "HSC § 116275(n)", 24),
    76: ("Potential CWS (Residential Care / Assisted Living)", "HSC § 116275(i)", 32),
    70: ("Potential CWS/NTNCWS (Care / Rehab Facility)", "HSC § 116275(i)/(k)", 30),
    72: ("Potential NTNCWS (School / College)", "HSC § 116275(k)", 35),
    73: ("Potential NTNCWS (Hospital / Medical)", "HSC § 116275(k)", 32),
    51: ("Potential NTNCWS (Industrial Park)", "HSC § 116275(k)", 24),
    53: ("Potential NTNCWS (Light Industrial Workplace)", "HSC § 116275(k)", 20),
    54: ("Potential NTNCWS (Heavy Industrial Workplace)", "HSC § 116275(k)", 22),
    71: ("Potential TNCWS (Church / Religious)", "HSC § 116275(o)", 28),
    40: ("Potential TNCWS (Boat Harbor / Marina)", "HSC § 116275(o)", 30),
    47: ("Potential TNCWS (Restaurant)", "HSC § 116275(o)", 26),
    46: ("Potential TNCWS (Drive-In Restaurant)", "HSC § 116275(o)", 24),
    37: ("Potential TNCWS (Community / Rec Facility)", "HSC § 116275(o)", 24),
    38: ("Potential TNCWS (Golf Course)", "HSC § 116275(o)", 24),
}


def dist_meters(p1: Point, p2: Point) -> float:
    dx = (p1.x - p2.x) * M_PER_DEG_LON
    dy = (p1.y - p2.y) * M_PER_DEG_LAT
    return math.hypot(dx, dy)


def geom_dist_meters(g1, g2) -> float:
    """Approximate Euclidean distance in meters between two WGS84 geometries."""
    # Convert deg distance using mean scale (~99km/deg) for quick ranking, refined via nearest_points
    from shapely.ops import nearest_points
    pt1, pt2 = nearest_points(g1, g2)
    return dist_meters(pt1, pt2)


def fetch_paginated_geojson(url: str, params: dict, page_size: int = 1000) -> list:
    all_features = []
    offset = 0
    while True:
        p = {
            "f": "geojson",
            "outSR": "4326",
            "resultOffset": offset,
            "resultRecordCount": page_size,
            **params,
        }
        r = SESSION.get(url, params=p, timeout=60)
        r.raise_for_status()
        data = r.json()
        feats = data.get("features", [])
        if not feats:
            break
        all_features.extend(feats)
        if len(feats) < page_size:
            break
        offset += page_size
    return all_features


def build_registry_reconciliation(sabl_feats, safer_feats, sdwis_records, ssws_feats):
    """Reconcile SDWIS vs SABL vs SAFER for the Regulator Registry Audit tab."""
    sabl_by_id = {}
    for f in sabl_feats:
        p = f["properties"]
        pid = (p.get("SABL_PWSID") or p.get("WATER_SYSTEM_NUMBER") or "").strip()
        if pid:
            sabl_by_id[pid] = p

    safer_by_id = {}
    for f in safer_feats:
        p = f["properties"]
        pid = (p.get("water_system_number") or "").strip()
        if pid:
            safer_by_id[pid] = p

    missing_sabl = []
    reconciled_systems = []
    for rec in sdwis_records:
        pid = (rec.get("Water System No") or "").strip()
        has_sabl = pid in sabl_by_id
        safer_info = safer_by_id.get(pid, {})
        item = {
            "pwsid": pid,
            "name": (rec.get("Water System Name") or "").strip(),
            "federal_type": (rec.get("Federal Water System Type") or "").strip(),
            "state_type": (rec.get("State Water System Type") or "").strip(),
            "regulating_agency": (rec.get("Regulating Agency") or "").strip(),
            "city": (rec.get("CITY") or "").strip(),
            "primary_source": (rec.get("Primary Water Source Type") or "").strip(),
            "population": int(float(rec.get("Total Population") or 0)),
            "connections": int(float(rec.get("Total Number of Service Connections") or 0)),
            "sanitary_survey_date": (rec.get("Date of Sanitary Survey visit (SNSV Visit Date)") or "").strip(),
            "has_sabl_polygon": has_sabl,
            "sabl_verified_status": (sabl_by_id.get(pid, {}).get("VERIFIED_STATUS") or "Missing") if has_sabl else "Missing",
            "safer_status": safer_info.get("safer_or_aquifer_status") or "Not Listed",
            "safer_geom_source": safer_info.get("geometry_source") or "None",
            "lat": safer_info.get("latitude"),
            "lon": safer_info.get("longitude"),
            "cross_county": pid in {"CA0110005", "CA0110009"},
        }
        reconciled_systems.append(item)
        if not has_sabl:
            missing_sabl.append(item)

    return reconciled_systems, missing_sabl


def main():
    print("[1/6] Loading Step 1 authoritative SWRCB & Census layers...")
    cc_geom = shape(json.load(open(RAW_DIR / "contra_costa_county.geojson"))["features"][0]["geometry"])
    sabl_feats = json.load(open(RAW_DIR / "swrcb_sabl_cc.geojson"))["features"]
    safer_feats = json.load(open(RAW_DIR / "swrcb_safer_cc.geojson"))["features"]
    ssws_feats = json.load(open(RAW_DIR / "swrcb_ssws_cc.geojson"))["features"]
    plss_feats = json.load(open(RAW_DIR / "swrcb_plss_dw_risk_cc.geojson"))["features"]
    places_feats = json.load(open(RAW_DIR / "contra_costa_places.geojson"))["features"]
    sdwis_records = json.load(open(RAW_DIR / "swrcb_dww_sdwis_cc.json"))["records"]

    reconciled_systems, missing_sabl = build_registry_reconciliation(
        sabl_feats, safer_feats, sdwis_records, ssws_feats
    )
    print(f"  Reconciled {len(reconciled_systems)} active SDWIS systems; {len(missing_sabl)} missing SABL polygons")

    # Build unified coverage mask
    print("[2/6] Building unified Registered Water Service Coverage Mask...")
    sabl_geoms = []
    sabl_meta = []
    for f in sabl_feats:
        g = shape(f["geometry"])
        if not g.is_valid:
            g = g.buffer(0)
        sabl_geoms.append(g)
        sabl_meta.append(f["properties"])

    safer_extra_geoms = []
    for f in safer_feats:
        p = f["properties"]
        if (p.get("geometry_source") or "") != "SABL":
            g = shape(f["geometry"])
            if not g.is_valid:
                g = g.buffer(0)
            # Buffer point-derived SAFER circles slightly (~150 m) so registered non-community sites aren't re-flagged
            safer_extra_geoms.append(g.buffer(0.0012))

    ssws_buffers = []
    ssws_points = []
    for f in ssws_feats:
        g = shape(f["geometry"])
        ssws_points.append((g, f["properties"]))
        ssws_buffers.append(g.buffer(0.0014))  # ~130 m buffer around known SSWS

    sabl_union = unary_union(sabl_geoms)
    full_registered_mask = unary_union(sabl_geoms + safer_extra_geoms + ssws_buffers)
    # Slightly buffered mask (~45 m) for eliminating edge digitization slivers
    sliver_mask = full_registered_mask.buffer(0.00045)

    # Spatial index for PLSS risk sections & Places
    plss_geoms = [shape(f["geometry"]) for f in plss_feats]
    plss_tree = STRtree(plss_geoms)
    place_entries = [(shape(f["geometry"]), f["properties"]["BASENAME"], f["properties"]["place_type"]) for f in places_feats]

    def get_nearest_place(pt: Point) -> str:
        for pg, name, ptype in place_entries:
            if pg.contains(pt):
                return f"{name}" + (" (CDP)" if ptype == "CDP" else "")
        best_name, best_d = "Unincorporated Contra Costa", 1e9
        for pg, name, _ in place_entries:
            d = geom_dist_meters(pt, pg)
            if d < best_d:
                best_d = d
                best_name = f"Near {name}"
        return best_name

    def get_plss_risk(geom) -> dict:
        idxs = plss_tree.query(geom)
        best = None
        for idx in idxs:
            if plss_geoms[idx].intersects(geom):
                p = plss_feats[idx]["properties"]
                if best is None or (p.get("dwr_dm_") or 0) > (best.get("dwr_dm_") or 0):
                    best = p
        if not best:
            return {"mtrs": None, "domestic_wells": 0, "combined_risk": "Not Assessed", "wq_risk": None, "ws_risk": None, "se_risk": None}
        return {
            "mtrs": best.get("mtrs"),
            "domestic_wells": int(best.get("dwr_dm_") or 0),
            "combined_risk": best.get("crbin") or "Not Assessed",
            "wq_risk": best.get("wq_2023"),
            "ws_risk": best.get("ws_risk"),
            "se_risk": best.get("se_risk"),
        }

    def get_nearest_pws(geom) -> tuple:
        best_d = 1e9
        best_p = None
        for g, p in zip(sabl_geoms, sabl_meta):
            # Prefer Community Water Systems for consolidation distance
            if (p.get("FEDERAL_CLASSIFICATION") or "").upper() != "COMMUNITY":
                continue
            d = geom_dist_meters(geom, g)
            if d < best_d:
                best_d = d
                best_p = p
        return (round(best_d / 1000.0, 2), best_p.get("WATER_SYSTEM_NAME"), best_p.get("SABL_PWSID")) if best_p else (None, None, None)

    # -------------------------------------------------------------------------
    # TRACK A: High-Signal Contra Costa Assessor Parcels Outside Registered Mask
    # -------------------------------------------------------------------------
    print("[3/6] Track A: Querying Contra Costa Assessor Parcels for high-signal facilities outside SABL...")
    use_code_list = ",".join(str(c) for c in HIGH_SIGNAL_USE_CODES.keys())
    assessor_url = "https://gis.cccounty.us/arcgis/rest/services/CCMAP/Assessment_Parcels_ArcPro/MapServer/0/query"
    raw_parcels = fetch_paginated_geojson(
        assessor_url,
        {
            "where": f"USE_CODE IN ({use_code_list}) AND (IMP_VAL > 0 OR BLDG_SQFT > 0)",
            "outFields": "APN,parcel_dashes,USE_CODE,Description,full_address_display,s_city,S_ZIP,ACREAGE,BLDG_SQFT,IMP_VAL,YR_BUILT,assr_url",
        },
        page_size=1000,
    )
    print(f"  Fetched {len(raw_parcels)} improved high-signal parcels countywide")

    unserved_parcels = []
    for feat in raw_parcels:
        if not feat.get("geometry"):
            continue
        g = shape(feat["geometry"])
        if not g.is_valid:
            g = g.buffer(0)
        if not g.intersects(cc_geom):
            continue
        pt = g.representative_point()
        # Must lie outside the full registered mask (including SAFER point-only systems & SSWS buffers)
        if not sliver_mask.contains(pt):
            inter_ratio = g.intersection(full_registered_mask).area / max(g.area, 1e-12)
            if inter_ratio < 0.20:
                unserved_parcels.append((g, feat["properties"]))

    print(f"  Found {len(unserved_parcels)} high-signal improved parcels OUTSIDE registered SABL/SAFER/SSWS coverage!")

    # Group unserved parcels within 150 m into facility candidate sites
    parcel_clusters = []
    if unserved_parcels:
        bufs = [g.buffer(0.0014) for g, _ in unserved_parcels]
        merged = unary_union(bufs)
        parts = [merged] if merged.geom_type == "Polygon" else list(merged.geoms)
        for part in parts:
            members = [(g, p) for g, p in unserved_parcels if part.intersects(g)]
            if not members:
                continue
            union_g = unary_union([g for g, _ in members])
            # Pick primary (highest-scoring) parcel use code
            members.sort(
                key=lambda x: (
                    HIGH_SIGNAL_USE_CODES.get(int(x[1].get("USE_CODE") or 0), ("", "", 0))[2],
                    x[1].get("BLDG_SQFT") or 0,
                ),
                reverse=True,
            )
            top_p = members[0][1]
            uc = int(top_p.get("USE_CODE") or 0)
            cat_label, statute, base_pts = HIGH_SIGNAL_USE_CODES.get(uc, ("Unserved Facility", "HSC § 116275", 20))
            total_sqft = sum(int(m[1].get("BLDG_SQFT") or 0) for m in members)
            total_acres = round(sum(float(m[1].get("ACREAGE") or 0) for m in members), 2)
            addresses = [m[1].get("full_address_display") for m in members if m[1].get("full_address_display")]
            apns = [m[1].get("parcel_dashes") or m[1].get("APN") for m in members]
            descs = sorted({m[1].get("Description") for m in members if m[1].get("Description")})
            centroid = union_g.representative_point()

            parcel_clusters.append({
                "source_track": "Assessor Facility",
                "geometry": union_g,
                "centroid": centroid,
                "use_code": uc,
                "use_descriptions": descs,
                "category": cat_label,
                "statute": statute,
                "base_pts": base_pts,
                "parcel_count": len(members),
                "total_bldg_sqft": total_sqft,
                "total_acres": total_acres,
                "sample_addresses": addresses[:4],
                "apns": apns[:6],
                "city": top_p.get("s_city") or "",
                "assr_url": top_p.get("assr_url") or "",
            })
    print(f"  Grouped into {len(parcel_clusters)} distinct unserved facility sites (Track A)")

    # -------------------------------------------------------------------------
    # TRACK B: Populated 2020 Census Blocks Outside Registered Coverage
    # -------------------------------------------------------------------------
    print("[4/6] Track B: Fetching all populated 2020 Census Blocks in Contra Costa (TIGERweb)...")
    blocks_cache = RAW_DIR / "census_blocks_pop_cc.geojson"
    if blocks_cache.exists():
        raw_blocks = json.load(open(blocks_cache))["features"]
        print(f"  Loaded {len(raw_blocks)} populated blocks from cache")
    else:
        raw_blocks = fetch_paginated_geojson(
            "https://tigerweb.geo.census.gov/arcgis/rest/services/TIGERweb/Tracts_Blocks/MapServer/2/query",
            {
                "where": "STATE='06' AND COUNTY='013' AND (POP100 > 0 OR HU100 > 0)",
                "outFields": "GEOID,POP100,HU100,AREALAND,AREAWATER",
            },
            page_size=1000,
        )
        with open(blocks_cache, "w", encoding="utf-8") as f:
            json.dump({"type": "FeatureCollection", "features": raw_blocks}, f)
        print(f"  Fetched & cached {len(raw_blocks)} populated 2020 Census Blocks")

    uncovered_blocks = []
    total_cc_pop = 0
    total_cc_hu = 0
    for feat in raw_blocks:
        p = feat["properties"]
        pop = int(p.get("POP100") or 0)
        hu = int(p.get("HU100") or 0)
        total_cc_pop += pop
        total_cc_hu += hu
        if not feat.get("geometry"):
            continue
        g = shape(feat["geometry"])
        if not g.is_valid:
            g = g.buffer(0)
        # Fast reject: if completely inside SABL/registered mask
        if full_registered_mask.contains(g):
            continue
        inter_area = g.intersection(full_registered_mask).area
        uncov_frac = 1.0 - (inter_area / max(g.area, 1e-12))
        if uncov_frac >= 0.65:
            pt = g.representative_point()
            if not sliver_mask.contains(pt):
                uncovered_blocks.append((g, {**p, "uncov_frac": round(uncov_frac, 2)}))

    uncov_pop_total = sum(int(p.get("POP100") or 0) for _, p in uncovered_blocks)
    uncov_hu_total = sum(int(p.get("HU100") or 0) for _, p in uncovered_blocks)
    print(f"  Contra Costa total 2020 pop={total_cc_pop:,}, HU={total_cc_hu:,}")
    print(f"  Uncovered blocks outside SABL/SAFER/SSWS: {len(uncovered_blocks)} blocks (pop={uncov_pop_total:,}, HU={uncov_hu_total:,})")

    # Cluster compact uncovered blocks (<= 80 acres each, within ~80 m) into precise residential clusters.
    # Large dispersed rural acreage blocks (> 80 acres) are summarized separately rather than fused into
    # county-spanning mega-blobs, and high-signal facilities inside them are captured pinpointedly by Track A.
    compact_blocks = [(g, p) for g, p in uncovered_blocks if (float(p.get("AREALAND") or 0) / 4046.856) <= 80.0]
    dispersed_rural_blocks = [(g, p) for g, p in uncovered_blocks if (float(p.get("AREALAND") or 0) / 4046.856) > 80.0]
    print(f"  Split uncovered blocks: {len(compact_blocks)} compact (<=80 ac) vs {len(dispersed_rural_blocks)} dispersed rural (>80 ac)")

    block_clusters = []
    if compact_blocks:
        bufs = [g.buffer(0.0008) for g, _ in compact_blocks]  # ~80 m
        merged = unary_union(bufs)
        parts = [merged] if merged.geom_type == "Polygon" else list(merged.geoms)
        for part in parts:
            members = [(g, p) for g, p in compact_blocks if part.intersects(g)]
            if not members:
                continue
            pop = sum(int(m[1].get("POP100") or 0) for m in members)
            hu = sum(int(m[1].get("HU100") or 0) for m in members)
            if hu < 5 and pop < 15:
                continue
            union_g = unary_union([g for g, _ in members])
            land_acres = sum(float(m[1].get("AREALAND") or 0) for m in members) / 4046.856
            if land_acres <= 0:
                land_acres = union_g.area * ACRES_PER_SQDEG
            density_hu_acre = hu / max(land_acres, 0.25)
            block_clusters.append({
                "source_track": "Census Residential Cluster",
                "geometry": union_g,
                "centroid": union_g.representative_point(),
                "pop_2020": pop,
                "hu_2020": hu,
                "block_count": len(members),
                "land_acres": round(land_acres, 1),
                "density_hu_acre": round(density_hu_acre, 2),
            })

    print(f"  Formed {len(block_clusters)} compact unserved residential clusters (>= 5 HU or >= 15 pop)")

    # -------------------------------------------------------------------------
    # COMBINE TRACK A (Pinpoint Facilities) + TRACK B (Compact Residential Clusters)
    # -------------------------------------------------------------------------
    print("[5/6] Scoring Track A pinpoint facilities & Track B compact clusters with PLSS risk & PWS distance...")
    candidates = []

    MAJOR_MUNICIPAL_IDS = {
        "CA0110005",  # EBMUD
        "CA0110009",  # DSRSD
        "CA0710003",  # CCWD
        "CA0710001",  # City of Antioch
        "CA0710004",  # Brentwood
        "CA0710008",  # City of Pittsburg
        "CA0710007",  # Diablo Water District
        "CA0710006",  # City of Martinez
        "CA0710002",  # Golden State Water - Bay Point
        "CA0710009",  # Town of Discovery Bay
    }

    # --- Track A: Every distinct high-signal Assessor facility stays pinpoint-inspectable ---
    for fc in parcel_clusters:
        geom = fc["geometry"]
        pt = fc["centroid"]
        place = get_nearest_place(pt)
        plss = get_plss_risk(geom)
        near_km, near_pws, near_pwsid = get_nearest_pws(geom)

        # Check if touching a major municipal CWS (likely SABL boundary sliver/outdated edge) vs isolated rural site
        is_muni_edge = (near_km is not None and near_km <= 0.05 and near_pwsid in MAJOR_MUNICIPAL_IDS)

        score = fc["base_pts"] + (18 if not is_muni_edge else 4)
        reasons = [
            f"Improved Assessor parcel ({', '.join(fc['use_descriptions'][:2])}) outside all registered SABL/SAFER/SSWS boundaries"
        ]
        if is_muni_edge:
            reasons.append(f"Borders {near_pws} ({near_km} km) — verify whether connected to municipal main (SABL boundary gap) or on private well")
            category = f"Verify Municipal Connection / {fc['category']}"
        else:
            reasons.append(f"Isolated {near_km} km from nearest registered CWS ({near_pws}) — high likelihood of onsite well/private water system")
            category = fc["category"]

        if fc["total_bldg_sqft"] >= 10000:
            score += 14
            reasons.append(f"Large structure footprint ({fc['total_bldg_sqft']:,} sq ft) strongly indicates ≥25 occupants/visitors")
        elif fc["total_bldg_sqft"] >= 2500:
            score += 8
            reasons.append(f"Structure footprint ({fc['total_bldg_sqft']:,} sq ft)")
        if fc["parcel_count"] >= 2:
            score += 6
            reasons.append(f"Multi-parcel complex ({fc['parcel_count']} contiguous high-signal parcels)")
        if plss["combined_risk"] in ("At-risk", "High"):
            score += 14
            reasons.append(f"Located in SWRCB '{plss['combined_risk']}' groundwater risk PLSS section ({plss['domestic_wells']} mapped domestic wells)")
        elif plss["combined_risk"] in ("Potentially At-risk", "Medium"):
            score += 8
            reasons.append(f"Located in SWRCB '{plss['combined_risk']}' groundwater risk PLSS section")

        short_use = fc["use_descriptions"][0].split("(")[0].split(",")[0].strip() if fc["use_descriptions"] else "Facility"
        addr_tag = fc["sample_addresses"][0].split(",")[0].strip() if fc["sample_addresses"] else place
        if not addr_tag or "NO ADDRESS" in addr_tag.upper():
            addr_tag = f"{fc['city'] or place} (APN {fc['apns'][0]})"

        candidates.append({
            "source_track": "Assessor Facility",
            "triage_bucket": "SABL Boundary Gap Check" if is_muni_edge else "Potential Unregistered System",
            "name": f"{short_use} — {addr_tag}",
            "place": place,
            "category": category,
            "statute": fc["statute"],
            "vector_score": min(score, 95),
            "pop_2020": 0,
            "hu_2020": 0,
            "density_hu_acre": 0.0,
            "land_acres": fc["total_acres"],
            "parcel_count": fc["parcel_count"],
            "total_bldg_sqft": fc["total_bldg_sqft"],
            "use_descriptions": fc["use_descriptions"],
            "sample_addresses": fc["sample_addresses"],
            "apns": fc["apns"],
            "assr_url": fc["assr_url"],
            "nearest_pws_km": near_km,
            "nearest_pws_name": near_pws,
            "nearest_pws_id": near_pwsid,
            "plss_risk": plss,
            "reasons": reasons,
            "lat": round(pt.y, 6),
            "lon": round(pt.x, 6),
            "geometry": mapping(geom.simplify(0.00005, preserve_topology=True)),
        })

    # --- Track B: Compact Unserved 2020 Census Residential Clusters ---
    for bc in block_clusters:
        geom = bc["geometry"]
        pt = bc["centroid"]
        pop = bc["pop_2020"]
        hu = bc["hu_2020"]
        dens = bc["density_hu_acre"]
        place = get_nearest_place(pt)
        plss = get_plss_risk(geom)
        near_km, near_pws, near_pwsid = get_nearest_pws(geom)
        is_muni_edge = (near_km is not None and near_km <= 0.05 and near_pwsid in MAJOR_MUNICIPAL_IDS)

        reasons = []
        score = 0
        if is_muni_edge:
            triage_bucket = "SABL Boundary Gap Check"
            category = "Unmapped Subdivision / SABL Boundary Gap"
            statute = "SABL Verification / HSC § 116275(i)"
            score += 24 if (hu >= 15 or pop >= 25) else 14
            reasons.append(f"{hu} HU / {pop} residents ({dens:.2f} HU/acre) directly bordering {near_pws} — check if served by municipal main or unincorporated enclave")
        elif hu >= 15 or pop >= 25:
            triage_bucket = "Potential Unregistered System"
            if dens >= 0.45:
                category = "Potential Unregistered CWS (Dense Residential)"
                statute = "HSC § 116275(i): ≥15 connections or ≥25 residents"
                score += 48
                reasons.append(f"Exceeds PWS threshold ({hu} HU / {pop} residents) at compact density ({dens:.2f} HU/acre), {near_km} km outside nearest CWS")
            else:
                category = "Rural Residential Cluster (Verify Shared vs Domestic Wells)"
                statute = "HSC § 116275(i) / (n): Verify piped distribution"
                score += 34
                reasons.append(f"{hu} HU / {pop} residents outside SABL ({dens:.2f} HU/acre), {near_km} km from {near_pws}")
        else:
            triage_bucket = "Potential Unregistered System"
            category = "Potential Unregistered SSWS (5–14 Connections)"
            statute = "HSC § 116275(n): 5–14 service connections (County LPA)"
            score += 30 if dens >= 0.30 else 20
            reasons.append(f"{hu} HU / {pop} residents in SSWS statutory range ({dens:.2f} HU/acre), {near_km} km from {near_pws}")

        if pop >= 100:
            score += 12
        elif pop >= 50:
            score += 8
        elif pop >= 25:
            score += 4

        if plss["combined_risk"] in ("At-risk", "High"):
            score += 14
            reasons.append(f"SWRCB PLSS groundwater risk is '{plss['combined_risk']}' ({plss['domestic_wells']} mapped domestic wells)")
        elif plss["combined_risk"] in ("Potentially At-risk", "Medium"):
            score += 8
            reasons.append(f"SWRCB PLSS groundwater risk is '{plss['combined_risk']}'")

        candidates.append({
            "source_track": "Census Residential Cluster",
            "triage_bucket": triage_bucket,
            "name": f"{place} ({hu} HU / {pop} pop)",
            "place": place,
            "category": category,
            "statute": statute,
            "vector_score": min(score, 95),
            "pop_2020": pop,
            "hu_2020": hu,
            "density_hu_acre": dens,
            "land_acres": bc["land_acres"],
            "parcel_count": 0,
            "total_bldg_sqft": 0,
            "use_descriptions": [],
            "sample_addresses": [],
            "apns": [],
            "assr_url": "",
            "nearest_pws_km": near_km,
            "nearest_pws_name": near_pws,
            "nearest_pws_id": near_pwsid,
            "plss_risk": plss,
            "reasons": reasons,
            "lat": round(pt.y, 6),
            "lon": round(pt.x, 6),
            "geometry": mapping(geom.simplify(0.00010, preserve_topology=True)),
        })

    # Enrich residential clusters with live Contra Costa Assessor parcels inside them
    candidates.sort(key=lambda c: c["vector_score"], reverse=True)
    for i, c in enumerate(candidates):
        c["candidate_id"] = f"CC-CAND-{i+1:03d}"

    print("[6/6] Enriching residential clusters with live Contra Costa Assessor parcel samples...")
    enriched_cnt = 0
    for c in candidates:
        if c["source_track"] != "Census Residential Cluster":
            continue
        try:
            g = shape(c["geometry"])
            minx, miny, maxx, maxy = g.bounds
            r = SESSION.get(
                assessor_url,
                params={
                    "geometry": f"{minx},{miny},{maxx},{maxy}",
                    "geometryType": "esriGeometryEnvelope",
                    "inSR": "4326",
                    "spatialRel": "esriSpatialRelIntersects",
                    "outFields": "APN,parcel_dashes,USE_CODE,Description,full_address_display,ACREAGE,BLDG_SQFT,assr_url",
                    "returnGeometry": "false",
                    "resultRecordCount": 100,
                    "f": "json",
                },
                timeout=15,
            )
            feats = r.json().get("features", [])
            if feats:
                c["parcel_count"] = len(feats)
                descs = Counter(f["attributes"].get("Description") for f in feats if f["attributes"].get("Description"))
                c["use_descriptions"] = [d for d, _ in descs.most_common(3)]
                c["sample_addresses"] = [f["attributes"]["full_address_display"] for f in feats if f["attributes"].get("full_address_display") and "NO ADDRESS" not in f["attributes"]["full_address_display"].upper()][:4]
                c["apns"] = [f["attributes"].get("parcel_dashes") or f["attributes"].get("APN") for f in feats][:6]
                c["assr_url"] = next((f["attributes"]["assr_url"] for f in feats if f["attributes"].get("assr_url")), "")
                if c["hu_2020"] >= 15 and len(feats) <= 4 and c["triage_bucket"] != "SABL Boundary Gap Check":
                    c["vector_score"] = min(98, c["vector_score"] + 12)
                    c["reasons"].insert(0, f"Shared-parcel indicator: {c['hu_2020']} housing units on ≤{len(feats)} Assessor parcel(s)")
                enriched_cnt += 1
        except Exception as e:
            print(f"  Assessor enrich skipped for {c['candidate_id']}: {e}")
    print(f"  Enriched {enriched_cnt} compact residential clusters with live Assessor parcels")

    # Re-sort after enrichment
    candidates.sort(key=lambda c: (c["triage_bucket"] == "Potential Unregistered System", c["vector_score"]), reverse=True)
    for i, c in enumerate(candidates):
        c["candidate_id"] = f"CC-CAND-{i+1:03d}"

    # Save outputs
    with open(PROC_DIR / "reconciled_registry.json", "w", encoding="utf-8") as f:
        json.dump(
            {
                "summary": {
                    "county": "Contra Costa",
                    "sabl_polygons": len(sabl_feats),
                    "safer_outreach_records": len(safer_feats),
                    "active_sdwis_systems": len(reconciled_systems),
                    "sdwis_missing_sabl": len(missing_sabl),
                    "state_small_water_systems": len(ssws_feats),
                    "plss_sections": len(plss_feats),
                    "census_2020_pop_total": total_cc_pop,
                    "census_2020_hu_total": total_cc_hu,
                    "uncovered_blocks_pop": uncov_pop_total,
                    "uncovered_blocks_hu": uncov_hu_total,
                    "total_candidates": len(candidates),
                },
                "systems": reconciled_systems,
                "missing_sabl": missing_sabl,
            },
            f,
            indent=2,
        )

    with open(PROC_DIR / "candidates_vector.json", "w", encoding="utf-8") as f:
        json.dump(candidates, f, indent=2)

    print(f"\n=== SUMMARY: {len(candidates)} Candidate Sites Detected ===")
    for c in candidates[:20]:
        print(
            f"  {c['candidate_id']} | score={c['vector_score']:2d} | {c['source_track']:25s} | "
            f"{c['name'][:38]:38s} | pop={c['pop_2020']:4d} hu={c['hu_2020']:3d} | "
            f"risk={c['plss_risk']['combined_risk']} | nearPWS={c['nearest_pws_km']}km"
        )


if __name__ == "__main__":
    main()
