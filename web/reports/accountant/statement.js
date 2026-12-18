/*
 * Shared renderer for Balance Sheet and Profit & Loss statement pages.
 * Depends on window.CitusReports (reports.js).
 */
(function (global) {
  'use strict';

  function el(id) { return document.getElementById(id); }

  function setupFrame(kind) {
    // theme toggle
    window.toggleTheme = function () {
      var html = document.documentElement;
      var next = html.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
      html.setAttribute('data-theme', next);
      localStorage.setItem('pw-theme', next);
      var sun = el('iconSun'), moon = el('iconMoon');
      if (sun) sun.classList.toggle('hidden', next !== 'dark');
      if (moon) moon.classList.toggle('hidden', next === 'dark');
    };
    var isDark = document.documentElement.getAttribute('data-theme') === 'dark';
    if (el('iconSun')) el('iconSun').classList.toggle('hidden', !isDark);
    if (el('iconMoon')) el('iconMoon').classList.toggle('hidden', isDark);

    var R = global.CitusReports;
    var params = new URLSearchParams(location.search);
    var companyId = params.get('company') || '';
    function withC(href) { return companyId ? href + '?company=' + encodeURIComponent(companyId) : href; }

    // nav links
    var map = {
      'nav-home': companyId ? '../../company.html?company=' + encodeURIComponent(companyId) : '../../dashboard.html',
      'nav-run': withC('../../run-payroll.html'),
      'nav-runSide': withC('../../run-payroll.html'),
      'nav-employees': withC('../../employees.html'),
      'nav-payrules': withC('../../pay-rules.html'),
      'nav-back': withC('index.html')
    };
    Object.keys(map).forEach(function (id) { if (el(id)) el(id).href = map[id]; });
    if (el('taxYear')) el('taxYear').textContent = new Date().getFullYear();

    // auth + company name
    fetch('/api/me', { credentials: 'same-origin' })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (me) {
        if (me && me.authenticated && me.user && el('topbar-avatar'))
          el('topbar-avatar').textContent = me.user.slice(0, 2).toUpperCase();
      })
      .catch(function () {});
    if (companyId) {
      fetch('/api/payroll/companies/' + encodeURIComponent(companyId), { credentials: 'same-origin' })
        .then(function (r) { return r.ok ? r.json() : null; })
        .then(function (c) { if (c && el('companyName')) el('companyName').textContent = c.name || c.legalName || ''; })
        .catch(function () {});
    }

    setupFilters(params);
    setupExportMenu(kind);
    loadAndRender(kind);
  }

  function setupFilters(params) {
    // report period default
    if (el('reportPeriod')) {
      var y = new Date().getFullYear();
      el('reportPeriod').value = 'ytd';
      if (el('dateFrom')) el('dateFrom').valueAsDate = new Date(y, 0, 1);
      if (el('dateTo')) el('dateTo').valueAsDate = new Date();
    }
    // segmented accounting method
    document.querySelectorAll('[data-seg]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        document.querySelectorAll('[data-seg]').forEach(function (b) { b.classList.remove('active'); });
        btn.classList.add('active');
      });
    });
    // Customize / Save As (demo affordances)
    if (el('btnCustomize')) el('btnCustomize').addEventListener('click', function () {
      toast('Customisation is available once the accounting service is connected.');
    });
    if (el('btnSaveAs')) el('btnSaveAs').addEventListener('click', function () {
      toast('Save As is available once the accounting service is connected.');
    });
    if (el('btnLearn')) el('btnLearn').addEventListener('click', function () {
      toast('This report is generated from posted journal entries.');
    });
    if (el('btnRefresh')) el('btnRefresh').addEventListener('click', function () {
      loadAndRender(el('reportRoot').getAttribute('data-kind'));
    });
  }

  function setupExportMenu(kind) {
    var btn = el('exportBtn'), menu = el('exportMenu');
    if (!btn || !menu) return;
    btn.addEventListener('click', function (e) {
      e.stopPropagation();
      menu.classList.toggle('fr-hidden');
    });
    document.addEventListener('click', function () { menu.classList.add('fr-hidden'); });
    menu.querySelectorAll('[data-export]').forEach(function (item) {
      item.addEventListener('click', function (e) {
        e.stopPropagation();
        var R = global.CitusReports;
        var state = el('reportRoot');
        var company = state.getAttribute('data-company') || 'Company';
        var groups = JSON.parse(state.getAttribute('data-groups') || '[]');
        var type = item.getAttribute('data-export');
        var stamp = new Date().toISOString().slice(0, 10);
        if (type === 'csv') R.exportCSV(kind + '-' + stamp + '.csv', company, kind, groups, false);
        else if (type === 'csv-group') R.exportCSV(kind + '-' + stamp + '.csv', company, kind, groups, true);
        else if (type === 'excel') R.exportExcel(kind + '-' + stamp + '.xls', company, kind, groups);
        else if (type === 'excel-group') R.exportExcel(kind + '-' + stamp + '.xls', company, kind, groups);
        else if (type === 'pdf') window.print();
        menu.classList.add('fr-hidden');
      });
    });
  }

  function loadAndRender(kind) {
    if (!kind) return;
    var R = global.CitusReports;
    el('reportRoot').setAttribute('data-kind', kind);
    R.load(kind, function (data) {
      var groups = R.group(kind, data.rows);
      renderSheet(kind, data, groups);
      // Refresh hint (matches screenshot tooltip)
      var hint = el('refreshHint');
      if (hint) {
        hint.textContent = 'Refreshed just now';
        hint.classList.remove('fr-hidden');
      }
    });
  }

  function renderSheet(kind, data, groups) {
    var R = global.CitusReports;
    var title = kind === 'balance-sheet' ? 'Balance Sheet' : 'Profit and Loss';
    var periodLabel;
    if (kind === 'balance-sheet') {
      periodLabel = 'As of ' + formatDate(new Date());
    } else {
      periodLabel = formatDate(new Date(new Date().getFullYear(), 0, 1)) + ' - ' + formatDate(new Date());
    }

    el('sheetCompany').textContent = (data.company || 'COMPANY').toUpperCase();
    el('sheetTitle').textContent = title;
    el('sheetPeriod').textContent = periodLabel;

    // Source banner
    var banner = el('sourceBanner');
    if (data.source === 'demo') {
      banner.classList.remove('fr-hidden');
      var reason = data.note === 'api'
        ? 'Accounting service unavailable' + (data.error ? ' (' + data.error + ')' : '')
        : (data.note === 'company' ? 'No company selected' : 'No company selected');
      banner.innerHTML = '<b>Demo data</b> — ' + reason +
        '. Showing sample figures. Connect the accounting service to see live data.';
    } else {
      banner.classList.add('fr-hidden');
    }

    // Table
    var html = '<table class="fr-table">' +
      '<thead><tr><th class="text-left">Account</th><th class="fr-num">Total</th></tr></thead><tbody>';
    groups.forEach(function (g) {
      html += '<tr class="fr-group" data-group-row="' + g.key + '">' +
        '<td><button class="fr-toggle" data-toggle="' + g.key + '">' +
        '<span class="fr-caret">▾</span><span>' + g.label + '</span></button></td>' +
        '<td></td></tr>';
      g.rows.forEach(function (r) {
        html += '<tr class="fr-row" data-row-group="' + g.key + '">' +
          '<td><div class="fr-account">' +
          (r.code ? '<span class="fr-code">' + escapeHtml(r.code) + '</span>' : '<span class="fr-code"></span>') +
          '<span>' + escapeHtml(r.name || r.computed) + '</span></div></td>' +
          '<td class="fr-num">' + R.fmt(R.amount(r)) + '</td></tr>';
      });
      html += '<tr class="fr-subtotal" data-row-group="' + g.key + '">' +
        '<td class="text-right">' + g.totalLabel + '</td>' +
        '<td class="fr-num">' + R.fmt(g.total) + '</td></tr>';
    });
    html += '</tbody></table>';

    // Grand total for balance sheet / net income line for P&L
    if (kind === 'balance-sheet') {
      html += '<table class="fr-table"><tbody><tr class="fr-total">' +
        '<td class="text-right">Total Assets</td>' +
        '<td class="fr-num" style="width:140px">' + R.fmt(groups[0].total) + '</td></tr>' +
        '<tr class="fr-total"><td class="text-right">Total Liabilities &amp; Equity</td>' +
        '<td class="fr-num">' + R.fmt(groups[1].total + groups[2].total) + '</td></tr></tbody></table>';
    } else {
      var net = groups[0].total - groups[1].total;
      html += '<table class="fr-table"><tbody><tr class="fr-total">' +
        '<td class="text-right">Net Income</td>' +
        '<td class="fr-num" style="width:140px">' + R.fmt(net) + '</td></tr></tbody></table>';
    }

    el('reportTable').innerHTML = html;

    // collapse toggles
    el('reportTable').querySelectorAll('[data-toggle]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        var key = btn.getAttribute('data-toggle');
        var collapsed = false;
        el('reportTable').querySelectorAll('[data-row-group="' + key + '"]').forEach(function (row) {
          row.classList.toggle('fr-hidden');
          collapsed = row.classList.contains('fr-hidden');
        });
        var groupRow = el('reportTable').querySelector('[data-group-row="' + key + '"]');
        if (groupRow) groupRow.classList.toggle('collapsed', collapsed);
      });
    });

    // stash state for export
    var st = el('reportRoot');
    st.setAttribute('data-company', data.company || 'Company');
    st.setAttribute('data-groups', JSON.stringify(groups.map(function (g) {
      return {
        label: g.label, totalLabel: g.totalLabel, total: g.total,
        rows: g.rows.map(function (r) {
          return { code: r.code, name: r.name, total: R.fmt(R.amount(r)) };
        })
      };
    })));
  }

  function formatDate(d) {
    var months = ['January', 'February', 'March', 'April', 'May', 'June',
      'July', 'August', 'September', 'October', 'November', 'December'];
    return months[d.getMonth()] + ' ' + d.getDate() + ', ' + d.getFullYear();
  }

  function escapeHtml(s) {
    return String(s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  var toastTimer;
  function toast(msg) {
    var t = el('toast');
    if (!t) return;
    t.textContent = msg;
    t.classList.remove('fr-hidden');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { t.classList.add('fr-hidden'); }, 2600);
  }

  global.CitusStatement = { setup: setupFrame };
})(window);
