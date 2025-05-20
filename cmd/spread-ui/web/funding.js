/* global Chart, SpreadUI */
let pollMs = 30_000;
let chart;
let chartCarry;
let selected = null;
let chartReqSeq = 0;
let rawScan = { opportunities: [] };
let sortState = { key: 'apr', dir: 'desc' };
let clientMinApr = null;

const LS = {
  interval: 'interval',
  sortKey: 'fund_sort_key',
  sortDir: 'fund_sort_dir',
  symbol: 'fund_filter_symbol',
  minCarry: 'fund_filter_min_carry',
  colBasis: 'fund_col_basis',
  colFL: 'fund_col_fl',
  colFS: 'fund_col_fs',
  colTL: 'fund_col_tl',
  colTS: 'fund_col_ts',
  colCorridor: 'fund_col_corridor',
  colUsd10k: 'fund_col_usd10k',
  colApr: 'fund_col_apr',
  colMins: 'fund_col_mins',
  colNet: 'fund_col_net',
  maxBasis: 'fund_filter_max_basis',
  chartLog: 'fund_chart_log',
  chartMode: 'fund_chart_mode',
};

function fmtDur(sec) {
  if (sec < 60) return `${sec}s`;
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  if (m < 60) return `${m}m ${s}s`;
  const h = Math.floor(m / 60);
  return `${h}h ${m % 60}m`;
}

function fmtFunding(rate) {
  if (rate === undefined || rate === null || Number.isNaN(rate)) return '—';
  return (rate * 100).toFixed(4) + '%';
}

function fmtMins(m) {
  if (m == null || m < 0) return '—';
  if (m < 60) return `${m}m`;
  const h = Math.floor(m / 60);
  return `${h}h ${m % 60}m`;
}

function escapeHtml(s) {
  const d = document.createElement('div');
  d.textContent = s;
  return d.innerHTML;
}

async function loadScan() {
  const r = await fetch('/api/funding-carry-scan');
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

function readFilters() {
  const sym = (document.getElementById('filterSymbol')?.value || '').trim().toUpperCase();
  const minStr = (document.getElementById('filterMinCarry')?.value || '').trim();
  const maxBStr = (document.getElementById('filterMaxBasis')?.value || '').trim();
  const minCarry = minStr === '' ? null : parseFloat(minStr.replace(',', '.'));
  const maxBasis = maxBStr === '' ? null : parseFloat(maxBStr.replace(',', '.'));
  return { sym, minCarry, maxBasis };
}

function netCarry(o) {
  if (o.carry_minus_basis_pct != null && o.carry_minus_basis_pct !== 0) return o.carry_minus_basis_pct;
  return o.carry_funding_pct - Math.abs(o.basis_mid_pct);
}

function filterRows(rows) {
  const { sym, minCarry, maxBasis } = readFilters();
  return rows.filter((o) => {
    if (sym && !o.symbol.toUpperCase().includes(sym)) return false;
    if (minCarry != null && !Number.isNaN(minCarry) && o.carry_funding_pct < minCarry) return false;
    if (maxBasis != null && !Number.isNaN(maxBasis) && Math.abs(o.basis_mid_pct) > maxBasis) return false;
    if (clientMinApr != null && (o.carry_apr_est_pct ?? 0) < clientMinApr) return false;
    return true;
  });
}

function sortVal(o, key) {
  switch (key) {
    case 'symbol':
      return o.symbol;
    case 'longv':
      return o.long_venue || '';
    case 'shortv':
      return o.short_venue || '';
    case 'carry':
      return o.carry_funding_pct;
    case 'usd10k':
      return o.carry_usd_per_10k || 0;
    case 'apr':
      return o.carry_apr_est_pct || 0;
    case 'mins':
      return o.minutes_to_next_funding != null && o.minutes_to_next_funding >= 0
        ? o.minutes_to_next_funding
        : 1e9;
    case 'net':
      return o.carry_minus_basis_pct != null ? o.carry_minus_basis_pct : o.carry_funding_pct - Math.abs(o.basis_mid_pct);
    case 'basis':
      return o.basis_mid_pct;
    case 'fl':
      return o.long_funding_rate || 0;
    case 'fs':
      return o.short_funding_rate || 0;
    case 'tl':
      return o.long_next_funding_msk || '';
    case 'ts':
      return o.short_next_funding_msk || '';
    case 'corridor':
      return o.corridor_seconds || 0;
    default:
      return o.carry_funding_pct;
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
    if (va === vb) return (a.key || '').localeCompare(b.key || '');
    return va < vb ? -m : m;
  });
}

