# Migration Handoff — California / Contra Costa Water System Registry & Unregistered System Triage

> Migrated from Antigravity remote session into `llarco/water-sources` (`experimental/contra-costa-water-watch/`) for local Antigravity CLI session `7cda7303-eb3d-4665-8fa6-74715fee0bc2`. Zero existing production files were modified.

## 0. Integration Notes for `llarco/water-sources`
This repository already ingests SWRCB SABL, DWW/SDWIS, SAFER, and renders them with **Go + PostGIS + React 19 + MapLibre GL JS**. What this experimental pilot adds on top:
- **New Public Data Sources & Queries (verified live):**
  - SWRCB **State Small Water Systems (SSWS)** + **PLSS Domestic Well Risk** (`Combined_Risk_Domestic_Wells_and_State_Small_Water_Systems/FeatureServer/{0,1}`)
  - SWRCB **SAFER Outreach Tool Layer 24** (`geometry_source` distinguishes SABL polygons vs point-only SDWIS systems!)
  - **Contra Costa Assessor Parcels** (`CCMAP/Assessment_Parcels_ArcPro/MapServer/0`) with statutory `USE_CODE`s (mobile home parks, apartments, schools, churches, boat harbors/marinas, industrial workplaces, care facilities)
  - **US Census TIGERweb 2020 Populated Blocks** (`POP100`, `HU100`, `AREALAND`) for spatial subtraction against registered SABL+SAFER+SSWS coverage
  - **USGS 0.3 m NAIP Aerial Imagery** (`USGSNAIPImagery/ImageServer/exportImage`) + CV tank/roof scoring
- **Direct PostGIS Port Path:** The spatial subtraction in `pipeline/02_detect_candidates.py` (`ST_Difference` / `ST_Intersects` against SABL + buffered SAFER/SSWS) can be ported straight into `pkg/` PostGIS SQL queries, and `web/data/contra_costa_bundle.json` can be loaded directly into MapLibre GL JS as GeoJSON layers + a Regulator Triage Drawer!
- **Pre-Computed Artifacts Included:** `web/data/contra_costa_bundle.json` (complete Contra Costa pilot with 59 scored candidates & 38 inline 0.3 m NAIP chips) and `data/processed/reconciled_registry.json` (86 active SDWIS systems + 18 missing-SABL audit list).

---

## 1. Project Goal & Target Audience
- **Goal:** Map all formally registered public water systems in California (starting with **Contra Costa County** as pilot), audit registry coverage gaps, and flag potentially unregistered water systems that likely require regulation under California law.
- **Target Audience:** California Drinking Water Regulators (**SWRCB Division of Drinking Water District 04 — San Francisco** and **Contra Costa Environmental Health — Local Primacy Agency LPA07**).
- **Core Architectural Insight (Vector-First Funnel, Satellite-Second):**
  - Do **not** run a raw satellite classifier across the whole state first — small rural systems usually have buried pipes and tree-covered wellheads, while agricultural irrigation tanks/silos cause massive false positives.
  - Instead: **(1)** spatially subtract all registered water service coverage from open vector data (County Assessor high-signal land-use parcels + 2020 Census populated blocks), **(2)** filter & score against CA HSC § 116275 thresholds, and **(3)** pull **0.3 m USGS NAIP** aerial imagery chips on candidate sites for visual confirmation (circular storage tanks/pads, roof density, impervious %, irrigated vegetation ExG).

---

## 2. California Regulatory Thresholds (Health & Safety Code § 116275)
- **Public Water System (PWS — SWRCB DDW / Delegated LPA):** ≥ 15 service connections **or** regularly serves ≥ 25 individuals/day for ≥ 60 days/year:
  - **CWS (Community, § 116275(i)):** ≥ 15 connections or ≥ 25 year-round residents (subdivisions, mobile home parks, mutual water companies).
  - **NTNCWS (Nontransient Noncommunity, § 116275(k)):** ≥ 25 of the *same* people > 6 months/year (schools, daycares, offices, industrial workplaces).
  - **TNCWS (Transient Noncommunity, § 116275(o)):** ≥ 25 visitors/day for ≥ 60 days/year (churches, boat harbors/marinas, restaurants, wineries, campgrounds, resorts).
