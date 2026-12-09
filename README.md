# water-sources

Interactive map and supply-chain explorer showing where Northern & Central California tap water comes from across 4 SWRCB hydrologic regions (18 counties: San Francisco Bay Area, Sacramento River, Stockton & San Joaquin, and Santa Cruz & Monterey Bay) — including service area boundaries, local creeks and Sierra reservoirs, surveyed aqueducts, street water mains, wholesale water systems, treatment plants, SWRCB treatment processes, annual source mix, EPA Superfund / military cleanup & PFAS context, and public water quality reports.

## Architecture

- **Backend (`cmd/water-sources`, `pkg/`)**: Go 1.23 HTTP server + PostGIS spatial API + public data ingestor (`serve`, `migrate`, `ingest`).
- **Database**: PostgreSQL 16 + PostGIS; `water-sources` idempotently creates its own `water_sources` database, enables PostGIS, and runs schema migrations on startup.
- **Frontend (`web/`)**: React 19, TypeScript, Tailwind CSS v4, and MapLibre GL JS (built with relative paths `./` so it runs cleanly at `/` or behind a sub-path prefix like `/water/`).
- **Build & Deploy**: Bazel 8 (`rules_go`, `aspect_rules_js`, `rules_oci`, `rules_helm`) cross-compiling `linux/amd64` OCI images + hermetic Helm chart testing, packaging, and publishing via `bazel run //:publish`.

## Public Data Sources

- **SWRCB SABL**: California Drinking Water System Area Boundaries (`gispublic.waterboards.ca.gov`)
- **SWRCB Drinking Water Watch (DWW)**: Public Water System Information (`data.ca.gov`)
- **EPA / SWRCB SDWIS**: Water system facilities (`TP`, `IN`, `WL`, `RS`, `CC`), wholesale links (`seller_pwsid`), treatment processes (`TREATMENT`), and health-based violations (`VIOLATION`)
- **SWRCB Electronic Annual Report (EAR)**: Annual water production & supply mix by source type (`data.ca.gov`)
- **SWRCB SAFER**: Drinking Water Risk Assessment status (`data.ca.gov`)
- **CA DWR GIS & DSOD**: Surveyed aqueduct centerlines (`i12` / `i17`) and public reservoir/dam locations
- **EPA, DTSC & USACE Environmental Layers**: EPA Superfund NPL, DTSC EnviroStor military & Superfund cleanup sites, USACE FUDS defense sites, EPA Federal/Military PFAS, and EPA UCMR 5 / SWRCB GAMA PFAS monitoring
- **Municipal GIS & Permits**: Potable water main GIS datasets & street excavation permits across covered counties
- **Public Agency Reports**: Consumer Confidence Reports (CCRs) & regional conveyance maps (Presidio Trust, SFPUC, EBMUD, Valley Water, Marin Water, Sonoma Water, CCWD, Sacramento, SCWA, Stockton, Santa Cruz, Cal Am Monterey, DWR, USBR)

## Development & Publishing

```bash
# Run Go, TypeScript, and Helm lint/template tests via Bazel
bazel test --test_output=errors //pkg/... //web:typecheck_test //charts/...

# Preview a release build (hermetic helm lint + package + dry-run push)
bazel run //:publish -- 0.3.1 --dry-run

# Build & publish linux/amd64 OCI image + Helm chart to GHCR
bazel run //:publish -- 0.3.1
```
