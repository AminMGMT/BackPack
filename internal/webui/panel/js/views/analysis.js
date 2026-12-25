/* Path analysis — the step beyond the Connection Test.
 *
 * The Connection Test says which transports survive the route. This says why
 * one that does not, does not: it measures the route to one far end — ping, the
 * tunnel port, other ports on the same address, the packet size, DNS — and
 * reads the measurements together into what kind of interference they look
 * like. The report can be copied, with the addresses' host parts hidden, to
 * send to whoever runs the other end or looks after the panel.
 *
 * Laid out like the Connection Test: what to do on the left, the measurements
 * on the right.
 */

import { $, $$, esc, copyText, flashCopied } from '../lib/dom.js';
import * as api from '../api.js';
import * as store from '../store.js';
import { oops } from '../ui/toast.js';
import { clockSVG } from '../ui/dial.js';

const ICON = {
  play: '<svg viewBox="0 0 24 24"><path d="M7 5l12 7-12 7z"/></svg>',
  again: '<svg viewBox="0 0 24 24"><path d="M3 12a9 9 0 0115.5-6.3L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 01-15.5 6.3L3 16"/><path d="M3 21v-5h5"/></svg>',
  path: '<svg viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><path d="M21 21l-5-5M8 11h2l1.5-3 1.5 5 1-2h1"/></svg>',
};

/* The measurements, in the order the server takes them. */
const STEPS = [['dns', 'DNS'], ['icmp', 'Ping'], ['tcp', 'Tunnel port'], ['ports', 'Other ports'], ['mtu', 'Packet size']];
const TONE = { ok: 'ok', warn: 'wr', bad: 'er', info: 'info', skip: 'sk' };
const WORD = { ok: 'OK', warn: 'Check', bad: 'Failed', info: 'Info', skip: 'Skipped' };
const HEAD = { idle: 'Ready', running: 'Running', done: 'Done' };
const VERDICT = { ok: 'Looks clean', wr: 'Check this', er: 'Problem found' };

/* The far ends this server already has a tunnel to, one row each. */
function targets() {
  const seen = new Set(), out = [];
  for (const t of store.get().tunnels || []) {
    const host = t.role === 'server' ? t.kharejIP : t.iranIP;
    const port = t.tunnelPort || String(t.addr || '').split(':').pop();
    if (!host || !port) continue;
    const key = `${host}:${port}`;
    if (seen.has(key)) continue;
    seen.add(key);
    out.push({ host, port, name: t.name });
  }
  return out;
}