- **State Small Water System (SSWS, § 116275(n) — County Environmental Health):** 5–14 service connections and < 25 people/day for > 60 days/year.
- **Individual Domestic Wells:** 1–4 connections (outside SWRCB PWS regulation; tracked under SB 552 drought resilience).

---

## 3. Verified Live Public API Endpoints (All Tested & Working)

| Dataset | Endpoint | Key Fields / Query Notes |
|---|---|---|
| **SWRCB SABL** (Service Area Boundaries) | `https://gispublic.waterboards.ca.gov/portalserver/rest/services/Drinking_Water/California_Drinking_Water_System_Area_Boundaries/FeatureServer/0/query` | **CRITICAL:** Query by **spatial intersect** with county geometry, NOT `COUNTY='CONTRA COSTA'`, or you miss cross-county providers (`CA0110005` EBMUD & `CA0110009` DSRSD, whose principal county is Alameda). Fields: `SABL_PWSID`, `WATER_SYSTEM_NAME`, `BOUNDARY_TYPE`, `FEDERAL_CLASSIFICATION`, `POPULATION`, `SERVICE_CONNECTIONS`, `REGULATING_AGENCY`, `VERIFIED_STATUS`. |
| **SWRCB SAFER Outreach Tool (Layer 24)** | `https://gispublic.waterboards.ca.gov/portalserver/rest/services/Hosted/CA_Drinking_Water_Systems_for_SAFER_Water_System_Outreach_Tool/FeatureServer/24/query` | Provides `safer_or_aquifer_status` (`Failing`, `At-Risk`, `Potentially At-Risk`, `Not At-Risk`), `primary_water_source`, and `geometry_source` (`SABL` vs `SAFER LAT-LONG` / `SDWIS AVG FACILITY LAT-LONG` for systems missing SABL polygons). |
| **SWRCB State Small Water Systems (SSWS)** | `https://gispublic.waterboards.ca.gov/portalserver/rest/services/Hosted/Combined_Risk_Domestic_Wells_and_State_Small_Water_Systems/FeatureServer/0/query` | Filter `UPPER(county) LIKE '%CONTRA COSTA%'` (15 SSWS). Fields: `pwsid`, `system_nam`, `connection`, `population`, `physical`, `admin_city`, `crbin`, `wq_2023`, `ws_risk`, `se_risk`. |
| **SWRCB PLSS Domestic Well Risk** | `https://gispublic.waterboards.ca.gov/portalserver/rest/services/Hosted/Combined_Risk_Domestic_Wells_and_State_Small_Water_Systems/FeatureServer/1/query` | Spatial intersect with county bbox (338 PLSS sections). Fields: `mtrs`, `dwr_dm_` (domestic well count), `crbin` (`At-risk`, `Potentially At-risk`, `Not At-risk`), `wq_2023`, `ws_risk`, `se_risk`. |
| **SWRCB Drinking Water Watch (SDWIS) CSV** | `https://data.ca.gov/dataset/d6d3beac-6735-4127-9324-4e70f61698d9/resource/5af27515-f0da-4cc9-92c5-0cd8eeee6843/download/drinking-water-watch-public-water-system-facilities2.csv` | Authoritative active PWS registry (`Principal County Served`, `Water System No`, `Water System Name`, `Federal Water System Type`, `Total Population`, `Total Number of Service Connections`, `Date of Sanitary Survey visit (SNSV Visit Date)`). Include `CA0110005` & `CA0110009`. |
| **Contra Costa Assessor Parcels** | `https://gis.cccounty.us/arcgis/rest/services/CCMAP/Assessment_Parcels_ArcPro/MapServer/0/query` | Live public MapServer (`maxRecordCount=2000`, no CORS headers for direct browser fetch — query server-side). Fields: `APN`, `parcel_dashes`, `USE_CODE`, `Description`, `full_address_display`, `s_city`, `ACREAGE`, `BLDG_SQFT`, `IMP_VAL`, `YR_BUILT`, `assr_url`. |
| **US Census TIGERweb** | County: `.../TIGERweb/State_County/MapServer/1/query` (`STATE='06' AND COUNTY='013'`)<br>Places/CDPs (2020): `.../TIGERweb/Places_CouSub_ConCity_SubMCD/MapServer/25` (Cities) & `26` (CDPs)<br>2020 Blocks: `.../TIGERweb/Tracts_Blocks/MapServer/2/query` (`STATE='06' AND COUNTY='013' AND (POP100 > 0 OR HU100 > 0)`)<br>Highways: `.../TIGERweb/Transportation/MapServer/2` & `3` | Populated blocks (`POP100`, `HU100`, `AREALAND`) for Contra Costa = 9,535 blocks (total pop 1,165,927; 423,342 HU). |
| **USGS NAIP 0.3 m Aerial Imagery** | `https://imagery.nationalmap.gov/arcgis/rest/services/USGSNAIPImagery/ImageServer/exportImage` | Params: `bbox=minx,miny,maxx,maxy&bboxSR=4326&imageSR=4326&size=320,320&format=jpg&f=image`. Free 0.3 m RGB aerial chips across California. |