function refreshTableColumnClasses() {
  const t = document.getElementById('dataTable');
  if (!t) return;
  t.classList.toggle('hide-col-basis', !document.getElementById('colBasis')?.checked);
  t.classList.toggle('hide-col-fl', !document.getElementById('colFL')?.checked);
  t.classList.toggle('hide-col-fs', !document.getElementById('colFS')?.checked);
  t.classList.toggle('hide-col-tl', !document.getElementById('colTL')?.checked);
  t.classList.toggle('hide-col-ts', !document.getElementById('colTS')?.checked);
  t.classList.toggle('hide-col-corridor', !document.getElementById('colCorridor')?.checked);
  t.classList.toggle('hide-col-usd10k', !document.getElementById('colUsd10k')?.checked);
  t.classList.toggle('hide-col-apr', !document.getElementById('colApr')?.checked);
  t.classList.toggle('hide-col-mins', !document.getElementById('colMins')?.checked);
  t.classList.toggle('hide-col-net', !document.getElementById('colNet')?.checked);
}

function persistFilters() {
  const { sym, minCarry, maxBasis } = readFilters();
  SpreadUI.lsSet(LS.symbol, sym);
  SpreadUI.lsSet(LS.minCarry, minCarry == null ? '' : String(minCarry));
  SpreadUI.lsSet(LS.maxBasis, maxBasis == null ? '' : String(maxBasis));
}

function loadPersistedUI() {
  const sym = SpreadUI.lsGet(LS.symbol, '');
  const mc = SpreadUI.lsGet(LS.minCarry, '');
  const intv = SpreadUI.lsGet(LS.interval, '1h');
  const log = SpreadUI.lsGet(LS.chartLog, '') === '1';
  const sk = SpreadUI.lsGet(LS.sortKey, 'apr');
  const sd = SpreadUI.lsGet(LS.sortDir, 'desc');
  if (document.getElementById('filterSymbol')) document.getElementById('filterSymbol').value = sym;
  if (document.getElementById('filterMinCarry')) document.getElementById('filterMinCarry').value = mc;
  const mb = SpreadUI.lsGet(LS.maxBasis, '');
  if (document.getElementById('filterMaxBasis')) document.getElementById('filterMaxBasis').value = mb;
  const colLs = {
    colUsd10k: LS.colUsd10k,
    colApr: LS.colApr,
    colMins: LS.colMins,
    colNet: LS.colNet,
    colBasis: LS.colBasis,
    colFL: LS.colFL,
    colFS: LS.colFS,
    colTL: LS.colTL,
    colTS: LS.colTS,
    colCorridor: LS.colCorridor,
  };
  Object.entries(colLs).forEach(([id, lsKey]) => {
    if (document.getElementById(id)) document.getElementById(id).checked = SpreadUI.lsGet(lsKey, '1') !== '0';
  });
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
    tr.dataset.key = o.key || `${o.symbol}|${o.long_venue}|${o.short_venue}`;
    const carryCls = o.carry_funding_pct >= 0 ? 'edge-pos' : '';
    const net = netCarry(o);
    if (o.carry_funding_pct >= 0.08) tr.classList.add('row-strong');
    if (net >= 0.05) tr.classList.add('row-strong');
    tr.innerHTML = `
      <td class="sticky-left">${i + 1}</td>
      <td class="sticky-left-2"><strong>${escapeHtml(o.symbol)}</strong></td>
      <td>${escapeHtml(o.long_venue)}</td>
      <td>${escapeHtml(o.short_venue)}</td>
      <td class="num ${carryCls}">${o.carry_funding_pct.toFixed(4)}</td>
      <td class="num col-usd10k">${(o.carry_usd_per_10k ?? 0).toFixed(2)}</td>
      <td class="num col-apr">${(o.carry_apr_est_pct ?? 0).toFixed(1)}</td>
      <td class="num col-mins">${fmtMins(o.minutes_to_next_funding)}</td>
      <td class="num col-net ${net >= 0 ? 'edge-pos' : 'edge-neg'}">${net.toFixed(4)}</td>
      <td class="num col-basis">${o.basis_mid_pct.toFixed(4)}</td>
      <td class="num col-fl" title="raw ${o.long_funding_rate}">${fmtFunding(o.long_funding_rate)}</td>
      <td class="num col-fs" title="raw ${o.short_funding_rate}">${fmtFunding(o.short_funding_rate)}</td>
      <td class="col-tl">${escapeHtml(o.long_next_funding_msk || '—')}</td>
      <td class="col-ts">${escapeHtml(o.short_next_funding_msk || '—')}</td>
      <td class="num col-corridor">${fmtDur(o.corridor_seconds)}</td>
    `;
    tr.addEventListener('click', () => selectRow(tr, o));
    tb.appendChild(tr);
  });
}

