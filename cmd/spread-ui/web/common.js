/* global Chart */
(function () {
  const LS_PREFIX = 'spread_ui_';

  function lsGet(key, def) {
    try {
      const v = localStorage.getItem(LS_PREFIX + key);
      return v === null || v === '' ? def : v;
    } catch {
      return def;
    }
  }

  function lsSet(key, val) {
    try {
      localStorage.setItem(LS_PREFIX + key, String(val));
    } catch (_) {}
  }

  function applyTheme(theme) {
    const t = theme === 'light' ? 'light' : 'dark';
    document.documentElement.setAttribute('data-theme', t);
    lsSet('theme', t);
    const btn = document.getElementById('themeToggle');
    if (btn) btn.setAttribute('title', t === 'dark' ? 'Светлая тема' : 'Тёмная тема');
  }

  function toggleTheme() {
    const cur = document.documentElement.getAttribute('data-theme') || 'dark';
    applyTheme(cur === 'dark' ? 'light' : 'dark');
  }

  function readQueryTheme() {
    const q = new URLSearchParams(window.location.search);
    const t = (q.get('theme') || '').toLowerCase();
    if (t === 'light' || t === 'dark') applyTheme(t);
  }

  function chartTickColor() {
    const v = getComputedStyle(document.documentElement).getPropertyValue('--chart-tick').trim();
    return v || '#8b9cb3';
  }

  function chartLegendColor() {
    const v = getComputedStyle(document.documentElement).getPropertyValue('--chart-legend').trim();
    return v || '#c5d0e0';
  }

  /** Снимает Chart.js с canvas (в т.ч. если глобальная ссылка потерялась при гонках loadChart). */
  function destroyChartOnCanvas(canvas) {
    if (!canvas || typeof Chart === 'undefined' || typeof Chart.getChart !== 'function') return;
    const inst = Chart.getChart(canvas);
    if (inst) inst.destroy();
  }

  /** Опции оси Y: линейная или лог (только положительные точки). */
  function chartYScaleConfig(logScale, dataArrays) {
    if (!logScale) {
      return { type: 'linear', ticks: { color: chartTickColor() } };
    }
    const flat = dataArrays.flat().filter((x) => typeof x === 'number' && x > 0);
    if (flat.length < 2) {
      return { type: 'linear', ticks: { color: chartTickColor() } };
    }
    return {
      type: 'logarithmic',
      ticks: { color: chartTickColor() },
      min: Math.min(...flat) * 0.95,
    };
  }

  function bindSettingsToggle() {
    const btn = document.getElementById('settingsToggle');
    const panel = document.getElementById('settingsPanel');
    if (!btn || !panel) return;
    btn.addEventListener('click', () => {
      panel.classList.toggle('hidden');
    });
  }

  /** Кнопки `.help-tip-btn` с `data-help-title` и `data-help` — компактный popover рядом; закрытие: снаружи, Esc, повторный клик по той же «?». */
  let helpTipPop = null;
  let helpTipAnchor = null;

  function hideHelpTip() {
    if (!helpTipPop || !helpTipPop.classList.contains('is-visible')) return;
    helpTipPop.classList.remove('is-visible');
    helpTipPop.style.top = '';
    helpTipPop.style.left = '';
    helpTipAnchor = null;
  }

  function ensureHelpTipPopover() {
    if (helpTipPop) return helpTipPop;
    helpTipPop = document.createElement('div');
    helpTipPop.id = 'helpTipPopover';
    helpTipPop.className = 'help-tip-popover';
    helpTipPop.setAttribute('role', 'tooltip');
    helpTipPop.innerHTML =
      '<div class="help-tip-popover-title"></div><div class="help-tip-popover-body"></div>';
    document.body.appendChild(helpTipPop);
    return helpTipPop;
  }

  function positionHelpTip(anchor) {
    const pop = helpTipPop;
    if (!pop) return;
    const margin = 10;
    const gap = 6;
    pop.style.top = '-9999px';
    pop.style.left = '0';
    void pop.offsetHeight;
    const popR = pop.getBoundingClientRect();
    const anchorR = anchor.getBoundingClientRect();
    let top = anchorR.bottom + gap;
    if (top + popR.height > window.innerHeight - margin) {
      top = anchorR.top - gap - popR.height;
    }
    if (top < margin) top = margin;
    let left = anchorR.left + anchorR.width / 2 - popR.width / 2;
    left = Math.min(Math.max(left, margin), window.innerWidth - popR.width - margin);
    pop.style.top = `${Math.round(top)}px`;
    pop.style.left = `${Math.round(left)}px`;
  }

  function showHelpTip(anchor) {
    const pop = ensureHelpTipPopover();
    const title = anchor.getAttribute('data-help-title') || 'Справка';
    const body = anchor.getAttribute('data-help') || '';
    pop.querySelector('.help-tip-popover-title').textContent = title;
    pop.querySelector('.help-tip-popover-body').textContent = body;
    helpTipAnchor = anchor;
    pop.classList.add('is-visible');
    requestAnimationFrame(() => positionHelpTip(anchor));
  }

  function bindHelpTips() {
    ensureHelpTipPopover();
    document.addEventListener('click', (e) => {
      const btn = e.target.closest('.help-tip-btn');
      if (btn) {
        e.preventDefault();
        e.stopPropagation();
        if (helpTipAnchor === btn && helpTipPop.classList.contains('is-visible')) {
          hideHelpTip();
          return;
        }
        showHelpTip(btn);
        return;
      }
      if (e.target.closest('.help-tip-popover')) return;
      hideHelpTip();
    });
    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') hideHelpTip();
    });
    window.addEventListener('resize', () => {
      if (helpTipAnchor && helpTipPop && helpTipPop.classList.contains('is-visible')) {
        positionHelpTip(helpTipAnchor);
      }
    });
  }

  function bindThemeToggle() {
    const btn = document.getElementById('themeToggle');
    if (btn) btn.addEventListener('click', toggleTheme);
  }

  function initActiveTab(page) {
    document.querySelectorAll('.tabs a[data-tab]').forEach((a) => {
      if (a.getAttribute('data-tab') === page) a.classList.add('is-active');
    });
  }

  function revealChartPanel() {
    const el = document.getElementById('chartPanel');
    if (el) el.classList.remove('chart-panel--hidden');
  }

  function applyQueryToInputs(names) {
    const q = new URLSearchParams(window.location.search);
    names.forEach(({ param, id }) => {
      const v = q.get(param);
      if (v == null || v === '') return;
      const el = document.getElementById(id);
      if (!el) return;
      if (el.type === 'checkbox') {
        el.checked = v === '1' || v === 'true' || v === 'on';
      } else {
        el.value = v;
      }
    });
  }

  document.addEventListener('DOMContentLoaded', () => {
    applyTheme(lsGet('theme', 'dark'));
    readQueryTheme();
    bindThemeToggle();
    bindSettingsToggle();
    bindHelpTips();
  });

  window.SpreadUI = {
    lsGet,
    lsSet,
    applyTheme,
    chartTickColor,
    chartLegendColor,
    chartYScaleConfig,
    destroyChartOnCanvas,
    initActiveTab,
    revealChartPanel,
    applyQueryToInputs,
  };
})();
