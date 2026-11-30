(function () {
  'use strict';
  var isEn = document.documentElement.lang.indexOf('en') === 0;
  var THEME_NAMES = {
    light: ['浅色', 'Light'], dark: ['深色', 'Dark'], cyberpunk: ['赛博朋克', 'Cyberpunk'],
    ocean: ['海洋', 'Ocean'], sunset: ['日落', 'Sunset'], forest: ['森林', 'Forest'],
    midnight: ['午夜', 'Midnight'], dracula: ['德古拉', 'Dracula'], nord: ['北欧', 'Nord'],
    rose: ['玫瑰', 'Rose'], coffee: ['咖啡', 'Coffee'], terminal: ['终端', 'Terminal'],
    pastel: ['柔和', 'Pastel'], synthwave: ['合成波', 'Synthwave']
  };

  // 下拉菜单
  document.querySelectorAll('.dropdown-btn').forEach(function (btn) {
    btn.addEventListener('click', function (e) {
      e.stopPropagation();
      var box = btn.parentElement;
      var wasOpen = box.classList.contains('open');
      document.querySelectorAll('.dropdown').forEach(function (d) { d.classList.remove('open'); });
      if (!wasOpen) box.classList.add('open');
    });
  });
  document.addEventListener('click', function () {
    document.querySelectorAll('.dropdown').forEach(function (d) { d.classList.remove('open'); });
  });
  document.querySelectorAll('#theme-menu .dropdown-item').forEach(function (item) {
    item.addEventListener('click', function () {
      var name = item.getAttribute('data-theme');
      document.documentElement.dataset.theme = name;
      try { localStorage.setItem('hsa-theme', name); } catch (e) {}
      var label = document.getElementById('theme-label');
      if (label) label.textContent = (THEME_NAMES[name] || [name, name])[isEn ? 1 : 0];
      document.querySelectorAll('#theme-menu .dropdown-item').forEach(function (b) {
        b.classList.toggle('active', b.getAttribute('data-theme') === name);
      });
    });
  });
  (function initTheme() {
    var t = document.documentElement.dataset.theme || 'light';
    var label = document.getElementById('theme-label');
    if (label && THEME_NAMES[t]) label.textContent = THEME_NAMES[t][isEn ? 1 : 0];
    var item = document.querySelector('#theme-menu .dropdown-item[data-theme="' + t + '"]');
    if (item) item.classList.add('active');
  })();

  // 移动端侧栏
  var sidebar = document.getElementById('sidebar');
  var overlay = document.getElementById('sidebar-overlay');
  var menuBtn = document.getElementById('menu-btn');
  function closeSidebar() {
    if (sidebar) sidebar.classList.remove('show');
    if (overlay) overlay.classList.remove('show');
  }
  if (menuBtn) menuBtn.addEventListener('click', function (e) {
    e.stopPropagation();
    if (sidebar) sidebar.classList.toggle('show');
    if (overlay) overlay.classList.toggle('show');
  });
  if (overlay) overlay.addEventListener('click', closeSidebar);

  // 网速面板
  if (!document.getElementById('netmon')) return;
  function fmtRate(v) {
    if (v >= 1024) return (v / 1024).toFixed(2) + ' MB/s';
    if (v >= 1) return v.toFixed(1) + ' KB/s';
    return Math.round(v * 1024) + ' B/s';
  }
  function fmtBytes(v) {
    if (v >= 1073741824) return (v / 1073741824).toFixed(2) + ' GB';
    if (v >= 1048576) return (v / 1048576).toFixed(1) + ' MB';
    if (v >= 1024) return (v / 1024).toFixed(1) + ' KB';
    return v + ' B';
  }
  function points(vals, max, close) {
    if (!vals || !vals.length) return '';
    var w = 600, h = 100, step = vals.length > 1 ? w / (vals.length - 1) : w;
    var out = vals.map(function (v, i) {
      return (i * step).toFixed(1) + ',' + (h - Math.min(1, v / max) * h * 0.9).toFixed(1);
    });
    if (close) { out.push(w + ',' + h); out.push('0,' + h); }
    return out.join(' ');
  }
  function setText(id, value) {
    var el = document.getElementById(id);
    if (el) el.textContent = value;
  }
  function renderNet(s) {
    if (!s) return;
    setText('net-down', fmtRate(s.total_rx));
    setText('net-up', fmtRate(s.total_tx));
    setText('net-total-down', fmtBytes(s.total_rx_bytes));
    setText('net-total-up', fmtBytes(s.total_tx_bytes));
    setText('net-time', isEn
      ? 'Updated at ' + s.updated + ', refreshes every 3s'
      : '更新于 ' + s.updated + '，每 3 秒自动刷新');
    var status = document.getElementById('net-status');
    if (status) {
      status.className = 'badge ' + (s.available ? 'success' : 'danger');
      status.textContent = s.available
        ? (isEn ? 'Live' : '实时')
        : (isEn ? 'Counters unavailable' : '无法读取网卡流量');
    }
    var rx = (s.history || []).map(function (p) { return p.rx; });
    var tx = (s.history || []).map(function (p) { return p.tx; });
    var max = Math.max.apply(null, rx.concat(tx).concat([1]));
    setText('spark-down', '');
    setText('spark-up', '');
    var d = document.getElementById('spark-down');
    var u = document.getElementById('spark-up');
    var f = document.getElementById('spark-down-fill');
    if (d) d.setAttribute('points', points(rx, max, false));
    if (u) u.setAttribute('points', points(tx, max, false));
    if (f) f.setAttribute('points', points(rx, max, true));
    var body = document.getElementById('net-ifaces');
    if (body) {
      body.innerHTML = '';
      (s.ifaces || []).forEach(function (i) {
        var tr = document.createElement('tr');
        [[i.name, 'b'], [fmtRate(i.rx_rate), 'ok'], [fmtRate(i.tx_rate), 'accent'],
         [fmtBytes(i.rx_total), 'muted'], [fmtBytes(i.tx_total), 'muted']].forEach(function (pair) {
          var td = document.createElement('td');
          td.className = pair[1];
          td.textContent = pair[0];
          tr.appendChild(td);
        });
        body.appendChild(tr);
      });
    }
  }
  function refresh() {
    fetch('/api/netmon', { credentials: 'same-origin' })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(renderNet)
      .catch(function () {});
  }
  refresh();
  setInterval(refresh, 3000);
})();