function renderMeta(data) {
  const rows = filterRows(rawScan.opportunities || []);
  let line = `<strong>${rows.length}</strong> строк · сервер min carry ${data.min_carry_pct}%`;
  if (data.max_basis_abs_pct > 0) line += ` · max |basis| ${data.max_basis_abs_pct}%`;
  line += ` · ${data.generated_at}`;
  if (data.kucoin_error) line += ` · KuCoin: ${escapeHtml(String(data.kucoin_error))}`;
  if (data.okx_error) line += ` · OKX: ${escapeHtml(String(data.okx_error))}`;
  if (data.corridor_enter_carry_pct != null && data.corridor_exit_carry_pct != null) {
    line += ` · коридор carry: ≥ ${data.corridor_enter_carry_pct}% / сброс &lt; ${data.corridor_exit_carry_pct}%`;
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
    `${o.symbol} · long ${o.long_venue} (красный) vs short ${o.short_venue} (синий)`;
  await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
  await loadCharts();
}

function chartMode() {
  return document.getElementById('chartMode')?.value || 'price';
}

function applyChartLayout() {
  const mode = chartMode();
  const priceEl = document.getElementById('chart');
  const carryEl = document.getElementById('chartCarry');
  const wrap = document.querySelector('.chart-wrap--dual');
  if (!priceEl || !carryEl) return;
  const showPrice = mode === 'price' || mode === 'both';
  const showCarry = mode === 'carry' || mode === 'both';
  priceEl.style.display = showPrice ? 'block' : 'none';
  carryEl.style.display = showCarry ? 'block' : 'none';
  if (wrap) wrap.classList.toggle('chart-wrap--stacked', mode === 'both');
}

function buildFcarryEnv(o) {
  const carry = o.carry_funding_pct;
  const enter = Math.max(0.01, carry * 0.85).toFixed(4);
  const exit = Math.max(0.005, carry * 0.5).toFixed(4);
  const basis = Math.max(0.05, Math.abs(o.basis_mid_pct) * 1.2).toFixed(3);
  const lines = [
    `FCARRY_SYMBOL=${o.symbol}`,
    'FCARRY_DRY_RUN=1',
    `FCARRY_ENTER_CARRY_PCT=${enter}`,
    `FCARRY_EXIT_CARRY_PCT=${exit}`,
    `FCARRY_MAX_BASIS_ABS_PCT=${basis}`,
    'FCARRY_NOTIONAL_USDT=50',
    'FCARRY_POLL_INTERVAL=30s',
    '# long/short только binance↔bybit в fcarry-trader',
  ];
  if (o.long_venue === 'binance' && o.short_venue === 'bybit') {
    lines.push('# long binance, short bybit');
  } else if (o.long_venue === 'bybit' && o.short_venue === 'binance') {
    lines.push('# long bybit, short binance');
  } else {
    lines.push(`# внимание: long=${o.long_venue} short=${o.short_venue} — fcarry только binance/bybit`);
  }
  return lines.join('\n');
}

async function copyFcarryEnv() {
  if (!selected) return;
  const text = buildFcarryEnv(selected);
  try {
    await navigator.clipboard.writeText(text);
    const btn = document.getElementById('copyFcarryEnv');
    if (btn) {
      const prev = btn.textContent;
      btn.textContent = 'Скопировано';
      setTimeout(() => { btn.textContent = prev; }, 1500);
    }
  } catch {
    window.prompt('Скопируйте вручную:', text);
  }
}

function applyPreset(name) {
  clientMinApr = null;
  const sym = document.getElementById('filterSymbol');
  const mc = document.getElementById('filterMinCarry');
  const mb = document.getElementById('filterMaxBasis');
  if (name === 'majors') {
    if (sym) sym.value = 'BTC';
    if (mc) mc.value = '';
    if (mb) mb.value = '';
    sortState = { key: 'apr', dir: 'desc' };
  } else if (name === 'tight') {
    if (sym) sym.value = '';
    if (mc) mc.value = '';
    if (mb) mb.value = '0.15';
    sortState = { key: 'net', dir: 'desc' };
  } else if (name === 'highapr') {
    if (sym) sym.value = '';
    if (mc) mc.value = '';
    if (mb) mb.value = '';
    clientMinApr = 30;
    sortState = { key: 'apr', dir: 'desc' };
  } else {
    if (sym) sym.value = '';
    if (mc) mc.value = '';
    if (mb) mb.value = '';
    sortState = { key: 'apr', dir: 'desc' };
  }
  SpreadUI.lsSet(LS.sortKey, sortState.key);
  SpreadUI.lsSet(LS.sortDir, sortState.dir);
  persistFilters();
  updateSortHeaders();
  renderTableFromRaw();
  renderMeta(rawScan);
}

async function loadCarryHistory(reqId, snapshot) {
  const carryCanvas = document.getElementById('chartCarry');
  if (!carryCanvas || !selected) return;
  const q = new URLSearchParams({
    symbol: snapshot.symbol,
    long_venue: snapshot.long_venue,
    short_venue: snapshot.short_venue,
  });
  const r = await fetch('/api/funding-carry-history?' + q.toString());
  if (!r.ok) throw new Error(await r.text());
  const d = await r.json();
  if (reqId !== chartReqSeq) return;
  if (
    !selected ||
    selected.symbol !== snapshot.symbol ||
    selected.long_venue !== snapshot.long_venue ||
    selected.short_venue !== snapshot.short_venue
  ) {
    return;
  }
  const labels = d.labels_iso || [];
  const carry = d.carry_pct || [];
  const basis = d.basis_pct || [];
  const net = d.net_pct || [];
  SpreadUI.destroyChartOnCanvas(carryCanvas);
  chartCarry = new Chart(carryCanvas.getContext('2d'), {
    type: 'line',
    data: {
      labels,
      datasets: [
        { label: 'carry %', data: carry, borderColor: '#5fd47a', pointRadius: 0, borderWidth: 1.5, tension: 0.1 },
        { label: 'basis %', data: basis, borderColor: '#c9a227', pointRadius: 0, borderWidth: 1.2, tension: 0.1 },
        { label: 'carry−|basis|', data: net, borderColor: '#9b7fff', pointRadius: 0, borderWidth: 1.2, tension: 0.1 },
      ],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      interaction: { mode: 'index', intersect: false },
      plugins: { legend: { labels: { color: SpreadUI.chartLegendColor() } } },
      scales: {
        x: { ticks: { color: SpreadUI.chartTickColor(), maxTicksLimit: 8 } },
        y: { ticks: { color: SpreadUI.chartTickColor() } },
      },
    },
  });
}

async function loadCharts() {
  applyChartLayout();
  const mode = chartMode();
  if (mode === 'carry') {
    const reqId = ++chartReqSeq;
    const errEl = document.getElementById('chartErr');
    errEl.style.display = 'none';
    if (!selected) return;
    const snapshot = {
      symbol: selected.symbol,
      long_venue: selected.long_venue,
      short_venue: selected.short_venue,
    };
    try {
      await loadCarryHistory(reqId, snapshot);
    } catch (e) {
      if (reqId !== chartReqSeq) return;
      errEl.textContent = String(e.message || e);
      errEl.style.display = 'block';
    }
    return;
  }
  await loadChart();
  if (mode === 'both' && selected) {
    const reqId = chartReqSeq;
    const snapshot = {
      symbol: selected.symbol,
      long_venue: selected.long_venue,
      short_venue: selected.short_venue,
    };
    try {
      await loadCarryHistory(reqId, snapshot);
    } catch (_) {}
  }
}

async function loadChart() {
  const reqId = ++chartReqSeq;
  const errEl = document.getElementById('chartErr');
  errEl.style.display = 'none';
  if (!selected) return;
  const snapshot = {
    symbol: selected.symbol,
    long_venue: selected.long_venue,
    short_venue: selected.short_venue,
  };
  const interval = document.getElementById('interval').value;
  const logScale = document.getElementById('chartLogScale')?.checked;
  const q = new URLSearchParams({
    symbol: snapshot.symbol,
    buy_venue: snapshot.long_venue,
    sell_venue: snapshot.short_venue,
    interval,
  });
  try {
    const r = await fetch('/api/futures-klines?' + q.toString());
    if (!r.ok) throw new Error(await r.text());
    const d = await r.json();
    if (reqId !== chartReqSeq) return;
    if (
      !selected ||
      selected.symbol !== snapshot.symbol ||
      selected.long_venue !== snapshot.long_venue ||
      selected.short_venue !== snapshot.short_venue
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
            label: d.buy_venue + ' long close',
            data: buyClose,
            borderColor: '#e25555',
            backgroundColor: 'transparent',
            tension: 0.1,
            pointRadius: 0,
            borderWidth: 1.5,
          },
          {
            label: d.sell_venue + ' short close',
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
          legend: { display: true, labels: { color: SpreadUI.chartLegendColor() } },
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
      const k = selected.key || `${selected.symbol}|${selected.long_venue}|${selected.short_venue}`;
      const fresh = (data.opportunities || []).find(
        (o) => (o.key || `${o.symbol}|${o.long_venue}|${o.short_venue}`) === k,
      );
      if (fresh) selected = fresh;
      const tr = document.querySelector(`#rows tr[data-key="${CSS.escape(k)}"]`);
      if (tr) tr.classList.add('active');
      if (chartMode() !== 'price') loadCharts();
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
  SpreadUI.initActiveTab('funding');
  loadPersistedUI();
  SpreadUI.applyQueryToInputs([
    { param: 'symbol', id: 'filterSymbol' },
    { param: 'minCarry', id: 'filterMinCarry' },
    { param: 'maxBasis', id: 'filterMaxBasis' },
    { param: 'interval', id: 'interval' },
    { param: 'log', id: 'chartLogScale' },
  ]);
  wireSortHeaders();
  updateSortHeaders();

  const cm = document.getElementById('chartMode');
  if (cm) {
    const savedMode = SpreadUI.lsGet(LS.chartMode, 'both');
    if ([...cm.options].some((o) => o.value === savedMode)) cm.value = savedMode;
    cm.addEventListener('change', () => {
      SpreadUI.lsSet(LS.chartMode, cm.value);
      if (selected) loadCharts();
    });
  }
  document.getElementById('copyFcarryEnv')?.addEventListener('click', copyFcarryEnv);
  document.querySelectorAll('.btn-preset[data-preset]').forEach((btn) => {
    btn.addEventListener('click', () => applyPreset(btn.getAttribute('data-preset')));
  });
  document.getElementById('interval')?.addEventListener('change', () => {
    SpreadUI.lsSet(LS.interval, document.getElementById('interval').value);
    if (selected) loadCharts();
  });
  document.getElementById('chartLogScale')?.addEventListener('change', () => {
    SpreadUI.lsSet(LS.chartLog, document.getElementById('chartLogScale').checked ? '1' : '');
    if (selected) loadCharts();
  });
  ['filterSymbol', 'filterMinCarry', 'filterMaxBasis'].forEach((id) => {
    document.getElementById(id)?.addEventListener('input', () => {
      persistFilters();
      renderTableFromRaw();
      renderMeta(rawScan);
    });
  });
  const colMap = [
    ['colUsd10k', LS.colUsd10k],
    ['colApr', LS.colApr],
    ['colMins', LS.colMins],
    ['colNet', LS.colNet],
    ['colBasis', LS.colBasis],
    ['colFL', LS.colFL],
    ['colFS', LS.colFS],
    ['colTL', LS.colTL],
    ['colTS', LS.colTS],
    ['colCorridor', LS.colCorridor],
  ];
  colMap.forEach(([id, lsKey]) => {
    document.getElementById(id)?.addEventListener('change', () => {
      SpreadUI.lsSet(lsKey, document.getElementById(id).checked ? '1' : '0');
      refreshTableColumnClasses();
    });
  });

  runLoop();
});