---

## 4. Contra Costa Assessor High-Signal `USE_CODE`s Used for Track A
Query: `USE_CODE IN (25,26,27,28,37,38,40,44,46,47,51,53,54,70,71,72,73,76) AND (IMP_VAL > 0 OR BLDG_SQFT > 0)`
- **CWS / SSWS:** `44` (Motels, Hotels, Mobile Home Parks), `25–28` (Apartments 5–60+ units), `70/76` (Care / Assisted Living / Rehab)
- **NTNCWS:** `72` (Schools & Colleges), `73` (Hospitals), `51/53/54` (Industrial Parks / Light & Heavy Industrial)
- **TNCWS:** `71` (Churches), `40` (Boat Harbors / Marinas), `46/47` (Restaurants), `37/38` (Community/Rec Facilities, Golf Courses)

---

## 5. Crucial Geospatial & Domain Catches Discovered
1. **Cross-County Providers:** Attribute filtering `COUNTY='CONTRA COSTA'` misses **EBMUD** (`CA0110005`) and **DSRSD** (`CA0110009`), causing false flags across West County & San Ramon Valley. Always spatially intersect SABL with the county boundary.
2. **Exclusion Mask Must Include Non-SABL Registered Systems:** Build the unified exclusion mask from `SABL polygons ∪ SAFER non-SABL geometries (buffered ~130 m) ∪ SSWS points (buffered ~130 m)` plus a ~45 m sliver buffer to eliminate digitization edge noise.
3. **Keep Track A Assessor Facilities Separate from Rural Mega-Blocks:** Rural East County Census blocks span thousands of acres (e.g., Byron/Knightsen/Bethel Island). Only cluster **compact** uncovered Census blocks (`<= 80 acres`, buffered `80 m`) for Track B, and keep every Track A Assessor facility as its own pinpointed candidate so NAIP imagery centers directly on the facility.
4. **Separate `Potential Unregistered System` vs `SABL Boundary Gap Check`:** Any candidate within `<= 0.05 km` of a major municipal CWS (`EBMUD`, `DSRSD`, `CCWD`, `Antioch`, `Brentwood`, `Pittsburg`, `Diablo WD`, `Martinez`, `Golden State Bay Point`, `Discovery Bay`) is tagged `SABL Boundary Gap Check` (update polygon / verify municipal tie-in) rather than a high-priority unregistered well dispatch.

---

