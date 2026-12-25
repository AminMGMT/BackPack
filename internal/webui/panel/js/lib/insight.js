/* The two cards on Manage that say what is going on and what went wrong:
 *
 *   Diagnosis   what the server recorded — a tunnel down or restarted, heavy
 *               resending, a firewall change — newest first, with the cause it
 *               could work out, or the plain statement that it could not
 *   Report      the same, with the state of every tunnel and the last path
 *               analysis, as a text to read and then copy or save
 *
 * They were Settings sections first. They are things you look at while
 * something is wrong, not things you set, so they sit with the tools.
 */

import { $, esc, copyText, flashCopied } from './dom.js';
import { ago } from './format.js';
import { svg } from './icons.js';
import * as api from '../api.js';
import { oops } from '../ui/toast.js';

const TAG = { down: 'down', up: 'recovered', restart: 'restart', resend: 'resending', firewall: 'firewall', stopped: 'stopped' };
const at = t => new Date(t).toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' });

/* The evidence, without the line that only says the cause again. */
const detail = e => (e.evidence || []).filter(x => x !== e.reason);

function findings(data) {
  const events = data?.events;
  if (!events) return '<div class="ev"><b>Could not be read</b><span>The findings did not load. Reload the page.</span></div>';
  if (!events.length) {
    return `<div class="ev good"><b>Nothing recorded</b><span>No tunnel has gone down, restarted or been hit by a firewall change since this was switched on. ${
      data.firewall ? '' : 'The firewall could not be read here, so changes to it are not watched. '}Findings appear here as they happen.</span></div>`;
  }
  return events.map(e => `<div class="ev ${esc(e.severity || '')}">
    <b>${esc(e.summary)}<span class="tag">${esc(TAG[e.kind] || e.kind)}</span></b>
    <span>${esc(at(e.time))}${e.tunnel ? ' · ' + esc(e.tunnel) : ''}</span>
    ${e.reason ? `<span class="why">${esc(e.reason)}</span>` : ''}
    ${detail(e).map(x => `<span class="evd">${esc(x)}</span>`).join('')}
  </div>`).join('');
}

const asText = events => (events || []).map(e => [
  `${new Date(e.time).toISOString()}  ${e.tunnel ? '[' + e.tunnel + '] ' : ''}${e.summary}`,
  e.reason ? `    cause: ${e.reason}` : '',
  ...detail(e).map(x => `    ${x}`),
].filter(Boolean).join('\n')).join('\n\n');

/* Draws both cards into host and wires them. Returns nothing; the cards read
   their own data. */
export function mountInsight(host) {
  host.innerHTML = `
  <div class="tl-card mg-tool mg-ins" id="mgDiag">
    <div class="mg-h"><span class="ic">${svg('pulse', 'iA')}</span><div><b>Diagnosis</b><small id="dgSum">Reading…</small></div></div>
    <div class="ins-list" id="dgList"></div>
    <div class="ins-bar"><button type="button" class="tl-btn" id="dgCopy">Copy as text</button><button type="button" class="tl-btn ghost" id="dgClear">Clear</button></div>
  </div>
  <div class="tl-card mg-tool mg-ins" id="mgReport">
    <div class="mg-h"><span class="ic">${svg('logs', 'iA')}</span><div><b>Report</b><small>For whoever helps you — nothing is sent from here</small></div></div>
    <pre class="ins-pre" id="rpText">Open to build it.</pre>
    <label class="ins-mask"><input type="checkbox" id="rpMask" checked> hide tunnel names and the host part of addresses</label>
    <div class="ins-bar"><button type="button" class="tl-btn solid" id="rpBuild">Build the report</button>
      <button type="button" class="tl-btn" id="rpCopy" disabled>Copy</button>
      <button type="button" class="tl-btn" id="rpSave" disabled>Save as file</button>
      <button type="button" class="tl-btn ghost" id="rpGh">Report a problem on GitHub</button></div>
  </div>`;

  let data = null, text = '';
  const draw = () => {
    $('#dgList', host).innerHTML = findings(data);
    const n = data?.events?.length;
    $('#dgSum', host).textContent = !data ? 'could not be read'
      : n ? `${n} finding${n === 1 ? '' : 's'} · last ${ago(new Date(data.events[0].time).getTime() / 1000)}` : 'nothing recorded';
  };
  api.diagnosis().then(d => { data = d; draw(); }).catch(() => { data = null; draw(); });

  $('#dgCopy', host).addEventListener('click', e => {
    if (!data?.events?.length) return;
    copyText(asText(data.events));
    flashCopied(e.currentTarget);
  });
  $('#dgClear', host).addEventListener('click', async () => {
    try { await api.diagnosisClear(); data = { events: [], firewall: data?.firewall }; draw(); } catch (e) { oops(e); }
  });

  const out = $('#rpText', host), copy = $('#rpCopy', host), save = $('#rpSave', host);
  $('#rpBuild', host).addEventListener('click', async e => {
    const b = e.currentTarget;
    b.disabled = true;
    out.textContent = 'Reading…';
    try {
      text = (await api.report($('#rpMask', host).checked)).text;
      out.textContent = text;
      copy.disabled = save.disabled = false;
    } catch (err) { text = ''; out.textContent = 'The report could not be built: ' + (err.message || err); }
    b.disabled = false;
  });
  $('#rpMask', host).addEventListener('change', () => {
    text = ''; copy.disabled = save.disabled = true;
    out.textContent = 'Build it again with the new setting.';
  });
  copy.addEventListener('click', e => { if (text) { copyText(text); flashCopied(e.currentTarget); } });
  save.addEventListener('click', () => {
    if (!text) return;
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
    a.download = 'backpack-report.txt';
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 2000);
  });
  $('#rpGh', host).addEventListener('click', () => open('https://github.com/AminMGMT/BackPack/issues', '_blank', 'noopener'));
}