// 中继流量面板
(function () {
  if (!document.getElementById('derpmon')) return;
  function fmtRate(v) {
    if (v >= 1024) return (v / 1024).toFixed(2) + ' MB/s';
    if (v >= 1) return v.toFixed(1) + ' KB/s';
    return Math.round(v * 1024) + ' B/s';
  }
  function fmtBytes(v) {
    if (v >= 1073741824) return (v / 1073741824).toFixed(2) + ' GB';
    if (v >= 1048576) return (v / 1048576).toFixed(1) + ' MB';
    if (v >= 1024) return (v / 1024).toFixed(1) + ' KB';
    return v + ' B';
  }
  function points(vals, max) {
    if (!vals || !vals.length) return '';
    var w = 600, h = 100, step = vals.length > 1 ? w / (vals.length - 1) : w;
    return vals.map(function (v, i) {
      return (i * step).toFixed(1) + ',' + (h - Math.min(1, v / max) * h * 0.9).toFixed(1);
    }).join(' ');
  }
  function setText(id, value) {
    var el = document.getElementById(id);
    if (el) el.textContent = value;
  }
  // tpl 按占位符替换文案：data-tpl 里用 __PORTS__ 这类占位，
  // 刷新时把真实值填回去，不用在 JS 里写两套语言。
  function tpl(id, values) {
    var el = document.getElementById(id);
    if (!el) return;
    var t = el.getAttribute('data-tpl') || '';
    values.forEach(function (v) { t = t.replace('__' + v[0] + '__', v[1]); });
    el.textContent = t;
  }
  function renderDerp(s) {
    if (!s) return;
    var body = document.getElementById('derp-body');
    if (body) body.hidden = !s.available;
    var err = document.getElementById('derp-error');
    if (err) err.hidden = !!s.available;
    var status = document.getElementById('derp-status');
    if (status) {
      status.className = 'badge ' + (s.available ? 'success' : 'muted');
      status.textContent = s.available
        ? (isEn ? 'Live' : '实时')
        : (s.unsupported
          ? (isEn ? 'Not supported' : '当前平台暂不支持')
          : (isEn ? 'Unavailable' : '无法读取'));
    }
    if (!s.available) return;
    setText('derp-rx', fmtRate(s.rx_rate));
    setText('derp-tx', fmtRate(s.tx_rate));
    setText('derp-rx-total', fmtBytes(s.rx_bytes));
    setText('derp-tx-total', fmtBytes(s.tx_bytes));
    setText('derp-conns', s.conns);
    tpl('derp-scope', [['PORTS', (s.ports || []).join(', ')], ['PID', s.pid || '-']]);
    tpl('derp-updated', [['T', s.updated || '']]);
    var rx = (s.history || []).map(function (p) { return p.rx; });
    var tx = (s.history || []).map(function (p) { return p.tx; });
    var max = Math.max.apply(null, rx.concat(tx).concat([1]));
    var r = document.getElementById('derp-rx-line');
    var x = document.getElementById('derp-tx-line');
    if (r) r.setAttribute('points', points(rx, max));
    if (x) x.setAttribute('points', points(tx, max));
    var rows = document.getElementById('derp-groups');
    if (rows) {
      rows.innerHTML = '';
      (s.groups || []).forEach(function (g) {
        var tr = document.createElement('tr');
        [[g.label, 'b'], [g.conns, 'small'], [fmtRate(g.rx_rate), 'small ok'],
         [fmtRate(g.tx_rate), 'small accent'], [fmtBytes(g.rx_bytes), 'small muted'],
         [fmtBytes(g.tx_bytes), 'small muted']].forEach(function (pair) {
          var td = document.createElement('td');
          td.className = pair[1];
          td.textContent = pair[0];
          tr.appendChild(td);
        });
        rows.appendChild(tr);
      });
    }
    var empty = document.getElementById('derp-empty');
    if (empty) empty.hidden = (s.groups || []).length > 0;
  }
  function refresh() {
    fetch('/api/derpmon', { credentials: 'same-origin' })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(renderDerp)
      .catch(function () {});
  }
  refresh();
  setInterval(refresh, 3000);
})();

