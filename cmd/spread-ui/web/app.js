/* global Chart, SpreadUI */
let pollMs = 30_000;
let chart;
let selected = null;
let chartReqSeq = 0;
let rawScan = { opportunities: [] };
let sortState = { key: 'edge', dir: 'desc' };

const LS = {
  interval: 'interval',
  sortKey: 'spot_sort_key',
  sortDir: 'spot_sort_dir',
  symbol: 'spot_filter_symbol',
  minEdge: 'spot_filter_min_edge',
  colRoute: 'spot_col_route',
  colCorridor: 'spot_col_corridor',
  chartLog: 'spot_chart_log',
};

function fmtDur(sec) {
  if (sec < 60) return `${sec}s`;
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  if (m < 60) return `${m}m ${s}s`;
  const h = Math.floor(m / 60);
  return `${h}h ${m % 60}m`;
}

function fmtPrice(p) {
  if (p >= 1000) return p.toFixed(2);
  if (p >= 1) return p.toFixed(6);
  if (p >= 0.0001) return p.toFixed(8);
  return String(p);
}

function escapeHtml(s) {
  const d = document.createElement('div');
  d.textContent = s;
  return d.innerHTML;
}

async function loadScan() {
  const r = await fetch('/api/scan');
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

function readFilters() {
  const sym = (document.getElementById('filterSymbol')?.value || '').trim().toUpperCase();
  const minEdgeStr = (document.getElementById('filterMinEdge')?.value || '').trim();
  const minEdge = minEdgeStr === '' ? null : parseFloat(minEdgeStr.replace(',', '.'));
  return { sym, minEdge };
}

function filterRows(rows) {
  const { sym, minEdge } = readFilters();
  return rows.filter((o) => {
    if (sym && !o.symbol.toUpperCase().includes(sym)) return false;
    if (minEdge != null && !Number.isNaN(minEdge) && o.best_edge_pct < minEdge) return false;
    return true;
  });
}

function sortVal(o, key) {
  switch (key) {
    case 'symbol':
      return o.symbol;
    case 'edge':
      return o.best_edge_pct;
    case 'route':
      return o.best_direction || '';
    case 'buy':
      return o.buy_ask;
    case 'sell':
      return o.sell_bid;
    case 'corridor':
      return o.corridor_seconds || 0;
    default:
      return o.best_edge_pct;
  }
}

function applySort(rows) {
  const { key, dir } = sortState;
  const m = dir === 'asc' ? 1 : -1;
  return [...rows].sort((a, b) => {
    const va = sortVal(a, key);
    const vb = sortVal(b, key);
    if (typeof va === 'string' || typeof vb === 'string') {
      return m * String(va).localeCompare(String(vb));
    }
    if (va === vb) return a.symbol.localeCompare(b.symbol);
    return va < vb ? -m : m;
  });
}

function refreshTableColumnClasses() {
  const t = document.getElementById('dataTable');
  if (!t) return;
  t.classList.toggle('hide-col-route', !document.getElementById('colRoute')?.checked);
  t.classList.toggle('hide-col-corridor', !document.getElementById('colCorridor')?.checked);
}

function persistFilters() {
  const { sym, minEdge } = readFilters();
  SpreadUI.lsSet(LS.symbol, sym);
  SpreadUI.lsSet(LS.minEdge, minEdge == null ? '' : String(minEdge));
}

function loadPersistedUI() {
  const sym = SpreadUI.lsGet(LS.symbol, '');
  const me = SpreadUI.lsGet(LS.minEdge, '');
  const cr = SpreadUI.lsGet(LS.colRoute, '1') !== '0';
  const cc = SpreadUI.lsGet(LS.colCorridor, '1') !== '0';
  const intv = SpreadUI.lsGet(LS.interval, '1h');
  const log = SpreadUI.lsGet(LS.chartLog, '') === '1';
  const sk = SpreadUI.lsGet(LS.sortKey, 'edge');
  const sd = SpreadUI.lsGet(LS.sortDir, 'desc');
  if (document.getElementById('filterSymbol')) document.getElementById('filterSymbol').value = sym;
  if (document.getElementById('filterMinEdge')) document.getElementById('filterMinEdge').value = me;
  if (document.getElementById('colRoute')) document.getElementById('colRoute').checked = cr;
  if (document.getElementById('colCorridor')) document.getElementById('colCorridor').checked = cc;
  const sel = document.getElementById('interval');
  if (sel && [...sel.options].some((o) => o.value === intv)) sel.value = intv;
  if (document.getElementById('chartLogScale')) document.getElementById('chartLogScale').checked = log;
  sortState.key = sk;
  sortState.dir = sd === 'asc' ? 'asc' : 'desc';
  refreshTableColumnClasses();
  updateSortHeaders();
}

function updateSortHeaders() {
  document.querySelectorAll('#dataTable thead th.sortable').forEach((th) => {
    th.classList.remove('sort-asc', 'sort-desc');
    if (th.dataset.sort === sortState.key) {
      th.classList.add(sortState.dir === 'asc' ? 'sort-asc' : 'sort-desc');
    }
  });
}

function wireSortHeaders() {
  document.querySelectorAll('#dataTable thead th.sortable').forEach((th) => {
    th.addEventListener('click', (ev) => {
      if (ev.target.closest('.help-tip-btn')) return;
      const k = th.dataset.sort;
      if (!k) return;
      if (sortState.key === k) {
        sortState.dir = sortState.dir === 'asc' ? 'desc' : 'asc';
      } else {
        sortState.key = k;
        sortState.dir = 'desc';
      }
      SpreadUI.lsSet(LS.sortKey, sortState.key);
      SpreadUI.lsSet(LS.sortDir, sortState.dir);
      updateSortHeaders();
      renderTableFromRaw();
    });
  });
}

function renderTableFromRaw() {
  const tb = document.getElementById('rows');
  if (!tb) return;
  tb.innerHTML = '';
  const rows = applySort(filterRows(rawScan.opportunities || []));
  rows.forEach((o, i) => {
    const tr = document.createElement('tr');
    tr.dataset.key = `${o.symbol}|${o.buy_venue}|${o.sell_venue}`;
    const edgeCls = o.best_edge_pct >= 0 ? 'edge-pos' : 'edge-neg';
    if (o.best_edge_pct >= 0.35) tr.classList.add('row-strong');
    tr.innerHTML = `
      <td class="sticky-left">${i + 1}</td>
      <td class="sticky-left-2"><strong>${escapeHtml(o.symbol)}</strong></td>
      <td class="num ${edgeCls}">${o.best_edge_pct.toFixed(4)}</td>
      <td class="col-route">${escapeHtml(o.best_direction)}</td>
      <td class="num">${fmtPrice(o.buy_ask)}</td>
      <td class="num">${fmtPrice(o.sell_bid)}</td>
      <td class="num col-corridor">${fmtDur(o.corridor_seconds)}</td>
    `;
    tr.addEventListener('click', () => selectRow(tr, o));
    tb.appendChild(tr);
  });
}

function renderMeta(data) {
  const rows = filterRows(rawScan.opportunities || []);
  const maxStr = data.max_edge_pct === 0 ? '∞' : String(data.max_edge_pct);
  let line = `<strong>${rows.length}</strong> строк после фильтра · сервер min ${data.min_edge_pct}% · max ${maxStr}% · ${data.generated_at}`;
  if (data.kucoin_error) line += ` · KuCoin: ${escapeHtml(String(data.kucoin_error))}`;
  if (data.okx_error) line += ` · OKX: ${escapeHtml(String(data.okx_error))}`;
  if (data.dex_error) line += ` · DEX (Llama): ${escapeHtml(String(data.dex_error))}`;
  else if (data.dex_pairs > 0) line += ` · DEX (Llama): ${data.dex_pairs} котировок`;
  if (data.corridor_enter_pct != null && data.corridor_exit_pct != null) {
    line += ` · коридор edge: ≥ ${data.corridor_enter_pct}% / сброс &lt; ${data.corridor_exit_pct}%`;
  }
  document.getElementById('status').innerHTML = line;
}

function renderTable(data) {
  rawScan = data;
  renderTableFromRaw();
  renderMeta(data);
}

async function selectRow(tr, o) {
  document.querySelectorAll('#rows tr').forEach((x) => x.classList.remove('active'));
  tr.classList.add('active');
  selected = o;
  SpreadUI.revealChartPanel();
  document.getElementById('chartTitle').textContent =
    `${o.symbol} · ${o.buy_venue} (красный) vs ${o.sell_venue} (синий)`;
  await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
  await loadChart();
}

async function loadChart() {
  const reqId = ++chartReqSeq;
  const errEl = document.getElementById('chartErr');
  errEl.style.display = 'none';
  if (!selected) return;
  const snapshot = {
    symbol: selected.symbol,
    buy_venue: selected.buy_venue,
    sell_venue: selected.sell_venue,
  };
  const interval = document.getElementById('interval').value;
  const logScale = document.getElementById('chartLogScale')?.checked;
  const q = new URLSearchParams({
    symbol: snapshot.symbol,
    buy_venue: snapshot.buy_venue,
    sell_venue: snapshot.sell_venue,
    interval,
  });
  try {
    const r = await fetch('/api/klines?' + q.toString());
    if (!r.ok) throw new Error(await r.text());
    const d = await r.json();
    if (reqId !== chartReqSeq) return;
    if (
      !selected ||
      selected.symbol !== snapshot.symbol ||
      selected.buy_venue !== snapshot.buy_venue ||
      selected.sell_venue !== snapshot.sell_venue
    ) {
      return;
    }
    const labels = d.labels_iso || [];
    const buyClose = d.buy_close || [];
    const sellClose = d.sell_close || [];
    const canvas = document.getElementById('chart');
    SpreadUI.destroyChartOnCanvas(canvas);
    chart = new Chart(canvas.getContext('2d'), {
      type: 'line',
      data: {
        labels,
        datasets: [
          {
            label: d.buy_venue + ' close',
            data: buyClose,
            borderColor: '#e25555',
            backgroundColor: 'transparent',
            tension: 0.1,
            pointRadius: 0,
            borderWidth: 1.5,
          },
          {
            label: d.sell_venue + ' close',
            data: sellClose,
            borderColor: '#4d9fff',
            backgroundColor: 'transparent',
            tension: 0.1,
            pointRadius: 0,
            borderWidth: 1.5,
          },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        interaction: { mode: 'index', intersect: false },
        plugins: {
          legend: {
            display: true,
            labels: { color: SpreadUI.chartLegendColor() },
          },
        },
        scales: {
          x: { ticks: { color: SpreadUI.chartTickColor(), maxTicksLimit: 8 } },
          y: SpreadUI.chartYScaleConfig(logScale, [buyClose, sellClose]),
        },
      },
    });
  } catch (e) {
    if (reqId !== chartReqSeq) return;
    errEl.textContent = String(e.message || e);
    errEl.style.display = 'block';
  }
}

async function tick() {
  try {
    const data = await loadScan();
    renderTable(data);
    if (data.poll_ms) pollMs = data.poll_ms;
    document.getElementById('poll').textContent = `Авто-обновление: каждые ${pollMs / 1000} s`;
    if (selected) {
      const k = `${selected.symbol}|${selected.buy_venue}|${selected.sell_venue}`;
      const fresh = (data.opportunities || []).find(
        (o) => `${o.symbol}|${o.buy_venue}|${o.sell_venue}` === k,
      );
      if (fresh) selected = fresh;
      const tr = document.querySelector(`#rows tr[data-key="${CSS.escape(k)}"]`);
      if (tr) tr.classList.add('active');
    }
  } catch (e) {
    document.getElementById('status').textContent = 'Ошибка: ' + e;
  }
}

async function runLoop() {
  for (;;) {
    await tick();
    await new Promise((r) => setTimeout(r, pollMs));
  }
}

document.addEventListener('DOMContentLoaded', () => {
  SpreadUI.initActiveTab('spot');
  loadPersistedUI();
  SpreadUI.applyQueryToInputs([
    { param: 'symbol', id: 'filterSymbol' },
    { param: 'minEdge', id: 'filterMinEdge' },
    { param: 'interval', id: 'interval' },
    { param: 'log', id: 'chartLogScale' },
  ]);
  wireSortHeaders();
  updateSortHeaders();

  document.getElementById('interval')?.addEventListener('change', () => {
    SpreadUI.lsSet(LS.interval, document.getElementById('interval').value);
    if (selected) loadChart();
  });
  document.getElementById('chartLogScale')?.addEventListener('change', () => {
    SpreadUI.lsSet(LS.chartLog, document.getElementById('chartLogScale').checked ? '1' : '');
    if (selected) loadChart();
  });
  ['filterSymbol', 'filterMinEdge'].forEach((id) => {
    document.getElementById(id)?.addEventListener('input', () => {
      persistFilters();
      renderTableFromRaw();
      renderMeta(rawScan);
    });
  });
  ['colRoute', 'colCorridor'].forEach((id) => {
    document.getElementById(id)?.addEventListener('change', () => {
      SpreadUI.lsSet(id === 'colRoute' ? LS.colRoute : LS.colCorridor, document.getElementById(id).checked ? '1' : '0');
      refreshTableColumnClasses();
    });
  });

  runLoop();
});
