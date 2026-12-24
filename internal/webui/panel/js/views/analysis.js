/* Path analysis — the step beyond the Connection Test.
 *
 * The Connection Test says which transports survive the route. This says why
 * one that does not, does not: it measures the route to one far end — ping, the
 * tunnel port, other ports on the same address, the packet size, DNS — and
 * reads the measurements together into what kind of interference they look
 * like. The report can be copied, with the addresses' host parts hidden, to
 * send to whoever runs the other end or looks after the panel.
 */

import { $, esc } from '../lib/dom.js';
import * as api from '../api.js';
import * as store from '../store.js';
import { copyText, flashCopied } from '../lib/dom.js';
import { oops } from '../ui/toast.js';

const MARK = { ok: 'ok', info: 'info', warn: 'warn', bad: 'bad', skip: 'skip' };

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
    out.push({ host, port, label: `${t.name} — ${host}:${port}` });
  }
  return out;
}

const finding = f => `<div class="pa-f ${MARK[f.severity] || 'info'}">
  <b>${esc(f.title)}</b><p>${esc(f.detail)}</p>
  ${f.advice ? `<p class="pa-do"><em>What to do</em> ${esc(f.advice)}</p>` : ''}</div>`;

const check = c => `<div class="pa-c ${MARK[c.status] || 'info'}">
  <i></i><div><b>${esc(c.title)}</b><span>${esc(c.summary)}</span>
  ${(c.evidence || []).map(e => `<code>${esc(e)}</code>`).join('')}</div></div>`;

export function analysisView(ctx) {
  const view = $('#view');
  const list = targets();
  view.innerHTML = `<div class="tl-page pa">
    <div class="sech2 tl-head"><h2>Path analysis</h2><span class="cnt" id="paState" hidden></span><span class="sp"></span></div>
    <p class="tl-sub">Why a route fails, not only whether it does: this measures the way from this server to one far end and says what kind of interference the measurements look like. It is read from outside, so every verdict is what the evidence resembles, not a certainty.</p>
    <section class="tl-card pa-form">
      ${list.length ? `<label>Far end of a tunnel<select id="paPick">${list.map((t, i) =>
        `<option value="${i}">${esc(t.label)}</option>`).join('')}<option value="-1">Another address…</option></select></label>` : ''}
      <div class="pa-custom" id="paCustom" ${list.length ? 'hidden' : ''}>
        <label>Address<input id="paHost" type="text" placeholder="203.0.113.7 or host.example.com" autocomplete="off"></label>
        <label>Port<input id="paPort" type="text" inputmode="numeric" placeholder="443" autocomplete="off"></label>
      </div>
      <button class="tl-btn solid" id="paRun">Analyse</button>
    </section>
    <div id="paBody"></div>
  </div>`;
  const body = $('#paBody', view), stateEl = $('#paState', view), runBtn = $('#paRun', view);
  const pick = $('#paPick', view), custom = $('#paCustom', view);
  let timer = null, alive = true, masked = true;

  pick?.addEventListener('change', () => { custom.hidden = pick.value !== '-1'; });

  const draw = v => {
    stateEl.textContent = v.phase === 'running' ? 'running' : v.phase === 'done' ? 'done' : '';
    stateEl.hidden = !stateEl.textContent;
    stateEl.className = 'cnt' + (v.phase === 'running' ? ' live' : v.phase === 'done' ? ' ok' : '');
    runBtn.disabled = v.phase === 'running';
    if (v.phase === 'running') {
      body.innerHTML = `<section class="tl-card"><b>${esc(v.step || 'Working')}…</b>
        <p class="tl-sub" style="margin:6px 0 0">${esc(v.host)} port ${esc(v.port)} · about half a minute</p></section>`;
    } else if (v.phase === 'done' && v.report) {
      const r = v.report;
      body.innerHTML = `
        ${v.isp ? `<p class="tl-sub">Far end: ${esc(v.isp)}${v.country ? ' · ' + esc(v.country) : ''}</p>` : ''}
        <h3 class="pa-h">What it looks like</h3>
        ${r.findings.map(finding).join('')}
        <h3 class="pa-h">What was measured</h3>
        <section class="tl-card">${r.checks.map(check).join('')}</section>
        <section class="tl-card pa-rep">
          <div class="pa-rh"><b>Report</b>
            <label class="pa-mask"><input type="checkbox" id="paMask" ${masked ? 'checked' : ''}> hide host parts of addresses</label>
            <button class="tl-btn" id="paCopy">Copy</button></div>
          <pre id="paText"></pre>
        </section>`;
      const text = () => (masked ? v.textMasked : v.text);
      $('#paText', body).textContent = text();
      $('#paMask', body).addEventListener('change', e => { masked = e.target.checked; $('#paText', body).textContent = text(); });
      $('#paCopy', body).addEventListener('click', e => { copyText(text()); flashCopied(e.currentTarget); });
    } else {
      body.innerHTML = '';
    }
  };

  const poll = async () => {
    try {
      const v = await api.pathdiag();
      if (!alive) return;
      draw(v);
      if (v.phase === 'running') timer = setTimeout(poll, 1500);
    } catch (e) { /* the next press asks again */ }
  };

  runBtn.addEventListener('click', async () => {
    let host, port;
    if (pick && pick.value !== '-1') ({ host, port } = list[Number(pick.value)]);
    else { host = $('#paHost', view).value.trim(); port = $('#paPort', view).value.trim(); }
    try {
      await api.pathdiagStart(host, port);
      clearTimeout(timer);
      poll();
    } catch (e) { oops(e); }
  });

  poll();
  ctx.setTeardown?.(() => { alive = false; clearTimeout(timer); });
}