// 配置页：按证书模式显示对应字段
(function () {
  var sel = document.getElementById('tls_mode');
  if (!sel) return;
  function sync() {
    document.querySelectorAll('[data-tls-mode]').forEach(function (el) {
      el.hidden = el.getAttribute('data-tls-mode') !== sel.value;
    });
  }
  sel.addEventListener('change', sync);
  sync();
})();

// 运维页：本机资源、节点状态与告警。数据由 /api/monitor 每 5 秒下发，
// 节点列表本身在服务端每 15 秒采样一次，这里只负责渲染。
(function () {
  var root = document.getElementById('monitor');
  if (!root) return;
  var isEn = document.documentElement.lang.indexOf('en') === 0;
  var cpuThreshold = parseFloat(root.getAttribute('data-cpu')) || 85;
  var memThreshold = parseFloat(root.getAttribute('data-mem')) || 90;
  var rows = document.getElementById('node-rows');
  var routesLabel = rows ? (rows.getAttribute('data-routes') || (isEn ? 'Routes' : '路由')) : '';
  var pendingLabel = rows ? (rows.getAttribute('data-pending') || (isEn ? 'Pending' : '待批')) : '';
  var speedNA = rows ? (rows.getAttribute('data-speed-na') || '') : '';

  function setText(id, v) {
    var el = document.getElementById(id);
    if (el && v !== undefined && v !== null) el.textContent = v;
  }
  function pct(v) { return Math.round(v) + '%'; }
  function level(v, th) { return v >= 97 ? 'danger' : v >= th ? 'warn' : ''; }
  function bar(id, v, th) {
    var el = document.getElementById(id);
    if (!el) return;
    el.style.width = Math.max(0, Math.min(100, v)) + '%';
    el.className = level(v, th);
  }
  function spark(id, vals, max) {
    var el = document.getElementById(id);
    if (!el) return;
    if (!vals || !vals.length) { el.setAttribute('points', ''); return; }
    var w = 600, h = 90, step = vals.length > 1 ? w / (vals.length - 1) : w;
    el.setAttribute('points', vals.map(function (v, i) {
      return (i * step).toFixed(1) + ',' + (h - Math.min(1, v / max) * h * 0.92).toFixed(1);
    }).join(' '));
  }

  function renderHost(h, th) {
    if (!h || !h.available) return;
    setText('host-cpu', pct(h.cpu_percent));
    setText('host-mem', pct(h.mem_percent));
    bar('host-cpu-bar', h.cpu_percent, (th && th.cpu) || cpuThreshold);
    bar('host-mem-bar', h.mem_percent, (th && th.mem) || memThreshold);
    var hist = h.history || [];
    spark('host-spark-cpu', hist.map(function (p) { return p.cpu; }), 100);
    spark('host-spark-mem', hist.map(function (p) { return p.mem; }), 100);
    setText('host-load', h.load_text);
    setText('host-mem-text', h.mem_detail_text);
    setText('host-uptime', h.uptime_text);
    var upd = document.getElementById('host-updated');
    if (upd) {
      var tpl = upd.getAttribute('data-tpl') || '__T__';
      upd.textContent = tpl.replace('__T__', h.updated);
    }
  }

  function cell(text, cls) {
    var td = document.createElement('td');
    if (cls) td.className = cls;
    if (text !== undefined && text !== null) td.textContent = text;
    return td;
  }
  function nodeRow(n) {
    var tr = document.createElement('tr');
    var name = cell(null, 'node-name');
    var b = document.createElement('b');
    b.textContent = n.name || ('#' + n.id);
    name.appendChild(b);
    var id = document.createElement('div');
    id.className = 'muted small';
    id.textContent = '#' + n.id;
    name.appendChild(id);
    tr.appendChild(name);

    tr.appendChild(cell(n.user || '—', 'small'));
    tr.appendChild(cell(n.ips && n.ips.length ? n.ips.join(', ') : '—', 'small mono nowrap'));

    var status = cell(null);
    var badge = document.createElement('span');
    badge.className = 'badge ' + (n.state === 'online' ? 'success' : n.state === 'expired' ? 'danger' : 'muted');
    if (n.state === 'online') {
      var dot = document.createElement('span');
      dot.className = 'dot';
      badge.appendChild(dot);
    }
    badge.appendChild(document.createTextNode(n.state_text || n.state));
    status.appendChild(badge);
    tr.appendChild(status);

    var speed = cell(null, 'small node-speed');
    if (n.speed_avail) {
      var down = document.createElement('span');
      down.className = 'ok';
      down.textContent = '↓ ' + (n.speed_down_text || '—');
      speed.appendChild(down);
      speed.appendChild(document.createElement('br'));
      var up = document.createElement('span');
      up.className = 'accent';
      up.textContent = '↑ ' + (n.speed_up_text || '—');
      speed.appendChild(up);
    } else {
      var na = document.createElement('span');
      na.className = 'muted';
      na.textContent = '—';
      if (speedNA) na.title = speedNA;
      speed.appendChild(na);
    }
    tr.appendChild(speed);

    var seen = cell(n.last_seen_text, 'small node-time');
    var abs = document.createElement('div');
    abs.className = 'muted';
    abs.textContent = n.last_seen_abs;
    seen.appendChild(abs);
    tr.appendChild(seen);

    var client = cell(n.version || '—', 'small node-client');
    var os = document.createElement('div');
    os.className = 'muted';
    os.textContent = n.os_text + ' · ' + n.register_text;
    client.appendChild(os);
    tr.appendChild(client);

    tr.appendChild(cell(n.expiry_text, 'small node-expiry'));

    var tagsRoutes = cell(null, 'small');
    if (n.tags && n.tags.length) {
      tagsRoutes.appendChild(document.createTextNode(n.tags.join(', ')));
      tagsRoutes.appendChild(document.createElement('br'));
    }
    var routes = document.createElement('span');
    routes.className = 'muted';
    routes.textContent = routesLabel + ' ' + n.approved_routes + ' / ' + n.available_routes;
    if (n.pending_routes) {
      routes.textContent += ' · ' + pendingLabel + ' ' + n.pending_routes;
    }
    tagsRoutes.appendChild(routes);
    tr.appendChild(tagsRoutes);
    return tr;
  }

  function renderNodes(n) {
    if (!n) return;
    setText('node-total', n.total);
    setText('node-online', n.online);
    setText('node-offline', n.offline);
    setText('node-expired', n.expired);
    var status = document.getElementById('node-status');
    if (status) {
      status.className = 'badge ' + (n.error ? 'warning' : 'success');
      status.textContent = n.error
        ? (isEn ? 'Unavailable' : '读取失败')
        : (isEn ? 'Sampled every 15s' : '每 15 秒采集');
    }
    var err = document.getElementById('node-error');
    if (err) err.hidden = !n.error;
    if (n.error) {
      var et = document.getElementById('node-error-text');
      if (et) et.textContent = (et.getAttribute('data-tpl') || '__E__').replace('__E__', n.error);
    }
    if (rows) {
      rows.textContent = '';
      (n.nodes || []).forEach(function (item) { rows.appendChild(nodeRow(item)); });
    }
    var table = document.getElementById('node-table');
    var empty = document.getElementById('node-empty');
    var has = n.nodes && n.nodes.length > 0;
    if (table) table.hidden = !has;
    if (empty) empty.hidden = has;
  }

  function renderNodeMeta(n, updated) {
    var el = document.getElementById('node-updated');
    if (el && updated) {
      el.textContent = (el.getAttribute('data-tpl') || '__T__').replace('__T__', updated);
    }
  }

  function renderAlerts(list) {
    var card = document.getElementById('alerts');
    var box = document.getElementById('alert-list');
    if (!card || !box) return;
    var items = list || [];
    box.textContent = '';
    items.forEach(function (a) {
      var item = document.createElement('div');
      item.className = 'alert-item ' + (a.level || 'info');
      var dot = document.createElement('span');
      dot.className = 'dot';
      var text = document.createElement('span');
      text.textContent = a.text;
      item.appendChild(dot);
      item.appendChild(text);
      box.appendChild(item);
    });
    setText('alert-count', items.length);
    card.hidden = items.length === 0;
  }

  function refresh() {
    fetch('/api/monitor', { credentials: 'same-origin' })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (d) {
        if (!d) return;
        renderHost(d.host, d.thresholds);
        renderNodes(d.nodes);
        renderNodeMeta(d.nodes, d.updated);
        renderAlerts(d.alerts);
      })
      .catch(function () {});
  }
  refresh();
  setInterval(refresh, 5000);
})();

