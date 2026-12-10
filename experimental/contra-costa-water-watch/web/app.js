(() => {
  "use strict";

  const COS_LAT = Math.cos((37.91 * Math.PI) / 180);
  const STORAGE_KEY = "cc_water_watch_dispositions_v1";

  const state = {
    data: null,
    activeTab: "triage",
    selected: null, // { kind: 'candidate'|'sabl'|'ssws', item }
    filterBucket: "all",
    filterPriority: "all",
    searchText: "",
    regFilter: "all",
    regSearch: "",
    showCvOverlay: true,
    layers: {
      sabl: true,
      safer: true,
      ssws: true,
      plss: false,
      roads: true,
      candidates: true,
    },
    view: {
      cx: -121.98,
      cy: 37.91,
      zoom: 1.0,
      baseScale: 1000,
    },
    dispositions: loadDispositions(),
  };

  function loadDispositions() {
    try {
      return JSON.parse(localStorage.getItem(STORAGE_KEY) || "{}");
    } catch {
      return {};
    }
  }

  function saveDispositions() {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(state.dispositions));
    } catch {
      // Ignore storage quota errors
    }
  }

  const canvas = document.getElementById("mapCanvas");
  const ctx = canvas.getContext("2d");
  const tooltip = document.getElementById("mapTooltip");
  const coordsBox = document.getElementById("coordsBox");
  const panelBody = document.getElementById("panelBody");

  function resizeCanvas() {
    const rect = canvas.parentElement.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    canvas.width = Math.max(1, Math.floor(rect.width * dpr));
    canvas.height = Math.max(1, Math.floor(rect.height * dpr));
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    if (state.data) {
      computeBaseScale();
      drawMap();
    }
  }

  function computeBaseScale() {
    const [minx, miny, maxx, maxy] = state.data.bounds;
    const rect = canvas.parentElement.getBoundingClientRect();
    const pad = 36;
    const dx = (maxx - minx) * COS_LAT;
    const dy = maxy - miny;
    state.view.baseScale = Math.min((rect.width - pad * 2) / dx, (rect.height - pad * 2) / dy);
  }

  function resetView() {
    const [minx, miny, maxx, maxy] = state.data.bounds;
    state.view.cx = (minx + maxx) / 2;
    state.view.cy = (miny + maxy) / 2;
    state.view.zoom = 1.0;
    computeBaseScale();
    drawMap();
  }

  function flyTo(lon, lat, zoom = 6.0) {
    state.view.cx = lon;
    state.view.cy = lat;
    state.view.zoom = Math.max(state.view.zoom, zoom);
    drawMap();
  }

  function project(lon, lat) {
    const rect = canvas.parentElement.getBoundingClientRect();
    const s = state.view.baseScale * state.view.zoom;
    const x = rect.width / 2 + (lon - state.view.cx) * COS_LAT * s;
    const y = rect.height / 2 - (lat - state.view.cy) * s;
    return [x, y];
  }

  function unproject(x, y) {
    const rect = canvas.parentElement.getBoundingClientRect();
    const s = state.view.baseScale * state.view.zoom;
    const lon = state.view.cx + (x - rect.width / 2) / (COS_LAT * s);
    const lat = state.view.cy - (y - rect.height / 2) / s;
    return [lon, lat];
  }

  function traceGeom(geom) {
    if (!geom) return;
    if (geom.type === "Polygon") {
      for (const ring of geom.coordinates) traceRing(ring, true);
    } else if (geom.type === "MultiPolygon") {
      for (const poly of geom.coordinates) {
        for (const ring of poly) traceRing(ring, true);
      }
    } else if (geom.type === "LineString") {
      traceRing(geom.coordinates, false);
    } else if (geom.type === "MultiLineString") {
      for (const line of geom.coordinates) traceRing(line, false);
    }
  }

  function traceRing(coords, close) {
    if (!coords || !coords.length) return;
    const [x0, y0] = project(coords[0][0], coords[0][1]);
    ctx.moveTo(x0, y0);
    for (let i = 1; i < coords.length; i++) {
      const [x, y] = project(coords[i][0], coords[i][1]);
      ctx.lineTo(x, y);
    }
    if (close) ctx.closePath();
  }

  function pointInRing(lon, lat, ring) {
    let inside = false;
    for (let i = 0, j = ring.length - 1; i < ring.length; j = i++) {
      const xi = ring[i][0], yi = ring[i][1];
      const xj = ring[j][0], yj = ring[j][1];
      const intersect = yi > lat !== yj > lat && lon < ((xj - xi) * (lat - yi)) / (yj - yi + 1e-12) + xi;
      if (intersect) inside = !inside;
    }
    return inside;
  }

  function pointInGeom(lon, lat, geom) {
    if (!geom) return false;
    if (geom.type === "Polygon") {
      if (!pointInRing(lon, lat, geom.coordinates[0])) return false;
      for (let i = 1; i < geom.coordinates.length; i++) {
        if (pointInRing(lon, lat, geom.coordinates[i])) return false;
      }
      return true;
    }
    if (geom.type === "MultiPolygon") {
      return geom.coordinates.some((poly) => {
        if (!pointInRing(lon, lat, poly[0])) return false;
        for (let i = 1; i < poly.length; i++) {
          if (pointInRing(lon, lat, poly[i])) return false;
        }
        return true;
      });
    }
    return false;
  }

  function priorityColor(tier) {
    if (tier === "High") return "#c2272d";
    if (tier === "Medium") return "#d97706";
    return "#2563eb";
  }

  function drawMap() {
    if (!state.data) return;
    const rect = canvas.parentElement.getBoundingClientRect();
    ctx.clearRect(0, 0, rect.width, rect.height);

    // Background water/canvas tone
    ctx.fillStyle = "#e6eef6";
    ctx.fillRect(0, 0, rect.width, rect.height);

    // 1. County Landmass
    ctx.beginPath();
    traceGeom(state.data.county_outline);
    ctx.fillStyle = "#f9fafb";
    ctx.fill();
    ctx.lineWidth = 1.6;
    ctx.strokeStyle = "#64748b";
    ctx.stroke();

    // 2. PLSS Domestic Well Risk Layer
    if (state.layers.plss) {
      for (const sec of state.data.plss_sections) {
        ctx.beginPath();
        traceGeom(sec.geometry);
        if (sec.risk === "At-risk") {
          ctx.fillStyle = "rgba(220, 38, 38, 0.24)";
          ctx.strokeStyle = "rgba(220, 38, 38, 0.45)";
        } else if (sec.risk === "Potentially At-risk") {
          ctx.fillStyle = "rgba(234, 88, 12, 0.16)";
          ctx.strokeStyle = "rgba(234, 88, 12, 0.35)";
        } else {
          ctx.fillStyle = "rgba(148, 163, 184, 0.08)";
          ctx.strokeStyle = "rgba(148, 163, 184, 0.22)";
        }
        ctx.fill();
        ctx.lineWidth = 0.6;
        ctx.stroke();
      }
    }

    // 3. Registered SABL Polygons
    if (state.layers.sabl) {
      for (const sys of state.data.sabl_systems) {
        const isSel = state.selected && state.selected.kind === "sabl" && state.selected.item.pwsid === sys.pwsid;
        const isFailing = sys.safer_status === "Failing";
        const isAtRisk = sys.safer_status === "At-Risk" || sys.safer_status === "Potentially At-Risk";
        ctx.beginPath();
        traceGeom(sys.geometry);

        if (state.layers.safer && isFailing) {
          ctx.fillStyle = isSel ? "rgba(194, 39, 45, 0.48)" : "rgba(194, 39, 45, 0.28)";
          ctx.strokeStyle = "#991b1b";
          ctx.lineWidth = isSel ? 2.5 : 1.4;
        } else if (state.layers.safer && isAtRisk) {
          ctx.fillStyle = isSel ? "rgba(217, 119, 6, 0.44)" : "rgba(217, 119, 6, 0.24)";
          ctx.strokeStyle = "#b45309";
          ctx.lineWidth = isSel ? 2.4 : 1.2;
        } else if (sys.area_sqkm > 20) {
          ctx.fillStyle = isSel ? "rgba(11, 92, 138, 0.36)" : "rgba(11, 92, 138, 0.17)";
          ctx.strokeStyle = isSel ? "#083344" : "rgba(11, 92, 138, 0.55)";
          ctx.lineWidth = isSel ? 2.2 : 0.9;
        } else {
          ctx.fillStyle = isSel ? "rgba(2, 132, 199, 0.55)" : "rgba(2, 132, 199, 0.30)";
          ctx.strokeStyle = isSel ? "#083344" : "#0369a1";
          ctx.lineWidth = isSel ? 2.4 : 1.0;
        }
        ctx.fill();
        ctx.stroke();
      }
    }

    // 4. Highways & City Labels
    if (state.layers.roads) {
      ctx.beginPath();
      for (const hw of state.data.highways) traceGeom(hw.geometry);
      ctx.strokeStyle = "rgba(100, 116, 139, 0.45)";
      ctx.lineWidth = 1.1;
      ctx.stroke();

      ctx.font = "600 11px -apple-system, BlinkMacSystemFont, sans-serif";
      ctx.textAlign = "center";
      for (const pl of state.data.place_labels) {
        if (state.view.zoom < 1.6 && pl.type === "CDP" && !["Bethel Island", "Byron", "Knightsen", "Discovery Bay"].includes(pl.name)) {
          continue;
        }
        const [x, y] = project(pl.lon, pl.lat);
        if (x < -40 || x > rect.width + 40 || y < -20 || y > rect.height + 20) continue;
        ctx.lineWidth = 3;
        ctx.strokeStyle = "rgba(255,255,255,0.88)";
        ctx.strokeText(pl.name, x, y);
        ctx.fillStyle = "#334155";
        ctx.fillText(pl.name, x, y);
      }
    }

    // 5. State Small Water Systems (SSWS)
    if (state.layers.ssws) {
      for (const s of state.data.ssws_systems) {
        const [x, y] = project(s.lon, s.lat);
        const isSel = state.selected && state.selected.kind === "ssws" && state.selected.item.pwsid === s.pwsid;
        const r = isSel ? 7 : 5;
        ctx.save();
        ctx.translate(x, y);
        ctx.rotate(Math.PI / 4);
        ctx.fillStyle = "#0d9488";
        ctx.strokeStyle = isSel ? "#0f172a" : "#ffffff";
        ctx.lineWidth = isSel ? 2.4 : 1.3;
        ctx.fillRect(-r / 2, -r / 2, r, r);
        ctx.strokeRect(-r / 2, -r / 2, r, r);
        ctx.restore();
      }
    }

    // 6. Flagged Candidate Sites
    if (state.layers.candidates) {
      const visibleCands = getFilteredCandidates();
      for (const c of visibleCands) {
        const isSel = state.selected && state.selected.kind === "candidate" && state.selected.item.candidate_id === c.candidate_id;
        const col = priorityColor(c.priority_tier);
        // Draw footprint polygon when zoomed in or selected
        if (state.view.zoom >= 2.4 || isSel) {
          ctx.beginPath();
          traceGeom(c.geometry);
          ctx.fillStyle = isSel ? "rgba(194, 39, 45, 0.35)" : "rgba(194, 39, 45, 0.16)";
          ctx.strokeStyle = col;
          ctx.lineWidth = isSel ? 2.4 : 1.2;
          ctx.fill();
          ctx.stroke();
        }
        const [x, y] = project(c.lon, c.lat);
        const radius = isSel ? 8.5 : c.priority_tier === "High" ? 6.5 : 5;
        ctx.beginPath();
        ctx.arc(x, y, radius, 0, Math.PI * 2);
        ctx.fillStyle = col;
        ctx.fill();
        ctx.lineWidth = isSel ? 2.8 : 1.5;
        ctx.strokeStyle = isSel ? "#0f172a" : "#ffffff";
        ctx.stroke();

        // Dashed ring for SABL Boundary Gap Checks
        if (c.triage_bucket === "SABL Boundary Gap Check") {
          ctx.beginPath();
          ctx.setLineDash([2, 2]);
          ctx.arc(x, y, radius + 3.5, 0, Math.PI * 2);
          ctx.strokeStyle = "#475569";
          ctx.lineWidth = 1.2;
          ctx.stroke();
          ctx.setLineDash([]);
        }
      }
    }
  }

  function hitTest(px, py) {
    if (!state.data) return null;
    // 1. Check Candidates first (highest visual priority)
    if (state.layers.candidates) {
      let best = null, bestD = 14;
      for (const c of getFilteredCandidates()) {
        const [x, y] = project(c.lon, c.lat);
        const d = Math.hypot(x - px, y - py);
        if (d < bestD) {
          bestD = d;
          best = { kind: "candidate", item: c };
        }
      }
      if (best) return best;
    }

    // 2. Check SSWS diamonds
    if (state.layers.ssws) {
      let best = null, bestD = 11;
      for (const s of state.data.ssws_systems) {
        const [x, y] = project(s.lon, s.lat);
        const d = Math.hypot(x - px, y - py);
        if (d < bestD) {
          bestD = d;
          best = { kind: "ssws", item: s };
        }
      }
      if (best) return best;
    }

    // 3. Check SABL polygons (smallest first so small systems nested near large ones win)
    if (state.layers.sabl) {
      const [lon, lat] = unproject(px, py);
      for (let i = state.data.sabl_systems.length - 1; i >= 0; i--) {
        const sys = state.data.sabl_systems[i];
        if (pointInGeom(lon, lat, sys.geometry)) {
          return { kind: "sabl", item: sys };
        }
      }
    }
    return null;
  }

  function getFilteredCandidates() {
    if (!state.data) return [];
    const q = state.searchText.trim().toLowerCase();
    return state.data.candidates.filter((c) => {
      if (state.filterBucket === "unregistered" && c.triage_bucket !== "Potential Unregistered System") return false;
      if (state.filterBucket === "gap" && c.triage_bucket !== "SABL Boundary Gap Check") return false;
      if (state.filterBucket === "facility" && c.source_track !== "Assessor Facility") return false;
      if (state.filterBucket === "census" && c.source_track !== "Census Residential Cluster") return false;
      if (state.filterPriority !== "all" && c.priority_tier !== state.filterPriority) return false;
      if (q) {
        const hay = `${c.candidate_id} ${c.name} ${c.place} ${c.category} ${(c.sample_addresses || []).join(" ")} ${(c.use_descriptions || []).join(" ")}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }

  function renderKpis() {
    const s = state.data.summary;
    const kpiStrip = document.getElementById("kpiStrip");
    kpiStrip.innerHTML = `
      <div class="kpi-card">
        <div class="kpi-label">Registered PWS (SDWIS)</div>
        <div class="kpi-value">${s.active_sdwis_systems} <span style="font-size:12px;font-weight:500;color:var(--text-muted)">active</span></div>
        <div class="kpi-sub">${s.sabl_polygons} SABL polygons · <strong style="color:var(--high)">${s.failing_pws_count} Failing</strong> / ${s.at_risk_pws_count} At-Risk</div>
      </div>
      <div class="kpi-card">
        <div class="kpi-label">SABL Coverage Audit</div>
        <div class="kpi-value" style="color:var(--med)">${s.sdwis_missing_sabl}</div>
        <div class="kpi-sub">Active SDWIS systems lacking SABL polygons</div>
      </div>
      <div class="kpi-card">
        <div class="kpi-label">State Small (LPA07)</div>
        <div class="kpi-value" style="color:#0d9488">${s.state_small_water_systems}</div>
        <div class="kpi-sub">5–14 connections · ${s.uncovered_blocks_pop.toLocaleString()} pop outside SABL</div>
      </div>
      <div class="kpi-card">
        <div class="kpi-label">Flagged Triage Sites</div>
        <div class="kpi-value" style="color:var(--high)">${s.high_priority_candidates} High <span style="font-size:13px;font-weight:500;color:var(--text-muted)">/ ${s.total_candidates} total</span></div>
        <div class="kpi-sub">${s.unregistered_bucket} unregistered checks · ${s.boundary_gap_bucket} boundary gaps</div>
      </div>
    `;
  }

  function badgeHtml(tier) {
    const cls = tier === "High" ? "badge-high" : tier === "Medium" ? "badge-med" : "badge-low";
    return `<span class="badge ${cls}">${tier}</span>`;
  }

  function esc(str) {
    return String(str == null ? "" : str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function renderPanel() {
    if (!state.data) return;

    if (state.selected && state.activeTab === "triage" && state.selected.kind === "candidate") {
      renderCandidateDetail(state.selected.item);
      return;
    }
    if (state.selected && state.selected.kind === "sabl") {
      renderSablDetail(state.selected.item);
      return;
    }
    if (state.selected && state.selected.kind === "ssws") {
      renderSswsDetail(state.selected.item);
      return;
    }

    if (state.activeTab === "triage") renderTriageQueue();
    else if (state.activeTab === "registered") renderRegisteredList();
    else renderAuditTab();
  }

  function renderTriageQueue() {
    const cands = getFilteredCandidates();
    const html = `
      <div class="filter-controls">
        <input id="candSearch" class="search-input" type="search" placeholder="Search address, APN, city, marina, church, school..." value="${esc(state.searchText)}" />
        <div class="pill-row">
          ${[
            ["all", "All (" + state.data.candidates.length + ")"],
            ["unregistered", "Unregistered (" + state.data.summary.unregistered_bucket + ")"],
            ["gap", "Boundary Gaps (" + state.data.summary.boundary_gap_bucket + ")"],
            ["facility", "Assessor Facilities"],
            ["census", "Census Clusters"],
          ]
            .map(([k, lbl]) => `<button class="pill ${state.filterBucket === k ? "active" : ""}" data-bucket="${k}">${lbl}</button>`)
            .join("")}
        </div>
        <div class="pill-row">
          ${["all", "High", "Medium", "Low"]
            .map((p) => `<button class="pill ${state.filterPriority === p ? "active" : ""}" data-prio="${p}">${p === "all" ? "All Priorities" : p + " Priority"}</button>`)
            .join("")}
        </div>
      </div>
      <div style="font-size:12px;color:var(--text-muted);margin-bottom:8px;">Showing <strong>${cands.length}</strong> sites · Click any site to inspect 0.3 m USGS NAIP imagery &amp; HSC § 116275 evidence</div>
      ${cands
        .map((c) => {
          const disp = state.dispositions[c.candidate_id]?.status;
          return `
            <div class="queue-card" data-cid="${c.candidate_id}">
              <div style="display:flex;justify-content:space-between;align-items:flex-start;gap:8px;">
                <div style="font-weight:650;font-size:13px;">${esc(c.name)}</div>
                <div style="display:flex;gap:4px;align-items:center;flex-shrink:0;">
                  ${badgeHtml(c.priority_tier)}
                  <span class="badge badge-neutral" style="font-family:monospace">${c.composite_score}</span>
                </div>
              </div>
              <div style="font-size:12px;color:var(--text-muted);margin-top:3px;">${esc(c.category)} · ${esc(c.place)}</div>
              <div style="display:flex;flex-wrap:wrap;gap:6px;margin-top:6px;font-size:11px;color:var(--text-muted);">
                <span>${esc(c.statute.split(":")[0])}</span>
                ${c.hu_2020 ? `<span>· ${c.hu_2020} HU / ${c.pop_2020} pop</span>` : ""}
                ${c.total_bldg_sqft ? `<span>· ${c.total_bldg_sqft.toLocaleString()} sq ft</span>` : ""}
                <span>· GW: <strong>${esc(c.plss_risk.combined_risk)}</strong></span>
                ${c.naip_cv ? `<span>· NAIP CV: ${c.naip_cv.tank_count} tanks, ${c.naip_cv.roof_count} roofs</span>` : ""}
                ${disp ? `<span class="badge badge-ok">${esc(disp)}</span>` : ""}
              </div>
            </div>
          `;
        })
        .join("")}
    `;
    panelBody.innerHTML = html;

    const searchEl = document.getElementById("candSearch");
    searchEl.addEventListener("input", (e) => {
      state.searchText = e.target.value;
      renderTriageQueue();
      drawMap();
    });
    panelBody.querySelectorAll("[data-bucket]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.filterBucket = btn.dataset.bucket;
        renderTriageQueue();
        drawMap();
      });
    });
    panelBody.querySelectorAll("[data-prio]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.filterPriority = btn.dataset.prio;
        renderTriageQueue();
        drawMap();
      });
    });
    panelBody.querySelectorAll("[data-cid]").forEach((card) => {
      card.addEventListener("click", () => {
        const item = state.data.candidates.find((x) => x.candidate_id === card.dataset.cid);
        if (item) {
          state.selected = { kind: "candidate", item };
          flyTo(item.lon, item.lat, 8.5);
          renderPanel();
        }
      });
    });
  }

  function renderCandidateDetail(c) {
    const dispObj = state.dispositions[c.candidate_id] || { status: "Unreviewed", note: "" };
    const cv = c.naip_cv;
    const rings =
      cv && state.showCvOverlay
        ? cv.tank_candidates
            .map((t) => {
              const sz = Math.max(14, Math.min(34, t.diam_m * 1.4));
              return `<div class="naip-ring" style="left:${t.x_pct}%;top:${t.y_pct}%;width:${sz}px;height:${sz}px;" title="Tank/pad candidate ~${t.diam_m}m"></div>`;
            })
            .join("")
        : "";

    panelBody.innerHTML = `
      <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px;">
        <button class="btn" id="btnBackQueue">← Back to Queue</button>
        <span style="font-family:monospace;font-size:12px;color:var(--text-muted)">${esc(c.candidate_id)}</span>
      </div>

      <div style="display:flex;justify-content:space-between;align-items:flex-start;gap:8px;">
        <div>
          <h3 style="margin:0;font-size:15px;">${esc(c.name)}</h3>
          <div style="font-size:12px;color:var(--text-muted);margin-top:2px;">${esc(c.category)} · ${esc(c.place)}</div>
        </div>
        <div style="text-align:right;flex-shrink:0;">
          ${badgeHtml(c.priority_tier)}
          <div style="font-size:18px;font-weight:700;margin-top:2px;">${c.composite_score}<span style="font-size:11px;font-weight:400;color:var(--text-muted)">/100</span></div>
        </div>
      </div>

      <div style="margin-top:8px;padding:7px 10px;background:var(--accent-soft);border-radius:6px;font-size:12px;">
        <strong>Statutory Trigger:</strong> ${esc(c.statute)}<br/>
        <strong>Bucket:</strong> ${esc(c.triage_bucket)} · <strong>Track:</strong> ${esc(c.source_track)}
      </div>

      ${
        c.naip_thumb
          ? `<div class="detail-section">
              <div style="display:flex;justify-content:space-between;align-items:center;">
                <h4>0.3 m USGS NAIP Aerial Inspection (${cv.window_m} m window)</h4>
                <label style="font-size:11px;cursor:pointer;"><input type="checkbox" id="chkCvOv" ${state.showCvOverlay ? "checked" : ""}/> Tank/Pad Overlay</label>
              </div>
              <div class="naip-wrap">
                <img src="${c.naip_thumb}" alt="0.3 m USGS NAIP aerial imagery of ${esc(c.name)}" />
                ${rings}
              </div>
              <div style="font-size:11.5px;color:var(--text-muted);">
                CV Score: <strong>${cv.cv_score}/20</strong> · Circular tank/pad candidates: <strong>${cv.tank_count}</strong> · Roofs: <strong>${cv.roof_count}</strong> · Impervious: <strong>${cv.impervious_pct}%</strong> · Green (ExG): <strong>${cv.green_pct}%</strong>
              </div>
            </div>`
          : `<div class="detail-section"><div style="font-size:12px;color:var(--text-muted);">NAIP chip not pre-fetched for rank #${c.rank} (top 32 scored with 0.3 m NAIP chips).</div></div>`
      }

      <div class="detail-section">
        <h4>Key Metrics &amp; SB 88 Consolidation Context</h4>
        <div class="kv-grid">
          <div class="kv-item"><div class="kv-k">2020 Census HU / Pop</div><div class="kv-v">${c.hu_2020 || "—"} HU / ${c.pop_2020 || "—"} pop</div></div>
          <div class="kv-item"><div class="kv-k">Nearest Registered CWS</div><div class="kv-v">${c.nearest_pws_km} km (${esc(c.nearest_pws_name || "N/A")})</div></div>
          <div class="kv-item"><div class="kv-k">SWRCB PLSS GW Risk</div><div class="kv-v">${esc(c.plss_risk.combined_risk)} (${c.plss_risk.domestic_wells} wells)</div></div>
          <div class="kv-item"><div class="kv-k">Footprint / Acreage</div><div class="kv-v">${c.total_bldg_sqft ? c.total_bldg_sqft.toLocaleString() + " sq ft" : c.land_acres + " ac"}</div></div>
        </div>
      </div>

      <div class="detail-section">
        <h4>Contra Costa Assessor Parcel Evidence</h4>
        <div style="font-size:12px;">
          <div><strong>Use:</strong> ${esc((c.use_descriptions || []).join("; ") || "N/A")}</div>
          <div style="margin-top:3px;"><strong>Addresses:</strong> ${esc((c.sample_addresses || []).join(" | ") || "Unaddressed / Rural")}</div>
          <div style="margin-top:3px;"><strong>APNs:</strong> <span style="font-family:monospace">${esc((c.apns || []).join(", ") || "—")}</span></div>
          <div style="margin-top:3px;"><strong>Coordinates:</strong> <span style="font-family:monospace">${c.lat}, ${c.lon}</span></div>
        </div>
      </div>

      <div class="detail-section">
        <h4>Auditable Scoring Rationale</h4>
        <ul class="reason-list">
          ${c.reasons.map((r) => `<li>${esc(r)}</li>`).join("")}
          ${cv ? cv.cv_signals.map((r) => `<li><em>[NAIP CV]</em> ${esc(r)}</li>`).join("") : ""}
        </ul>
      </div>

      <div class="detail-section">
        <h4>Regulator Disposition</h4>
        <select id="dispSelect" class="search-input" style="margin-bottom:6px;">
          ${["Unreviewed", "Field Inspection Needed", "SABL Boundary Update Only", "Verified Individual Domestic Wells", "Confirmed Unregistered PWS", "Confirmed Unregistered SSWS (LPA07)"]
            .map((opt) => `<option value="${esc(opt)}" ${dispObj.status === opt ? "selected" : ""}>${esc(opt)}</option>`)
            .join("")}
        </select>
        <textarea id="dispNote" class="search-input" rows="2" placeholder="Inspector notes (e.g., district engineer assigned, parcel ownership check)...">${esc(dispObj.note || "")}</textarea>
        <button class="btn btn-primary" id="btnSaveDisp" style="margin-top:6px;">Save Disposition</button>
      </div>
    `;

    document.getElementById("btnBackQueue").addEventListener("click", () => {
      state.selected = null;
      renderPanel();
      drawMap();
    });
    const ov = document.getElementById("chkCvOv");
    if (ov) {
      ov.addEventListener("change", () => {
        state.showCvOverlay = ov.checked;
        renderCandidateDetail(c);
      });
    }
    document.getElementById("btnSaveDisp").addEventListener("click", () => {
      state.dispositions[c.candidate_id] = {
        status: document.getElementById("dispSelect").value,
        note: document.getElementById("dispNote").value.trim(),
        updatedAt: new Date().toISOString().slice(0, 10),
      };
      saveDispositions();
      document.getElementById("btnSaveDisp").textContent = "Saved ✓";
      setTimeout(() => {
        const b = document.getElementById("btnSaveDisp");
        if (b) b.textContent = "Save Disposition";
      }, 1200);
    });
  }

  function renderRegisteredList() {
    const q = state.regSearch.trim().toLowerCase();
    const list = state.data.sabl_systems.filter((s) => {
      if (state.regFilter === "failing" && s.safer_status !== "Failing" && s.safer_status !== "At-Risk") return false;
      if (state.regFilter === "cws" && s.federal_type !== "COMMUNITY") return false;
      if (state.regFilter === "ncws" && s.federal_type === "COMMUNITY") return false;
      if (state.regFilter === "cross" && !s.cross_county) return false;
      if (q && !`${s.pwsid} ${s.name} ${s.city} ${s.safer_status}`.toLowerCase().includes(q)) return false;
      return true;
    });

    panelBody.innerHTML = `
      <div class="filter-controls">
        <input id="regSearch" class="search-input" type="search" placeholder="Search PWSID, system name, city..." value="${esc(state.regSearch)}" />
        <div class="pill-row">
          ${[
            ["all", "All SABL (" + state.data.sabl_systems.length + ")"],
            ["failing", "SAFER Failing / At-Risk"],
            ["cws", "Community (CWS)"],
            ["ncws", "Non-Community"],
            ["cross", "Cross-County (EBMUD/DSRSD)"],
          ]
            .map(([k, l]) => `<button class="pill ${state.regFilter === k ? "active" : ""}" data-rf="${k}">${l}</button>`)
            .join("")}
        </div>
      </div>
      ${list
        .map((s) => {
          const saferCls = s.safer_status === "Failing" ? "badge-high" : s.safer_status === "At-Risk" ? "badge-med" : "badge-neutral";
          return `
            <div class="queue-card" data-pwsid="${s.pwsid}">
              <div style="display:flex;justify-content:space-between;gap:8px;">
                <strong style="font-size:13px;">${esc(s.name)}</strong>
                <span class="badge ${saferCls}">${esc(s.safer_status)}</span>
              </div>
              <div style="font-size:12px;color:var(--text-muted);margin-top:2px;">
                ${esc(s.pwsid)} · ${esc(s.federal_type)} ${s.cross_county ? "· Cross-County" : ""}
              </div>
              <div style="font-size:11.5px;color:var(--text-muted);margin-top:4px;">
                Pop: <strong>${s.population.toLocaleString()}</strong> · Conn: <strong>${s.connections.toLocaleString()}</strong> · ${esc(s.primary_source || "Source N/A")}
              </div>
            </div>
          `;
        })
        .join("")}
    `;

    document.getElementById("regSearch").addEventListener("input", (e) => {
      state.regSearch = e.target.value;
      renderRegisteredList();
    });
    panelBody.querySelectorAll("[data-rf]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.regFilter = btn.dataset.rf;
        renderRegisteredList();
      });
    });
    panelBody.querySelectorAll("[data-pwsid]").forEach((card) => {
      card.addEventListener("click", () => {
        const item = state.data.sabl_systems.find((x) => x.pwsid === card.dataset.pwsid);
        if (item) {
          state.selected = { kind: "sabl", item };
          flyTo(item.lon, item.lat, item.area_sqkm > 20 ? 2.2 : 7.5);
          renderPanel();
        }
      });
    });
  }

  function renderSablDetail(s) {
    panelBody.innerHTML = `
      <button class="btn" id="btnBackReg" style="margin-bottom:10px;">← Back</button>
      <h3 style="margin:0;font-size:15px;">${esc(s.name)}</h3>
      <div style="font-size:12px;color:var(--text-muted);margin-top:2px;">${esc(s.pwsid)} · ${esc(s.federal_type)} ${s.cross_county ? "(Cross-County Serving Contra Costa)" : ""}</div>
      <div class="detail-section">
        <div class="kv-grid">
          <div class="kv-item"><div class="kv-k">SAFER Status</div><div class="kv-v">${esc(s.safer_status)}</div></div>
          <div class="kv-item"><div class="kv-k">Population Served</div><div class="kv-v">${s.population.toLocaleString()}</div></div>
          <div class="kv-item"><div class="kv-k">Service Connections</div><div class="kv-v">${s.connections.toLocaleString()}</div></div>
          <div class="kv-item"><div class="kv-k">Primary Source</div><div class="kv-v">${esc(s.primary_source || "—")}</div></div>
          <div class="kv-item"><div class="kv-k">Regulating Agency</div><div class="kv-v">${esc(s.regulating_agency || "—")}</div></div>
          <div class="kv-item"><div class="kv-k">SABL Verification</div><div class="kv-v">${esc(s.verified_status)}</div></div>
          <div class="kv-item"><div class="kv-k">Last Sanitary Survey</div><div class="kv-v">${esc(s.sanitary_survey_date || "—")}</div></div>
          <div class="kv-item"><div class="kv-k">Area in Contra Costa</div><div class="kv-v">${s.area_sqkm} km²</div></div>
        </div>
      </div>
    `;
    document.getElementById("btnBackReg").addEventListener("click", () => {
      state.selected = null;
      renderPanel();
      drawMap();
    });
  }

  function renderSswsDetail(s) {
    panelBody.innerHTML = `
      <button class="btn" id="btnBackSsws" style="margin-bottom:10px;">← Back</button>
      <h3 style="margin:0;font-size:15px;">${esc(s.name)}</h3>
      <div style="font-size:12px;color:var(--text-muted);margin-top:2px;">State Small Water System (HSC § 116275(n)) · ${esc(s.pwsid)}</div>
      <div class="detail-section">
        <div class="kv-grid">
          <div class="kv-item"><div class="kv-k">Connections</div><div class="kv-v">${s.connections}</div></div>
          <div class="kv-item"><div class="kv-k">Combined GW Risk</div><div class="kv-v">${esc(s.risk)}</div></div>
          <div class="kv-item"><div class="kv-k">City</div><div class="kv-v">${esc(s.city || "—")}</div></div>
          <div class="kv-item"><div class="kv-k">Coordinates</div><div class="kv-v">${s.lat}, ${s.lon}</div></div>
        </div>
        ${s.address ? `<div style="margin-top:8px;font-size:12px;"><strong>Address:</strong> ${esc(s.address)}</div>` : ""}
      </div>
    `;
    document.getElementById("btnBackSsws").addEventListener("click", () => {
      state.selected = null;
      renderPanel();
      drawMap();
    });
  }

  function renderAuditTab() {
    const missing = state.data.missing_sabl;
    const cal = state.data.naip_calibration;
    panelBody.innerHTML = `
      <h4 style="margin:0 0 6px;font-size:13px;">Active SDWIS Systems Missing SABL Polygons (${missing.length})</h4>
      <p style="margin:0 0 10px;font-size:12px;color:var(--text-muted);">
        These systems are formally registered in SWRCB Drinking Water Watch (SDWIS) but lack a verified polygon in SABL. Reconciling them first prevents false positives during satellite screening.
      </p>
      ${missing
        .map(
          (m) => `
          <div class="queue-card" style="cursor:default;padding:8px 10px;">
            <div style="display:flex;justify-content:space-between;gap:6px;">
              <strong style="font-size:12.5px;">${esc(m.name)}</strong>
              <span class="badge badge-med">${esc(m.pwsid)}</span>
            </div>
            <div style="font-size:11.5px;color:var(--text-muted);margin-top:2px;">
              ${esc(m.federal_type)} · Pop: ${m.population.toLocaleString()} · Conn: ${m.connections} · ${esc(m.city || "N/A")} · SAFER Geom: ${esc(m.safer_geom_source)}
            </div>
          </div>
        `
        )
        .join("")}

      <div class="detail-section">
        <h4>0.3 m NAIP CV Calibration Reference (Known Small Contra Costa PWS)</h4>
        <p style="margin:0 0 8px;font-size:12px;color:var(--text-muted);">
          Visual detector outputs on 6 known small registered systems in Contra Costa County for threshold calibration.
        </p>
        <div style="display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;">
          ${cal
            .map(
              (c) => `
              <div style="border:1px solid var(--border);border-radius:6px;padding:6px;background:var(--surface-alt);">
                <img src="${c.naip_thumb}" alt="${esc(c.name)}" style="width:100%;border-radius:4px;display:block;" />
                <div style="font-size:11.5px;font-weight:650;margin-top:4px;">${esc(c.name)}</div>
                <div style="font-size:11px;color:var(--text-muted);">CV ${c.naip_cv.cv_score}/20 · ${c.naip_cv.tank_count} tanks · ${c.naip_cv.roof_count} roofs</div>
              </div>
            `
            )
            .join("")}
        </div>
      </div>
    `;
  }

  function exportCsv() {
    const rows = [
      [
        "Candidate_ID",
        "Rank",
        "Priority_Tier",
        "Composite_Score",
        "Triage_Bucket",
        "Source_Track",
        "Name",
        "Place",
        "Statute",
        "Census_HU",
        "Census_Pop",
        "Bldg_SqFt",
        "Nearest_CWS_km",
        "Nearest_CWS",
        "PLSS_GW_Risk",
        "NAIP_CV_Score",
        "NAIP_Tanks",
        "NAIP_Roofs",
        "Sample_Address",
        "APNs",
        "Lat",
        "Lon",
        "Regulator_Disposition",
        "Inspector_Note",
      ],
    ];
    for (const c of state.data.candidates) {
      const d = state.dispositions[c.candidate_id] || {};
      rows.push([
        c.candidate_id,
        c.rank,
        c.priority_tier,
        c.composite_score,
        c.triage_bucket,
        c.source_track,
        c.name,
        c.place,
        c.statute,
        c.hu_2020,
        c.pop_2020,
        c.total_bldg_sqft,
        c.nearest_pws_km,
        c.nearest_pws_name || "",
        c.plss_risk.combined_risk,
        c.naip_cv ? c.naip_cv.cv_score : "",
        c.naip_cv ? c.naip_cv.tank_count : "",
        c.naip_cv ? c.naip_cv.roof_count : "",
        (c.sample_addresses || [])[0] || "",
        (c.apns || []).join("; "),
        c.lat,
        c.lon,
        d.status || "Unreviewed",
        d.note || "",
      ]);
    }
    const csv = rows.map((r) => r.map((v) => `"${String(v ?? "").replace(/"/g, '""')}"`).join(",")).join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = "contra_costa_water_triage_queue.csv";
    a.click();
  }

  // Pan & Zoom interactions
  let dragging = false;
  let dragStart = null;
  let moved = false;

  canvas.addEventListener("mousedown", (e) => {
    dragging = true;
    moved = false;
    dragStart = { x: e.clientX, y: e.clientY, cx: state.view.cx, cy: state.view.cy };
  });

  window.addEventListener("mousemove", (e) => {
    const rect = canvas.getBoundingClientRect();
    const px = e.clientX - rect.left;
    const py = e.clientY - rect.top;

    if (dragging && dragStart) {
      const dx = e.clientX - dragStart.x;
      const dy = e.clientY - dragStart.y;
      if (Math.hypot(dx, dy) > 4) moved = true;
      const s = state.view.baseScale * state.view.zoom;
      state.view.cx = dragStart.cx - dx / (COS_LAT * s);
      state.view.cy = dragStart.cy + dy / s;
      drawMap();
      return;
    }

    if (px >= 0 && py >= 0 && px <= rect.width && py <= rect.height && state.data) {
      const [lon, lat] = unproject(px, py);
      coordsBox.textContent = `${lat.toFixed(4)}° N, ${Math.abs(lon).toFixed(4)}° W`;
      const hit = hitTest(px, py);
      if (hit) {
        canvas.style.cursor = "pointer";
        tooltip.style.display = "block";
        tooltip.style.left = Math.min(rect.width - 240, px + 12) + "px";
        tooltip.style.top = Math.max(8, py - 10) + "px";
        if (hit.kind === "candidate") {
          tooltip.innerHTML = `<strong>${esc(hit.item.name)}</strong><br/>Score ${hit.item.composite_score}/100 (${hit.item.priority_tier}) · ${esc(hit.item.triage_bucket)}`;
        } else if (hit.kind === "ssws") {
          tooltip.innerHTML = `<strong>${esc(hit.item.name)}</strong><br/>State Small (${hit.item.connections} conn) · ${esc(hit.item.risk)}`;
        } else {
          tooltip.innerHTML = `<strong>${esc(hit.item.name)}</strong><br/>${esc(hit.item.pwsid)} · SAFER: ${esc(hit.item.safer_status)}`;
        }
      } else {
        canvas.style.cursor = "grab";
        tooltip.style.display = "none";
      }
    }
  });

  window.addEventListener("mouseup", () => {
    dragging = false;
  });

  canvas.addEventListener("click", (e) => {
    if (moved) return;
    const rect = canvas.getBoundingClientRect();
    const hit = hitTest(e.clientX - rect.left, e.clientY - rect.top);
    if (hit) {
      state.selected = hit;
      if (hit.kind === "candidate") state.activeTab = "triage";
      updateTabButtons();
      renderPanel();
      drawMap();
    }
  });

  canvas.addEventListener(
    "wheel",
    (e) => {
      e.preventDefault();
      const factor = e.deltaY < 0 ? 1.22 : 1 / 1.22;
      state.view.zoom = Math.max(0.8, Math.min(28, state.view.zoom * factor));
      drawMap();
    },
    { passive: false }
  );

  function updateTabButtons() {
    document.querySelectorAll(".tab-btn").forEach((b) => {
      b.classList.toggle("active", b.dataset.tab === state.activeTab);
    });
  }

  document.querySelectorAll(".tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.activeTab = btn.dataset.tab;
      state.selected = null;
      updateTabButtons();
      renderPanel();
      drawMap();
    });
  });

  document.getElementById("btnResetView").addEventListener("click", resetView);
  document.getElementById("btnExportCsv").addEventListener("click", exportCsv);
  document.getElementById("btnZoomIn").addEventListener("click", () => {
    state.view.zoom = Math.min(28, state.view.zoom * 1.45);
    drawMap();
  });
  document.getElementById("btnZoomOut").addEventListener("click", () => {
    state.view.zoom = Math.max(0.8, state.view.zoom / 1.45);
    drawMap();
  });

  [
    ["chkSabl", "sabl"],
    ["chkSafer", "safer"],
    ["chkSsws", "ssws"],
    ["chkPlss", "plss"],
    ["chkRoads", "roads"],
    ["chkCandidates", "candidates"],
  ].forEach(([id, key]) => {
    document.getElementById(id).addEventListener("change", (e) => {
      state.layers[key] = e.target.checked;
      drawMap();
    });
  });

  window.addEventListener("resize", resizeCanvas);

  fetch("data/contra_costa_bundle.json")
    .then((r) => r.json())
    .then((data) => {
      state.data = data;
      renderKpis();
      resizeCanvas();
      resetView();
      renderPanel();
    })
    .catch((err) => {
      panelBody.textContent = "Failed to load Contra Costa dataset: " + err.message;
    });
})();