export function analysisView(ctx) {
  const view = $('#view');
  view.innerHTML = `<div class="tl-page pa">
    <div class="sech2 tl-head"><h2>Path analysis</h2><span class="cnt" id="paState">Ready</span><span class="sp"></span></div>
    <div class="ct-duo">
      <section class="tl-card ct-l" id="paLeft"></section>
      <section class="tl-card ct-r">
        <div class="ct-rh"><div class="ct-rt"><b>Measurements</b><small id="paFar"></small></div></div>
        <div class="ct-list" id="paList"></div>
        <div class="ct-rf" id="paFoot" hidden>
          <label class="pa-mask"><input type="checkbox" id="paMask" checked> Hide IPs</label>
          <span class="sp"></span>
          <button class="tl-btn" id="paCopy">Copy report</button>
        </div>
      </section>
    </div>
  </div>`;
  const left = $('#paLeft', view), rows = $('#paList', view), stateEl = $('#paState', view);
  const farEl = $('#paFar', view), foot = $('#paFoot', view), maskBox = $('#paMask', view);

  let timer = null, alive = true;
  let last = { phase: 'idle' };
  let fresh = false;            /* "New analysis" pressed over a finished one */
  let chosen = null;            /* index into the far ends, or -1 for another */
  let typed = { host: '', port: '' };
  let leftSig = '', listSig = '';

  /* ---- left: what to do now ---------------------------------------------- */
  const startPane = list => {
    if (chosen === null || chosen >= list.length) {
      /* The far end the last analysis looked at, when it is one of these. */
      const was = list.findIndex(t => t.host === last.host && t.port === last.port);
      chosen = !list.length ? -1 : was < 0 ? 0 : was;
    }
    const option = (i, name, sub) => `<button type="button" data-i="${i}" class="${chosen === i ? 'on' : ''}" aria-pressed="${chosen === i}">
      <b>${esc(name)}</b><small>${esc(sub)}</small></button>`;
    return `<div class="ct-l-in fade">
      <span class="ct-kick">Far end</span>
      ${list.length ? `<div class="pa-pick">${list.map((t, i) => option(i, t.name, `${t.host}:${t.port}`)).join('')}
        ${option(-1, 'Another address', 'IP or hostname')}</div>` : ''}
      <div class="pa-custom" id="paCustom" ${chosen === -1 ? '' : 'hidden'}>
        <label class="tl-f ct-field"><span>Address</span><input id="paHost" type="text" value="${esc(typed.host)}" placeholder="203.0.113.7" autocomplete="off" spellcheck="false"></label>
        <label class="tl-f ct-field"><span>Port</span><input id="paPort" type="text" inputmode="numeric" value="${esc(typed.port)}" placeholder="443" autocomplete="off"></label>
      </div>
      <span class="sp"></span>
      <button class="tl-btn solid ct-go" id="paRun">${ICON.play}Analyse</button>
    </div>`;
  };

  const runPane = v => `<div class="ct-l-in fade">
    <span class="ct-kick">Measuring</span>
    <div class="ct-clock" id="paClock">${clockSVG()}
      <div class="ck-read"><b id="paCount"></b><small>of ${STEPS.length}</small></div></div>
    <div class="ct-wtitle"><b id="paStep"></b><i class="ct-dots"><i></i><i></i><i></i></i></div>
    <p class="ct-wsub">${esc(v.host)}:${esc(v.port)} · about 30 s</p>
  </div>`;

  const donePane = v => {
    const found = v.report.findings || [];
    const tone = found.some(f => f.severity === 'bad') ? 'er' : found.some(f => f.severity === 'warn') ? 'wr' : 'ok';
    return `<div class="ct-l-in ct-best pa-verdict ${tone}">
      <div class="ct-best-head">
        <span class="ct-medal">${ICON.path}</span>
        <div><span class="badge">Estimate</span><b class="tr">${VERDICT[tone]}</b></div>
      </div>
      ${found.map(f => `<article class="pa-f">
        ${f.severity === 'ok' ? '' : `<b>${esc(f.title)}</b>`}<p>${esc(f.detail)}</p>
        ${f.advice ? `<p class="pa-do">${esc(f.advice)}</p>` : ''}</article>`).join('')}
      <span class="sp"></span>
      <button class="tl-btn solid ct-go" id="paNew">${ICON.again}New analysis</button>
    </div>`;
  };

  const paintLeft = () => {
    const v = last, list = targets();
    const stage = v.phase === 'running' ? 'run' : v.phase === 'done' && v.report && !fresh ? 'done' : 'start';
    const sig = stage === 'start' ? `start:${JSON.stringify(list)}`
      : stage === 'run' ? `run:${v.host}:${v.port}` : `done:${v.report.finished}`;
    if (sig !== leftSig) {
      leftSig = sig;
      left.innerHTML = stage === 'start' ? startPane(list) : stage === 'run' ? runPane(v) : donePane(v);
    }
    if (stage === 'run') {
      const at = Math.min(v.at || 0, STEPS.length);
      $('#paCount', left).textContent = at;
      $('#paStep', left).textContent = at ? STEPS[at - 1][1] : 'Starting';
      $('#paClock', left).style.setProperty('--p', at / STEPS.length);
      const lit = Math.round(60 * at / STEPS.length);
      $$('.ck-ticks line', left).forEach((l, i) => l.classList.toggle('on', i < lit));
    }
  };

  /* ---- right: the measurements ------------------------------------------- */
  const paintList = () => {
    const v = last, done = v.phase === 'done' && v.report && !fresh;
    const running = v.phase === 'running';
    const sig = done ? `done:${v.report.finished}` : running ? `run:${v.at || 0}` : 'idle';
    if (sig === listSig) return;
    listSig = sig;
    const got = new Map(done ? v.report.checks.map(c => [c.id, c]) : []);
    rows.innerHTML = STEPS.map(([id, name], i) => {
      const c = got.get(id);
      if (!c) {
        const tone = running && i === (v.at || 0) - 1 ? 'run' : running && i < (v.at || 0) - 1 ? 'seen' : 'wait';
        return `<div class="pa-row ${tone}"><span class="dot"></span><span class="nm"><b>${name}</b></span></div>`;
      }
      const tone = TONE[c.status] || 'info';
      const head = `<span class="dot"></span><span class="nm"><b>${name}</b><small>${esc(c.summary)}</small></span>
        <span class="st">${WORD[c.status] || ''}</span>`;
      return (c.evidence || []).length
        ? `<details class="pa-check ${tone}"><summary class="pa-row ${tone}">${head}</summary>
            <div class="pa-ev">${c.evidence.map(e => `<code>${esc(e)}</code>`).join('')}</div></details>`
        : `<div class="pa-row ${tone}">${head}</div>`;
    }).join('');
  };

  const draw = v => {
    last = v;
    const phase = v.phase === 'done' && fresh ? 'idle' : v.phase || 'idle';
    stateEl.textContent = HEAD[phase] || 'Ready';
    stateEl.className = 'cnt' + (phase === 'running' ? ' live' : phase === 'done' ? ' ok' : '');
    const done = phase === 'done' && !!v.report;
    foot.hidden = !done;
    farEl.textContent = phase === 'idle' ? '' : [v.isp, v.country].filter(Boolean).join(' · ') || `${v.host}:${v.port}`;
    paintLeft();
    paintList();
  };

  const poll = async () => {
    try {
      const v = await api.pathdiag();
      if (!alive) return;
      draw(v);
      if (v.phase === 'running') timer = setTimeout(poll, 1000);
    } catch (e) { /* the next press asks again */ }
  };

  const run = async () => {
    let host = typed.host.trim(), port = typed.port.trim();
    const list = targets();
    if (chosen >= 0 && list[chosen]) ({ host, port } = list[chosen]);
    try {
      await api.pathdiagStart(host, port);
      fresh = false;
      clearTimeout(timer);
      poll();
    } catch (e) { oops(e); }
  };

  left.addEventListener('click', e => {
    const b = e.target.closest('button');
    if (!b) return;
    if (b.id === 'paRun') run();
    else if (b.id === 'paNew') { fresh = true; draw(last); }
    else if (b.dataset.i !== undefined) {
      chosen = Number(b.dataset.i);
      $$('.pa-pick button', left).forEach(o => {
        o.classList.toggle('on', o === b);
        o.setAttribute('aria-pressed', String(o === b));
      });
      $('#paCustom', left).hidden = chosen !== -1;
    }
  });
  left.addEventListener('input', e => {
    if (e.target.id === 'paHost') typed.host = e.target.value;
    if (e.target.id === 'paPort') typed.port = e.target.value;
  });
  $('#paCopy', view).addEventListener('click', e => {
    copyText(maskBox.checked ? last.textMasked : last.text);
    flashCopied(e.currentTarget);
  });

  draw(last);
  poll();
  /* The far ends arrive with the tunnel list, which may land after the page. */
  const unsubscribe = store.subscribe(() => { if (alive) paintLeft(); });
  ctx.setTeardown?.(() => { alive = false; clearTimeout(timer); unsubscribe?.(); });
}