// 密钥页：客户端一键接入卡片 + 密钥显示/隐藏。
// server_url 与 key 由服务端注入到 data 属性，命令在这里实时拼装，
// 缺任一项时显示占位提示并禁用复制按钮，避免复制到半截命令。
(function () {
  var card = document.getElementById('join');
  if (!card) return;
  var EYE = '<svg xmlns="http://www.w3.org/2000/svg" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>';
  var EYE_OFF = '<svg xmlns="http://www.w3.org/2000/svg" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9.88 9.88a3 3 0 1 0 4.24 4.24"/><path d="M10.73 5.08A10.43 10.43 0 0 1 12 5c7 0 10 7 10 7a13.16 13.16 0 0 1-1.67 2.68"/><path d="M6.61 6.61A13.53 13.53 0 0 0 2 12s3 7 10 7a9.74 9.74 0 0 0 5.39-1.61"/><line x1="2" y1="2" x2="22" y2="22"/></svg>';

  var state = {
    url: card.getAttribute('data-server-url') || '',
    key: card.getAttribute('data-join-key') || '',
    show: false
  };
  // headscale 列表接口返回的是打码密钥，不能用于接入命令。
  if (state.key.indexOf('***') >= 0) state.key = '';
  var phServer = card.getAttribute('data-ph-server') || '<server_url>';
  var phKey = card.getAttribute('data-ph-key') || '<key>';
  var labelCopy = card.getAttribute('data-label-copy') || 'Copy';
  var labelCopied = card.getAttribute('data-label-copied') || 'Copied';
  var labelShow = card.getAttribute('data-label-show') || 'Show key';
  var labelHide = card.getAttribute('data-label-hide') || 'Hide key';

  var cmdEl = document.getElementById('join-cmd');
  var copyBtn = document.getElementById('join-copy');
  var copyLabel = document.getElementById('join-copy-label');
  var keyValue = document.getElementById('join-key-value');
  var toggle = document.getElementById('join-toggle');

  function mask(v) { return v ? '••••••••••••••••' : ''; }
  function part(text, cls) {
    var el = document.createElement('span');
    el.className = cls;
    el.textContent = text;
    return el;
  }
  function command() {
    if (!state.url || !state.key) return '';
    return 'tailscale up --login-server=' + state.url + ' --authkey=' + state.key;
  }
  function render() {
    if (cmdEl) {
      cmdEl.textContent = '';
      cmdEl.appendChild(document.createTextNode('tailscale up --login-server='));
      cmdEl.appendChild(part(state.url || phServer, state.url ? 'join-part' : 'join-ph'));
      cmdEl.appendChild(document.createTextNode(' --authkey='));
      cmdEl.appendChild(part(state.key ? (state.show ? state.key : mask(state.key)) : phKey, state.key ? 'join-part' : 'join-ph'));
    }
    if (copyBtn) copyBtn.disabled = !command();
    if (keyValue) keyValue.textContent = state.show ? state.key : mask(state.key);
    if (toggle) {
      toggle.innerHTML = state.show ? EYE_OFF : EYE;
      toggle.title = state.show ? labelHide : labelShow;
    }
  }

  function copyText(text, done) {
    function fallback() {
      var ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      try { document.execCommand('copy'); } catch (e) {}
      document.body.removeChild(ta);
      done();
    }
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done, fallback);
    } else {
      fallback();
    }
  }
  function flashCopied(btn, labelEl) {
    if (!labelEl) return;
    labelEl.textContent = labelCopied;
    if (btn) btn.classList.add('copied');
    setTimeout(function () {
      labelEl.textContent = labelCopy;
      if (btn) btn.classList.remove('copied');
    }, 1600);
  }

  if (copyBtn) {
    copyBtn.addEventListener('click', function () {
      var full = command();
      if (!full) return;
      copyText(full, function () { flashCopied(copyBtn, copyLabel); });
    });
  }
  if (toggle) {
    toggle.addEventListener('click', function () {
      state.show = !state.show;
      render();
    });
  }

  // 密钥列表：显示/隐藏、复制、填入命令。
  document.addEventListener('click', function (e) {
    var t = e.target.closest ? e.target.closest('.key-reveal, .key-copy, .key-use') : null;
    if (!t) return;
    var cellEl = t.closest('.key-cell');
    var textEl = cellEl ? cellEl.querySelector('.key-text') : null;
    var key = textEl ? (textEl.getAttribute('data-key') || '') : '';
    if (!key || key.indexOf('***') >= 0) return;
    if (t.classList.contains('key-reveal')) {
      var shown = textEl.classList.toggle('shown');
      textEl.textContent = shown ? key : '••••••••••••';
      t.innerHTML = shown ? EYE_OFF : EYE;
      t.title = shown ? labelHide : labelShow;
    } else if (t.classList.contains('key-copy')) {
      copyText(key, function () {
        t.classList.add('copied');
        setTimeout(function () { t.classList.remove('copied'); }, 1200);
      });
    } else if (t.classList.contains('key-use')) {
      state.key = key;
      state.show = true;
      render();
      card.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  });

  render();
})();

