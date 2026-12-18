/*
 * Financial reports data adapter.
 * - Primary source: the accounting service API
 *   GET /api/c/{companyID}/reporting/balance-sheet|income-statement?fiscal_year=YYYY
 *   (separate service, default http://localhost:8081, PostgreSQL).
 * - Fallback: bundled demo rows so the UI is always viewable; clearly labelled.
 * Money is kept as decimal strings end-to-end; never parsed into a JS float.
 */
(function (global) {
  'use strict';

  var API_BASE_KEY = 'citus.accountingApiBase';
  var DEFAULT_API_BASE = ''; // same-origin by default; set to http://host:8081 if split
  var STATE_KEY = 'citus.reports.favs';

  var GROUP_DEF = {
    'balance-sheet': [
      { key: 'asset', label: 'Assets', total: 'Total Assets' },
      { key: 'liability', label: 'Liabilities', total: 'Total Liabilities' },
      { key: 'equity', label: 'Equity', total: 'Total Equity' }
    ],
    'income-statement': [
      { key: 'income', label: 'Income', total: 'Total Income' },
      { key: 'expense', label: 'Expenses', total: 'Total Expenses' }
    ]
  };

  // Demo rows mirror the screenshot (AIRSWIFT TECHNOLOGY LIMITED).
  // Each row: [code, name, accountType, debit, credit]. Amount shown = debit - credit.
  var DEMO = {
    'balance-sheet': {
      company: 'AIRSWIFT TECHNOLOGY LIMITED',
      fiscalYear: new Date().getFullYear(),
      rows: [
        ['1110', 'Bank - CAD', 'asset', '27021.50', '0'],
        ['1111', 'Petty Cash - CAD', 'asset', '80.00', '0'],
        ['1200', 'Accounts Receivable - Trade', 'asset', '25800.00', '0'],
        ['1500', 'Equipment', 'asset', '5400.00', '0'],
        ['2100', 'Accounts Payable - Trade', 'liability', '0', '12460.00'],
        ['2200', 'Credit Card Payable', 'liability', '0', '3210.75'],
        ['3100', 'Share Capital', 'equity', '0', '10000.00'],
        ['', 'Unclosed earnings', 'equity', '0', '32630.75']
      ]
    },
    'income-statement': {
      company: 'AIRSWIFT TECHNOLOGY LIMITED',
      fiscalYear: new Date().getFullYear(),
      rows: [
        ['4000', 'Sales', 'income', '0', '1438658.31'],
        ['4100', 'Service fee income', 'income', '0', '13572.40'],
        ['5000', 'Payroll Expenses', 'expense', '96001.12', '0'],
        ['6000', 'Product', 'expense', '138586.76', '0'],
        ['6020', 'Marketing / Development', 'expense', '5825.81', '0'],
        ['6030', 'Subscriptions', 'expense', '1414.30', '0']
      ]
    }
  };

  function apiBase() {
    try { return localStorage.getItem(API_BASE_KEY) || DEFAULT_API_BASE; }
    catch (e) { return DEFAULT_API_BASE; }
  }

  function setApiBase(v) {
    try { localStorage.setItem(API_BASE_KEY, v || ''); } catch (e) {}
  }

  function params() { return new URLSearchParams(location.search); }

  function companyId() {
    return params().get('company') || '';
  }

  // Parse "123.45" into integer cents using string math (no float).
  function toCents(s) {
    if (s === null || s === undefined || s === '') return 0;
    var str = String(s).trim();
    var neg = false;
    if (str.charAt(0) === '-') { neg = true; str = str.slice(1); }
    var parts = str.split('.');
    var whole = parts[0].replace(/,/g, '') || '0';
    var frac = (parts[1] || '');
    while (frac.length < 2) frac += '0';
    frac = frac.slice(0, 2);
    var cents = parseInt(whole, 10) * 100 + parseInt(frac, 10);
    if (isNaN(cents)) cents = 0;
    return neg ? -cents : cents;
  }

  // Format integer cents to "1,234.56" (accounting negative in parentheses).
  function fmt(cents) {
    var neg = cents < 0;
    var v = Math.abs(cents);
    var whole = Math.floor(v / 100);
    var frac = ('0' + (v % 100)).slice(-2);
    var s = String(whole).replace(/\B(?=(\d{3})+(?!\d))/g, ',');
    return (neg ? '(' : '') + s + '.' + frac + (neg ? ')' : '');
  }

  function amount(row) {
    // BalanceRow wire fields are PascalCase (no json tags); tolerate snake/camel too.
    var d = toCents(row.Debit !== undefined ? row.Debit : row.debit);
    var c = toCents(row.Credit !== undefined ? row.Credit : row.credit);
    // Present each account on its natural side: assets/expenses are debit-positive,
    // liabilities/equity/income are credit-positive. This keeps statement figures
    // positive (no misleading parentheses) and matches the screenshot.
    var t = (row.AccountType || row.accountType || row.type || '').toLowerCase();
    var creditNatural = (t === 'liability' || t === 'equity' || t === 'income');
    return creditNatural ? (c - d) : (d - c);
  }

  function normalize(raw) {
    return {
      code: raw.AccountCode || raw.accountCode || raw.code || '',
      name: raw.AccountName || raw.accountName || raw.name || '',
      type: (raw.AccountType || raw.accountType || raw.type || '').toLowerCase(),
      computed: raw.Computed || raw.computed || '',
      debit: raw.Debit !== undefined ? raw.Debit : raw.debit,
      credit: raw.Credit !== undefined ? raw.Credit : raw.credit
    };
  }

  function parseDemo(kind) {
    var d = DEMO[kind];
    return {
      company: d.company,
      fiscalYear: d.fiscalYear,
      rows: d.rows.map(function (r) {
        return normalize({ AccountCode: r[0], AccountName: r[1], AccountType: r[2], Debit: r[3], Credit: r[4] });
      })
    };
  }

  // Returns {source:'api'|'demo', company, fiscalYear, rows, error?}
  function load(kind, cb) {
    var cid = companyId();
    var year = params().get('fiscal_year') || '';
    var base = apiBase().replace(/\/$/, '');
    if (!cid || !base) {
      var demo = parseDemo(kind);
      if (!cid || base) demo.note = 'company';
      cb(Object.assign({ source: 'demo' }, demo));
      return;
    }
    var url = base + '/api/c/' + encodeURIComponent(cid) + '/reporting/' + kind +
      '?fiscal_year=' + encodeURIComponent(year);
    fetch(url, { credentials: 'same-origin' })
      .then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      })
      .then(function (data) {
        var rows = (data || []).map(normalize);
        if (!rows.length) throw new Error('empty');
        cb({
          source: 'api',
          company: params().get('company_name') || cid,
          fiscalYear: year || new Date().getFullYear(),
          rows: rows
        });
      })
      .catch(function (err) {
        var demo = parseDemo(kind);
        demo.note = 'api';
        demo.error = String(err && err.message || err);
        cb(Object.assign({ source: 'demo' }, demo));
      });
  }

  function group(kind, rows) {
    var defs = GROUP_DEF[kind];
    return defs.map(function (def) {
      var items = rows.filter(function (r) { return r.type === def.key; });
      var total = items.reduce(function (sum, r) { return sum + amount(r); }, 0);
      return { key: def.key, label: def.label, totalLabel: def.total, rows: items, total: total };
    });
  }

  function grandTotal(groups) {
    return groups.reduce(function (s, g) { return s + g.total; }, 0);
  }

  /* ---- Favourites ------------------------------------------------------- */
  function favourites() {
    try { return JSON.parse(localStorage.getItem(STATE_KEY) || '[]'); }
    catch (e) { return []; }
  }

  function toggleFavourite(id) {
    var list = favourites();
    var i = list.indexOf(id);
    if (i >= 0) list.splice(i, 1); else list.push(id);
    try { localStorage.setItem(STATE_KEY, JSON.stringify(list)); } catch (e) {}
    return list.indexOf(id) >= 0;
  }

  /* ---- Export helpers -------------------------------------------------- */
  function download(filename, text, mime) {
    var blob = new Blob([text], { type: mime || 'text/plain;charset=utf-8' });
    var a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    setTimeout(function () { URL.revokeObjectURL(a.href); }, 1000);
  }

  function csvCell(v) {
    var s = String(v === null || v === undefined ? '' : v);
    return '"' + s.replace(/"/g, '""') + '"';
  }

  // A row from the rendered sheet already carries a formatted `total` string.
  // A raw BalanceRow carries Debit/Credit. Support both.
  function rowAmount(r) {
    return r.total !== undefined ? String(r.total) : fmt(amount(r));
  }

  function exportCSV(filename, company, kind, groups, withGroups) {
    var lines = [];
    lines.push([csvCell(company), csvCell(kind === 'balance-sheet' ? 'Balance Sheet' : 'Profit and Loss')].join(','));
    lines.push([csvCell('Account'), csvCell('Name'), csvCell('Total')].join(','));
    groups.forEach(function (g) {
      if (withGroups) lines.push([csvCell(g.label), csvCell(''), csvCell('')].join(','));
      g.rows.forEach(function (r) {
        lines.push([csvCell(r.code), csvCell(r.name), csvCell(rowAmount(r))].join(','));
      });
      if (withGroups) lines.push([csvCell(g.totalLabel), csvCell(''), csvCell(fmt(g.total))].join(','));
    });
    download(filename, lines.join('\r\n'), 'text/csv;charset=utf-8');
  }

  function exportExcel(filename, company, kind, groups) {
    var title = kind === 'balance-sheet' ? 'Balance Sheet' : 'Profit and Loss';
    var html = '<html xmlns:o="urn:schemas-microsoft-com:office:office" ' +
      'xmlns:x="urn:schemas-microsoft-com:office:excel"><head><meta charset="utf-8"></head><body>';
    html += '<table border="1"><tr><td colspan="3"><b>' + company + '</b></td></tr>';
    html += '<tr><td colspan="3">' + title + '</td></tr>';
    html += '<tr><th>Account</th><th>Name</th><th>Total</th></tr>';
    groups.forEach(function (g) {
      html += '<tr><td colspan="3"><b>' + g.label + '</b></td></tr>';
      g.rows.forEach(function (r) {
        html += '<tr><td>' + r.code + '</td><td>' + r.name + '</td><td>' + rowAmount(r) + '</td></tr>';
      });
      html += '<tr><td colspan="2"><b>' + g.totalLabel + '</b></td><td><b>' + fmt(g.total) + '</b></td></tr>';
    });
    html += '</table></body></html>';
    download(filename, '﻿' + html, 'application/vnd.ms-excel;charset=utf-8');
  }

  global.CitusReports = {
    load: load,
    group: group,
    grandTotal: grandTotal,
    amount: amount,
    toCents: toCents,
    fmt: fmt,
    companyId: companyId,
    apiBase: apiBase,
    setApiBase: setApiBase,
    favourites: favourites,
    toggleFavourite: toggleFavourite,
    exportCSV: exportCSV,
    exportExcel: exportExcel,
    download: download
  };
})(window);
