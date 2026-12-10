#!/usr/bin/env python3
"""
Step 1: Fetch authoritative public water system & geographic context datasets
for Contra Costa County, California.

Sources:
  - US Census TIGERweb: Contra Costa County boundary, Cities/CDPs, Major Roads, Hydrography
  - SWRCB SABL (System Area Boundary Layer): spatial intersect (captures cross-county
    providers like EBMUD and DSRSD, not just COUNTY='CONTRA COSTA')
  - SWRCB SAFER Water System Outreach Tool (Layer 24): SAFER status & point/poly geometries
  - SWRCB Combined Risk (Layers 0 & 1): State Small Water Systems (SSWS) & Domestic Well PLSS Risk
  - SWRCB Drinking Water Watch (SDWIS) CSV via data.ca.gov: full active PWS registry
"""

import csv
import io
import json
from pathlib import Path
import requests
from shapely.geometry import shape, mapping
from shapely.ops import unary_union

BASE_DIR = Path(__file__).resolve().parent.parent
RAW_DIR = BASE_DIR / "data" / "raw"
RAW_DIR.mkdir(parents=True, exist_ok=True)

SESSION = requests.Session()
SESSION.headers.update({"User-Agent": "ContraCostaWaterWatch/1.0 (Regulator Pilot)"})


def fetch_arcgis_geojson(url: str, params: dict, paginate: bool = False) -> dict:
    """Query an ArcGIS REST endpoint and return a GeoJSON FeatureCollection."""
    base_params = {"f": "geojson", "outSR": "4326", **params}
    if not paginate:
        r = SESSION.get(url, params=base_params, timeout=60)
        r.raise_for_status()
        return r.json()

    all_features = []
    offset = 0
    page_size = 1000
    while True:
        p = {**base_params, "resultOffset": offset, "resultRecordCount": page_size}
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
    return {"type": "FeatureCollection", "features": all_features}


def save_json(path: Path, obj: dict):
    with open(path, "w", encoding="utf-8") as f:
        json.dump(obj, f)
    print(f"  Saved {path.name} ({path.stat().st_size / 1024:.1f} KB)")