// API key 一次性展示卡片：复制按钮。
(function () {
  var btn = document.getElementById('api-once-copy');
  var src = document.getElementById('api-once-key');
  if (!btn || !src) return;
  var label = document.getElementById('api-once-copy-label');
  var original = label ? label.textContent : '';
  var copied = document.documentElement.lang === 'en' ? 'Copied' : '已复制';
  function done() {
    btn.classList.add('copied');
    if (label) label.textContent = copied;
    setTimeout(function () {
      btn.classList.remove('copied');
      if (label) label.textContent = original;
    }, 1600);
  }
  btn.addEventListener('click', function () {
    var text = src.textContent.trim();
    if (!text) return;
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done, function () { fallbackCopy(text); done(); });
    } else {
      fallbackCopy(text);
      done();
    }
  });
  function fallbackCopy(text) {
    var ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand('copy'); } catch (e) {}
    document.body.removeChild(ta);
  }
})();

// 设置页：IPv6 开关联动网段输入框显隐。
(function () {
  var toggle = document.getElementById('ipv6_enabled');
  var wrap = document.getElementById('prefix-v6-wrap');
  if (!toggle || !wrap) return;
  toggle.addEventListener('change', function () {
    wrap.hidden = !toggle.checked;
    var input = document.getElementById('prefix_v6');
    if (input && toggle.checked) input.focus();
  });
})();

