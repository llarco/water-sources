# water-sources

Interactive map and supply-chain explorer showing where California (starting with the 9 San Francisco Bay Area counties) tap water comes from — including service area boundaries, local creeks and Sierra reservoirs, aqueducts, wholesale water systems, treatment plants, SWRCB treatment processes, annual source mix, and public water quality reports.

## Architecture

- **Backend (`cmd/water-sources`, `pkg/`)**: Go 1.23 HTTP server + PostGIS spatial API + public data ingestor (`serve`, `migrate`, `ingest`).
- **Database**: Shared PostgreSQL 16 + PostGIS deployed in `homelab-infra` (`postgres.postgres.svc.cluster.local:5432`); `water-sources` idempotently creates its own `water_sources` database, enables PostGIS, and runs schema migrations on startup.
- **Frontend (`web/`)**: React 19, TypeScript, Tailwind CSS v4, and MapLibre GL JS (built with relative paths `./` so it runs cleanly at `/` and `/water/`).
- **Build & Deploy**: Bazel 8 (`rules_go`, `aspect_rules_js`, `rules_oci`) cross-compiling `linux/amd64` OCI images + Helm chart published to GHCR and deployed on `joshuatree` via ArgoCD at `jt.luislarco.com/water/`.

## Public Data Sources

- **SWRCB SABL**: California Drinking Water System Area Boundaries (`gispublic.waterboards.ca.gov`)
- **SWRCB Drinking Water Watch (DWW)**: Public Water System Information (`data.ca.gov`)
- **EPA / SWRCB SDWIS**: Water system facilities (`TP`, `IN`, `WL`, `RS`, `CC`), wholesale links (`seller_pwsid`), treatment processes (`TREATMENT`), and health-based violations (`VIOLATION`)
- **SWRCB Electronic Annual Report (EAR)**: Annual water production & supply mix by source type (`data.ca.gov`)
- **SWRCB SAFER**: Drinking Water Risk Assessment status (`data.ca.gov`)
- **Public Agency Reports**: Consumer Confidence Reports (CCRs) & regional conveyance maps (Presidio Trust, SFPUC, EBMUD, Valley Water, Marin Water, Sonoma Water, CCWD, DWR, USBR)

## Development & Publishing

```bash
# Run Go & TypeScript tests via Bazel
bazel test --test_output=errors //pkg/... //web:typecheck_test

# Build & publish linux/amd64 OCI image + Helm chart to GHCR
./publish.sh 0.1.0
```