def main():
    print("[1/7] Fetching Contra Costa County boundary (Census TIGERweb)...")
    county_gj = fetch_arcgis_geojson(
        "https://tigerweb.geo.census.gov/arcgis/rest/services/TIGERweb/State_County/MapServer/1/query",
        {"where": "STATE='06' AND COUNTY='013'", "outFields": "NAME,GEOID,AREALAND,AREAWATER"},
    )
    save_json(RAW_DIR / "contra_costa_county.geojson", county_gj)
    cc_geom = shape(county_gj["features"][0]["geometry"])
    minx, miny, maxx, maxy = cc_geom.bounds
    bbox_str = f"{minx},{miny},{maxx},{maxy}"
    print(f"  County bbox: {bbox_str}")

    print("[2/7] Fetching Cities & Census Designated Places (TIGERweb Census 2020)...")
    places_feats = []
    for layer_id, ptype in [(25, "City"), (26, "CDP")]:
        gj = fetch_arcgis_geojson(
            f"https://tigerweb.geo.census.gov/arcgis/rest/services/TIGERweb/Places_CouSub_ConCity_SubMCD/MapServer/{layer_id}/query",
            {
                "where": "STATE='06'",
                "geometry": bbox_str,
                "geometryType": "esriGeometryEnvelope",
                "inSR": "4326",
                "spatialRel": "esriSpatialRelIntersects",
                "outFields": "NAME,BASENAME,POP100,HU100,CENTLAT,CENTLON",
            },
        )
        for feat in gj.get("features", []):
            if not feat.get("geometry"):
                continue
            g = shape(feat["geometry"])
            if g.intersects(cc_geom) and g.intersection(cc_geom).area > 1e-5:
                feat["properties"]["place_type"] = ptype
                places_feats.append(feat)
    save_json(RAW_DIR / "contra_costa_places.geojson", {"type": "FeatureCollection", "features": places_feats})
    print(f"  Found {len(places_feats)} cities & CDPs in Contra Costa")

    print("[3/7] Fetching Primary & Secondary Highways (TIGERweb)...")
    roads_feats = []
    for lid in [2, 3]:
        gj = fetch_arcgis_geojson(
            f"https://tigerweb.geo.census.gov/arcgis/rest/services/TIGERweb/Transportation/MapServer/{lid}/query",
            {
                "geometry": bbox_str,
                "geometryType": "esriGeometryEnvelope",
                "inSR": "4326",
                "spatialRel": "esriSpatialRelIntersects",
                "outFields": "NAME,BASENAME,RTTYP",
            },
            paginate=True,
        )
        for feat in gj.get("features", []):
            if not feat.get("geometry"):
                continue
            g = shape(feat["geometry"])
            if g.intersects(cc_geom):
                clipped = g.intersection(cc_geom.buffer(0.01))
                if not clipped.is_empty:
                    feat["geometry"] = mapping(clipped)
                    roads_feats.append(feat)
    save_json(RAW_DIR / "contra_costa_roads.geojson", {"type": "FeatureCollection", "features": roads_feats})
    print(f"  Found {len(roads_feats)} highway segments")

    print("[4/7] Fetching SWRCB SABL polygons (spatial intersect to include EBMUD & DSRSD)...")
    sabl_raw = fetch_arcgis_geojson(
        "https://gispublic.waterboards.ca.gov/portalserver/rest/services/Drinking_Water/California_Drinking_Water_System_Area_Boundaries/FeatureServer/0/query",
        {
            "geometry": bbox_str,
            "geometryType": "esriGeometryEnvelope",
            "inSR": "4326",
            "spatialRel": "esriSpatialRelIntersects",
            "outFields": (
                "SABL_PWSID,WATER_SYSTEM_NUMBER,WATER_SYSTEM_NAME,BOUNDARY_TYPE,"
                "ACTIVITY_STATUS_CD,OWNER_TYPE_CODE,COUNTY,POPULATION,SERVICE_CONNECTIONS,"
                "REGULATING_AGENCY,FEDERAL_CLASSIFICATION,STATE_CLASSIFICATION,"
                "ADDR_LINE_ONE_TXT,ADDRESS_CITY_NAME,ADDRESS_ZIP_CODE,VERIFIED_STATUS"
            ),
        },
        paginate=True,
    )
    sabl_filtered = []
    for feat in sabl_raw.get("features", []):
        if not feat.get("geometry"):
            continue
        g = shape(feat["geometry"])
        if not g.is_valid:
            g = g.buffer(0)
        if g.intersects(cc_geom):
            inter = g.intersection(cc_geom)
            if inter.area > 1e-7:
                # Clip large cross-county polygons (like EBMUD/DSRSD) to Contra Costa + slight buffer for clean rendering
                # while keeping metadata intact
                props = feat["properties"]
                props["cross_county"] = "CONTRA COSTA" not in (props.get("COUNTY") or "").upper()
                props["area_in_cc_sqkm"] = round(inter.area * (111.0 * 88.0), 3)
                feat["geometry"] = mapping(inter)
                sabl_filtered.append(feat)
    save_json(RAW_DIR / "swrcb_sabl_cc.geojson", {"type": "FeatureCollection", "features": sabl_filtered})
    print(f"  Kept {len(sabl_filtered)} SABL polygons intersecting Contra Costa")

    print("[5/7] Fetching SWRCB SAFER Water System Outreach Tool (Layer 24)...")
    safer_raw = fetch_arcgis_geojson(
        "https://gispublic.waterboards.ca.gov/portalserver/rest/services/Hosted/CA_Drinking_Water_Systems_for_SAFER_Water_System_Outreach_Tool/FeatureServer/24/query",
        {
            "geometry": bbox_str,
            "geometryType": "esriGeometryEnvelope",
            "inSR": "4326",
            "spatialRel": "esriSpatialRelIntersects",
            "outFields": (
                "water_system_number,safer_system_type,water_system_name,pws_state_type,"
                "pws_federal_type,regulating_agency,service_area_type,population,"
                "service_connections,county,safer_or_aquifer_status,owner_type,"
                "latitude,longitude,ac_address,ac_city,ac_phone,primary_water_source,"
                "status,geometry_source"
            ),
        },
        paginate=True,
    )
    safer_filtered = []
    for feat in safer_raw.get("features", []):
        if not feat.get("geometry"):
            continue
        g = shape(feat["geometry"])
        if not g.is_valid:
            g = g.buffer(0)
        if g.intersects(cc_geom):
            inter = g.intersection(cc_geom)
            if inter.area > 1e-8 or "CONTRA COSTA" in (feat["properties"].get("county") or "").upper():
                feat["geometry"] = mapping(inter if not inter.is_empty else g)
                safer_filtered.append(feat)
    save_json(RAW_DIR / "swrcb_safer_cc.geojson", {"type": "FeatureCollection", "features": safer_filtered})
    print(f"  Kept {len(safer_filtered)} SAFER Outreach systems in Contra Costa")

    print("[6/7] Fetching SWRCB State Small Water Systems (SSWS) & Domestic Well PLSS Risk...")
    ssws_gj = fetch_arcgis_geojson(
        "https://gispublic.waterboards.ca.gov/portalserver/rest/services/Hosted/Combined_Risk_Domestic_Wells_and_State_Small_Water_Systems/FeatureServer/0/query",
        {
            "where": "UPPER(county) LIKE '%CONTRA COSTA%'",
            "outFields": (
                "pwsid,system_nam,county,connection,owner_type,population,physical,"
                "admin_city,admin_zip,latitude,longitude,confidence,mtrs,"
                "crbin,wq_2023,ws_risk,se_risk,crb"
            ),
        },
    )
    save_json(RAW_DIR / "swrcb_ssws_cc.geojson", ssws_gj)
    print(f"  Found {len(ssws_gj.get('features', []))} State Small Water Systems")

    plss_raw = fetch_arcgis_geojson(
        "https://gispublic.waterboards.ca.gov/portalserver/rest/services/Hosted/Combined_Risk_Domestic_Wells_and_State_Small_Water_Systems/FeatureServer/1/query",
        {
            "geometry": bbox_str,
            "geometryType": "esriGeometryEnvelope",
            "inSR": "4326",
            "spatialRel": "esriSpatialRelIntersects",
            "outFields": "mtrs,dwr_dm_,crbin,wq_2023,ws_risk,se_risk,crb,sl1,sl2,t_s_nsm",
        },
        paginate=True,
    )
    plss_filtered = []
    for feat in plss_raw.get("features", []):
        if not feat.get("geometry"):
            continue
        g = shape(feat["geometry"])
        if g.intersects(cc_geom) and g.intersection(cc_geom).area > 1e-6:
            plss_filtered.append(feat)
    save_json(RAW_DIR / "swrcb_plss_dw_risk_cc.geojson", {"type": "FeatureCollection", "features": plss_filtered})
    print(f"  Found {len(plss_filtered)} PLSS Domestic Well Risk sections in Contra Costa")

    print("[7/7] Fetching SWRCB Drinking Water Watch (SDWIS) official CSV & filtering to Contra Costa...")
    dww_url = (
        "https://data.ca.gov/dataset/d6d3beac-6735-4127-9324-4e70f61698d9/"
        "resource/5af27515-f0da-4cc9-92c5-0cd8eeee6843/download/"
        "drinking-water-watch-public-water-system-facilities2.csv"
    )
    r = SESSION.get(dww_url, timeout=60)
    r.raise_for_status()
    text = r.content.decode("utf-8-sig", errors="replace")
    reader = csv.DictReader(io.StringIO(text))
    cc_rows = []
    cross_ids = {"CA0110005", "CA0110009"}  # EBMUD, DSRSD
    for row in reader:
        cnty = (row.get("Principal County Served") or "").strip().upper()
        wsid = (row.get("Water System No") or "").strip()
        if "CONTRA COSTA" in cnty or wsid in cross_ids:
            cc_rows.append(row)
    save_json(RAW_DIR / "swrcb_dww_sdwis_cc.json", {"count": len(cc_rows), "records": cc_rows})
    active_cc = [x for x in cc_rows if (x.get("Water System Status CODE") or "").strip() == "A"]
    print(f"  SDWIS Contra Costa (+EBMUD/DSRSD): {len(cc_rows)} total rows, {len(active_cc)} active systems")


if __name__ == "__main__":
    main()