// 网络页：动态行（DNS 服务器 / 搜索域）增删。
(function () {
  document.addEventListener('click', function (e) {
    var add = e.target.closest ? e.target.closest('.row-add') : null;
    var del = e.target.closest ? e.target.closest('.row-del') : null;
    if (add) {
      var wrap = document.getElementById(add.getAttribute('data-target'));
      if (!wrap) return;
      var row = add.closest('.dyn-row');
      var clone = row.cloneNode(true);
      var input = clone.querySelector('input');
      if (input) input.value = '';
      var btn = clone.querySelector('.row-add');
      if (btn) {
        btn.classList.remove('row-add');
        btn.classList.add('row-del');
        btn.innerHTML = '<svg xmlns="http://www.w3.org/2000/svg" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18M6 6l12 12"/></svg>';
      }
      wrap.insertBefore(clone, row);
      if (input) input.focus();
    } else if (del) {
      var r = del.closest('.dyn-row');
      if (r) r.parentNode.removeChild(r);
    }
  });
})();

// 网络页：ACL 规则向导，把规则 JSON 插入编辑框末尾的 acls 数组。
(function () {
  var btn = document.getElementById('acl-add');
  var ta = document.getElementById('acl-editor');
  if (!btn || !ta) return;
  btn.addEventListener('click', function () {
    var src = (document.getElementById('acl-src').value || '').trim() || '*';
    var dst = (document.getElementById('acl-dst').value || '').trim();
    var port = (document.getElementById('acl-port').value || '').trim() || '*';
    if (!dst) {
      document.getElementById('acl-dst').focus();
      return;
    }
    var rule = '{ "action": "accept", "src": ["' + src + '"], "dst": ["' + dst + ':' + port + '"] }';
    var v = ta.value;
    var idx = v.lastIndexOf(']');
    if (idx < 0) {
      ta.value = v + '\n' + rule;
      return;
    }
    var before = v.slice(0, idx).replace(/\s+$/, '');
    var needComma = !/[\[,{]$/.test(before);
    ta.value = before + (needComma ? ',' : '') + '\n    ' + rule + '\n  ' + v.slice(idx);
    ta.focus();
  });
})();

// 设置页：管理界面 HTTPS 开关联动证书区域显隐。
(function () {
  var toggle = document.getElementById('admin-tls-enabled');
  var body = document.getElementById('admin-tls-body');
  if (!toggle || !body) return;
  toggle.addEventListener('change', function () {
    body.hidden = !toggle.checked;
  });
})();

// 通用复制按钮：data-copy-target 指向要复制内容的元素 id，
// 复制成功后按钮文案短暂变成「已复制」，再恢复原文。
(function () {
  function copyText(text, done) {
    function fallback() {
      var ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      try { document.execCommand('copy'); } catch (e) {}
      document.body.removeChild(ta);
      done();
    }
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done, fallback);
    } else {
      fallback();
    }
  }

  var buttons = document.querySelectorAll('[data-copy-target]');
  Array.prototype.forEach.call(buttons, function (btn) {
    var target = document.getElementById(btn.getAttribute('data-copy-target'));
    if (!target) return;
    var labelEl = btn.querySelector('.copy-label');
    var original = labelEl ? labelEl.textContent : '';
    var copied = btn.getAttribute('data-copied') || '✓';

    btn.addEventListener('click', function () {
      var text = (target.textContent || '').trim();
      if (!text) return;
      copyText(text, function () {
        if (!labelEl) return;
        labelEl.textContent = copied;
        btn.classList.add('copied');
        setTimeout(function () {
          labelEl.textContent = original;
          btn.classList.remove('copied');
        }, 1600);
      });
    });
  });
})();

