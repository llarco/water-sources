# Contra Costa Water Watch — Regulatory Triage Pilot

An end-to-end geospatial & aerial-imagery screening pipeline built for **California Drinking Water Regulators** (SWRCB Division of Drinking Water District 04 & Contra Costa Environmental Health LPA07) to map all formally registered water systems in Contra Costa County and surface potentially unregistered water systems under **California Health & Safety Code § 116275**.

## Architecture (Vector-First Subtraction + 0.3 m NAIP Aerial Confirmation)

1. **`pipeline/01_fetch_swrcb.py` — Authoritative Registry Ingestion**
   - Pulls live SWRCB **SABL** polygons via spatial intersect (capturing cross-county providers **EBMUD** and **Dublin San Ramon Services District** alongside Contra Costa-domiciled systems).
   - Pulls SWRCB **SAFER Water System Outreach Tool** (Layer 24: Failing/At-Risk status & point geometries for systems lacking SABL polygons).
   - Pulls SWRCB **State Small Water Systems (SSWS)** and **PLSS Domestic Well Groundwater Risk** layers.
   - Pulls the official **Drinking Water Watch (SDWIS)** CSV from `data.ca.gov` and reconciles active systems against SABL to flag registered systems missing boundary polygons.
   - Pulls US Census TIGERweb boundaries, Cities/CDPs, and primary/secondary highways.

2. **`pipeline/02_detect_candidates.py` — Spatial Subtraction & Statutory Screening**
   - Builds a unified registered service coverage mask (`SABL + SAFER non-SABL geometries + 120 m SSWS protective buffers`).
   - **Track A (Institutional / Multi-Unit / Transient Facilities):** Queries live **Contra Costa County Assessor Parcels** (`CCMAP/Assessment_Parcels_ArcPro`) for improved high-signal land uses outside registered coverage (Mobile Home Parks/Motels, Apartments, Schools, Churches, Boat Harbors/Marinas, Industrial Workplaces, Care Facilities, Restaurants, Recreational Clubs).
   - **Track B (Compact Unserved Residential Clusters):** Subtracts registered coverage from all 9,535 populated **2020 Census Blocks** in Contra Costa County and clusters compact unserved blocks meeting HSC § 116275 floors (≥ 5 HU or ≥ 15 residents).
   - Separates **Potential Unregistered Systems** from **SABL Boundary Gap Checks** (sites touching a major municipal CWS edge) and enriches every candidate with live Assessor APNs/addresses, SB 88 consolidation distance to the nearest CWS, and SWRCB PLSS groundwater risk.

3. **`pipeline/03_naip_imagery_cv.py` — 0.3 m USGS NAIP Imagery & Visual Infrastructure Scoring**
   - Downloads real 0.3 m RGB aerial chips from the **USGS National Map NAIP ImageServer** for a calibration set of known small registered Contra Costa systems and top-ranked candidate sites.
   - Runs an interpretable CV analyzer detecting circular high-albedo storage-tank/pad candidates, roof footprint density, impervious surface fraction, and Excess Green (ExG) irrigated canopy signatures.
   - Fuses statutory vector evidence + visual CV evidence into an auditable **Composite Priority Score (0–100)**.

4. **`pipeline/04_build_app_bundle.py` & `web/` — Regulator Triage Web App**
   - Packages all layers and 0.3 m NAIP aerial thumbnails into `web/data/contra_costa_bundle.json` for fast, zero-backend exploration, triage disposition tracking, and inspection CSV export.

## Running the Pipeline

```bash
.venv/bin/python3 pipeline/01_fetch_swrcb.py
.venv/bin/python3 pipeline/02_detect_candidates.py
.venv/bin/python3 pipeline/03_naip_imagery_cv.py
.venv/bin/python3 pipeline/04_build_app_bundle.py
```
