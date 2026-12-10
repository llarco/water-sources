#!/usr/bin/env python3
"""
Step 4: Build compact, regulator-ready geospatial data bundle for the
Contra Costa County Water System Registry & Unregistered System Triage App.
"""

import json
from pathlib import Path
from shapely.geometry import shape, mapping

BASE_DIR = Path(__file__).resolve().parent.parent
RAW_DIR = BASE_DIR / "data" / "raw"
PROC_DIR = BASE_DIR / "data" / "processed"
WEB_DATA_DIR = BASE_DIR / "web" / "data"
WEB_DATA_DIR.mkdir(parents=True, exist_ok=True)


def round_coords(obj, decimals=4):
    if isinstance(obj, float):
        return round(obj, decimals)
    if isinstance(obj, list):
        return [round_coords(x, decimals) for x in obj]
    if isinstance(obj, dict):
        return {k: round_coords(v, decimals) for k, v in obj.items()}
    return obj


def simplify_geom(geojson_geom, tol=0.0004, decimals=4):
    g = shape(geojson_geom)
    if not g.is_valid:
        g = g.buffer(0)
    s = g.simplify(tol, preserve_topology=True)
    if s.is_empty:
        s = g
    return round_coords(mapping(s), decimals)


def main():
    county_gj = json.load(open(RAW_DIR / "contra_costa_county.geojson"))
    places_gj = json.load(open(RAW_DIR / "contra_costa_places.geojson"))
    roads_gj = json.load(open(RAW_DIR / "contra_costa_roads.geojson"))
    sabl_gj = json.load(open(RAW_DIR / "swrcb_sabl_cc.geojson"))
    safer_gj = json.load(open(RAW_DIR / "swrcb_safer_cc.geojson"))
    ssws_gj = json.load(open(RAW_DIR / "swrcb_ssws_cc.geojson"))
    plss_gj = json.load(open(RAW_DIR / "swrcb_plss_dw_risk_cc.geojson"))
    registry = json.load(open(PROC_DIR / "reconciled_registry.json"))
    candidates = json.load(open(PROC_DIR / "candidates_scored.json"))
    calibration = json.load(open(PROC_DIR / "naip_calibration.json"))

    # Map SAFER status & SDWIS details by PWSID
    safer_by_id = {}
    for f in safer_gj["features"]:
        p = f["properties"]
        pid = (p.get("water_system_number") or "").strip()
        if pid:
            safer_by_id[pid] = p

    sdwis_by_id = {s["pwsid"]: s for s in registry["systems"]}

    # 1. County outline & bounds
    cc_shape = shape(county_gj["features"][0]["geometry"])
    county_outline = simplify_geom(county_gj["features"][0]["geometry"], tol=0.0008, decimals=4)
    bounds = [round(x, 4) for x in cc_shape.bounds]  # [minx, miny, maxx, maxy]

    # 2. Place labels (cities & major CDPs for geographic orientation)
    place_labels = []
    for f in places_gj["features"]:
        p = f["properties"]
        pop = int(p.get("POP100") or 0)
        name = p.get("BASENAME") or p.get("NAME")
        if not name:
            continue
        # Include all cities plus notable rural/Delta CDPs
        keep_cdps = {"Bethel Island", "Byron", "Knightsen", "Discovery Bay", "Crockett", "Rodeo", "Alamo", "Bay Point", "Diablo", "Port Costa", "Camino Tassajara", "Reliez Valley"}
        if p.get("place_type") == "City" or name in keep_cdps or pop >= 8000:
            pt = shape(f["geometry"]).representative_point()
            place_labels.append({
                "name": name,
                "type": p.get("place_type"),
                "pop": pop,
                "lat": round(pt.y, 4),
                "lon": round(pt.x, 4),
            })

    # 3. Simplified highways
    highways = []
    for f in roads_gj["features"]:
        if not f.get("geometry"):
            continue
        highways.append({
            "name": f["properties"].get("BASENAME") or f["properties"].get("NAME") or "",
            "geometry": simplify_geom(f["geometry"], tol=0.0012, decimals=4),
        })

    # 4. SABL Registered Systems
    sabl_systems = []
    for f in sabl_gj["features"]:
        p = f["properties"]
        pid = (p.get("SABL_PWSID") or p.get("WATER_SYSTEM_NUMBER") or "").strip()
        safer_info = safer_by_id.get(pid, {})
        sdwis_info = sdwis_by_id.get(pid, {})
        g = shape(f["geometry"])
        pt = g.representative_point()
        tol = 0.0007 if (p.get("area_in_cc_sqkm") or 0) > 10 else 0.00015
        sabl_systems.append({
            "pwsid": pid,
            "name": p.get("WATER_SYSTEM_NAME") or pid,
            "federal_type": p.get("FEDERAL_CLASSIFICATION") or sdwis_info.get("federal_type") or "UNKNOWN",
            "state_type": p.get("STATE_CLASSIFICATION") or "",
            "regulating_agency": p.get("REGULATING_AGENCY") or sdwis_info.get("regulating_agency") or "",
            "population": int(p.get("POPULATION") or sdwis_info.get("population") or 0),
            "connections": int(p.get("SERVICE_CONNECTIONS") or sdwis_info.get("connections") or 0),
            "verified_status": p.get("VERIFIED_STATUS") or "Unknown",
            "safer_status": safer_info.get("safer_or_aquifer_status") or "Not Listed",
            "primary_source": safer_info.get("primary_water_source") or sdwis_info.get("primary_source") or "",
            "sanitary_survey_date": sdwis_info.get("sanitary_survey_date") or "",
            "city": p.get("ADDRESS_CITY_NAME") or sdwis_info.get("city") or "",
            "county": p.get("COUNTY") or "",
            "cross_county": bool(p.get("cross_county")),
            "area_sqkm": p.get("area_in_cc_sqkm") or 0,
            "lat": round(pt.y, 5),
            "lon": round(pt.x, 5),
            "geometry": simplify_geom(f["geometry"], tol=tol, decimals=4),
        })

    # Sort SABL so largest municipal polygons render first (underneath smaller ones)
    sabl_systems.sort(key=lambda s: s["area_sqkm"], reverse=True)

    # 5. State Small Water Systems (SSWS)
    ssws_list = []
    for f in ssws_gj["features"]:
        p = f["properties"]
        g = shape(f["geometry"])
        ssws_list.append({
            "pwsid": p.get("pwsid") or "",
            "name": p.get("system_nam") or "Unnamed SSWS",
            "connections": int(p.get("connection") or 0),
            "population": int(p.get("population") or 0),
            "city": p.get("admin_city") or "",
            "address": p.get("physical") or "",
            "risk": p.get("crbin") or "Not Assessed",
            "wq_risk": p.get("wq_2023"),
            "ws_risk": p.get("ws_risk"),
            "lat": round(g.y, 5),
            "lon": round(g.x, 5),
        })

    # 6. PLSS Domestic Well Groundwater Risk Sections (only sections with wells or risk)
    plss_sections = []
    for f in plss_gj["features"]:
        p = f["properties"]
        crbin = p.get("crbin") or ""
        wells = int(p.get("dwr_dm_") or 0)
        if crbin in ("At-risk", "Potentially At-risk") or wells > 0:
            plss_sections.append({
                "mtrs": p.get("mtrs") or "",
                "wells": wells,
                "risk": crbin or "Not At-risk",
                "wq": p.get("wq_2023"),
                "ws": p.get("ws_risk"),
                "geometry": simplify_geom(f["geometry"], tol=0.0005, decimals=4),
            })

    # 7. Compact candidates (round coords)
    clean_candidates = []
    for c in candidates:
        cc = dict(c)
        cc["geometry"] = simplify_geom(c["geometry"], tol=0.00012, decimals=4)
        clean_candidates.append(cc)

    bundle = {
        "generated_for": "Contra Costa County, CA — SWRCB DDW District 04 & LPA07 Regulator Pilot",
        "bounds": bounds,
        "summary": {
            **registry["summary"],
            "high_priority_candidates": sum(1 for c in clean_candidates if c["priority_tier"] == "High"),
            "medium_priority_candidates": sum(1 for c in clean_candidates if c["priority_tier"] == "Medium"),
            "low_priority_candidates": sum(1 for c in clean_candidates if c["priority_tier"] == "Low"),
            "unregistered_bucket": sum(1 for c in clean_candidates if c.get("triage_bucket") == "Potential Unregistered System"),
            "boundary_gap_bucket": sum(1 for c in clean_candidates if c.get("triage_bucket") == "SABL Boundary Gap Check"),
            "failing_pws_count": sum(1 for s in sabl_systems if s["safer_status"] == "Failing"),
            "at_risk_pws_count": sum(1 for s in sabl_systems if s["safer_status"] == "At-Risk"),
        },
        "county_outline": county_outline,
        "place_labels": place_labels,
        "highways": highways,
        "sabl_systems": sabl_systems,
        "ssws_systems": ssws_list,
        "missing_sabl": registry["missing_sabl"],
        "plss_sections": plss_sections,
        "candidates": clean_candidates,
        "naip_calibration": calibration,
    }

    out_path = WEB_DATA_DIR / "contra_costa_bundle.json"
    with open(out_path, "w", encoding="utf-8") as f:
        json.dump(bundle, f, separators=(",", ":"))
    print(f"Saved {out_path} ({out_path.stat().st_size / 1024:.1f} KB)")
    print("Bundle summary:", json.dumps(bundle["summary"], indent=2))


if __name__ == "__main__":
    main()