## 6. Contra Costa Pilot Results (Verified Live Run)
- **Registered Systems:** 86 active SDWIS systems (including EBMUD & DSRSD), 78 SABL polygons, **5 SAFER Failing** (*Oakley Mutual*, *Delta Mutual*, *Excelsior Middle School*, *Willow Park Marina*, *Bella Vista*), **5 At-Risk**, **15 SSWS (LPA07)**.
- **Registry Audit:** **18 active SDWIS systems missing SABL polygons** (e.g., *Bethel Market*, *Brentwood Marina*, *Byron Airport*, *Delta Sportsman*, *Willow Pass Business Park*, *EBRPD Morgan Territory*, *Gas N Save*, *Tess Farm Market*).
- **Flagged Candidates:** **59 total sites** (**10 High**, **20 Medium**, **29 Low**), split into **41 Potential Unregistered Systems** and **18 SABL Boundary Gap Checks**.
- **Top High-Priority Sites Confirmed via 0.3 m NAIP Imagery:**
  1. `Boat Harbors — 3205 WELLS RD` (Score 86, `At-risk` GW)
  2. `Boat Harbors — 1440 SUGAR BARGE RD` (Score 78, `Potentially At-risk` GW)
  3. `Churches — 2800 CAMINO DIABLO` (Score 77, `Potentially At-risk` GW)
  4. `Churches — 3090 CURLEW CONNEX` (Score 77, `Potentially At-risk` GW)
  5. `Near Bethel Island (38 HU / 87 pop)` (Score 76, `At-risk` GW)
  6. `Light Industrial — 24625 MARSH CREEK RD` (Score 72, `At-risk` GW)
  7. `Boat Harbors — 4451 ORWOOD RD` (Score 72)
  8. `Byron (CDP) (17 HU / 46 pop)` (Score 70, `Potentially At-risk` GW)
  9. `Knightsen (CDP) (99 HU / 353 pop)` (Score 70, `At-risk` GW)
  10. `Bethel Island (CDP) (102 HU / 162 pop)` (Score 70)

---

## 7. Pipeline & Web Bundle Schema
Our 4-step Python pipeline (`shapely`, `numpy`, `requests`, `Pillow`) generates `web/data/contra_costa_bundle.json` (~915 KB including 38 inline 0.3 m NAIP JPEG thumbnails):
- `pipeline/01_fetch_swrcb.py` — Fetches county outline, 53 places/CDPs, 48 highways, 78 SABL polygons, 104 SAFER records, 15 SSWS, 338 PLSS sections, and 86 active SDWIS records.
- `pipeline/02_detect_candidates.py` — Runs spatial subtraction, Track A Assessor query, Track B compact Census block clustering, Assessor enrichment, SB 88 consolidation distance, PLSS groundwater risk join, and HSC § 116275 scoring.
- `pipeline/03_naip_imagery_cv.py` — Pulls 0.3 m NAIP chips for 6 known small Contra Costa calibration systems + top 32 candidates; extracts circular tank/pad candidates, roof count, impervious %, and ExG green index; fuses into `composite_score` (0–100) and `priority_tier`.
- `pipeline/04_build_app_bundle.py` — Outputs `contra_costa_bundle.json` with keys: `bounds`, `summary`, `county_outline`, `place_labels`, `highways`, `sabl_systems`, `ssws_systems`, `missing_sabl`, `plss_sections`, `candidates`, `naip_calibration`.

### Next Planned Enhancements
1. Upgrade heuristic NAIP CV detector to a fine-tuned PyTorch/YOLO/DINOv2 model trained on positive chips from small California SABL systems vs. rural agricultural hard negatives.
2. Join **DWR OSWCR Well Completion Reports** (`data.cnra.ca.gov/dataset/well-completion-reports`) and **EPA ECHO** violation history per candidate.
3. Parameterize the pipeline by County FIPS (all 58 CA counties), using Overture/OSM POIs where a county lacks a public Assessor `USE_CODE` MapServer.