// 确认弹窗：把浏览器原生 confirm() 换成页内模态框。
//
// 原生 confirm() 由浏览器绘制，位置不受控（常常浮在页面顶部），样式也和网页不一致；
// 这里改成固定定位的遮罩 + 居中对话框：位置稳定、跟随 14 套主题，Esc / 点遮罩也能取消。
// 需要确认的表单用 data-confirm="提示语" 声明：HTML 属性会被模板引擎转义，
// 比把提示语塞进 JS 字符串安全（提示语里带单引号也不会把脚本写坏）。
(function () {
  var mask = document.getElementById('hsa-modal');
  if (!mask) return;
  var textEl = document.getElementById('hsa-modal-text');
  var okBtn = document.getElementById('hsa-modal-ok');
  var cancelBtn = document.getElementById('hsa-modal-cancel');
  var resolver = null;
  var lastFocus = null;

  function close(ok) {
    mask.hidden = true;
    var done = resolver;
    resolver = null;
    if (lastFocus && lastFocus.focus) { try { lastFocus.focus(); } catch (e) {} }
    if (done) done(ok);
  }

  function open(message, done) {
    if (textEl) textEl.textContent = message;
    lastFocus = document.activeElement;
    resolver = done;
    mask.hidden = false;
    if (okBtn) okBtn.focus();
  }

  if (okBtn) okBtn.addEventListener('click', function () { close(true); });
  if (cancelBtn) cancelBtn.addEventListener('click', function () { close(false); });
  mask.addEventListener('click', function (e) {
    if (e.target === mask) close(false);
  });
  document.addEventListener('keydown', function (e) {
    if (e.key === 'Escape' && !mask.hidden) close(false);
  });

  // 捕获阶段拦下提交：先弹窗确认，确认通过再真正提交。
  document.addEventListener('submit', function (e) {
    var form = e.target;
    if (!form || typeof form.getAttribute !== 'function') return;
    var message = form.getAttribute('data-confirm');
    if (!message) return;
    if (form.getAttribute('data-hsa-confirmed') === '1') {
      // 已经确认过这一次的提交，放行，别再弹一次。
      form.removeAttribute('data-hsa-confirmed');
      return;
    }
    e.preventDefault();
    open(message, function (ok) {
      if (!ok) return;
      form.setAttribute('data-hsa-confirmed', '1');
      // requestSubmit 会重新走一遍校验；浏览器太老没有它时退回 submit()。
      if (typeof form.requestSubmit === 'function') form.requestSubmit();
      else form.submit();
      // 校验没通过时 submit 事件压根不会触发，标记会留在表单上，
      // 导致下一次提交被误放行、跳过确认弹窗。这里兜底清掉。
      setTimeout(function () { form.removeAttribute('data-hsa-confirmed'); }, 0);
    });
  }, true);
})();

// 表单提交后服务端用 303 重定向回本页，浏览器会把滚动位置重置到顶部——
// 长页面（配置项、运维监控）上点一次按钮就得重新往下翻。
// 提交前记下位置，重定向回来后恢复。
(function () {
  var KEY = 'hsa.scrollY';
  var FLASH_KEY = 'hsa.flashH';

  // 顶部提示条（flash）占文档流高度：它出现或消失都会把下面的正文整体推移。
  // 提交前记下当时提示条占的高度，跳转回来后按「新旧差值」补偿。
  // 只加新提示条的高度是错的：页面上本来就有提示条时（比如刚做完上一个操作）
  // 会多算一次，落点会偏出一个提示条的高度。
  function flashHeight() {
    var flash = document.querySelector('.flash');
    if (!flash) return 0;
    var mb = 0;
    try { mb = parseFloat(window.getComputedStyle(flash).marginBottom) || 0; } catch (e) {}
    return (flash.offsetHeight || 0) + mb;
  }

  document.addEventListener('submit', function (e) {
    // 提交被确认弹窗拦下（preventDefault）时并没有真的提交，别记位置。
    if (e.defaultPrevented) return;
    try {
      sessionStorage.setItem(KEY, String(window.scrollY || 0));
      sessionStorage.setItem(FLASH_KEY, String(flashHeight()));
    } catch (e) {}
  });
  function restore() {
    var v, oldFlash = 0;
    try {
      v = sessionStorage.getItem(KEY);
      oldFlash = parseFloat(sessionStorage.getItem(FLASH_KEY) || '0') || 0;
      sessionStorage.removeItem(KEY);
      sessionStorage.removeItem(FLASH_KEY);
    } catch (e) { return; }
    if (v === null || v === undefined) return;
    var y = parseInt(v, 10);
    if (isNaN(y) || y <= 0) return;
    y += flashHeight() - oldFlash;
    if (y < 0) y = 0;
    window.scrollTo(0, y);
  }
  if (document.readyState === 'complete') restore();
  else window.addEventListener('load', restore);
})();