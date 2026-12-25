/* The server strip: this machine, on every page.
 *
 * It used to be the top of the dashboard, which meant that watching the box
 * while doing anything else — adding a server, reading a tunnel's settings —
 * required leaving the thing you were doing. It is chrome now, rendered once
 * into #strip and repainted from the store, so the meters are wherever you are.
 *
 * Four numbers (.RZ) and one mirrored chart of the two rates (.traffic).
 */

import { $, esc } from '../lib/dom.js';
import { speed } from '../lib/format.js';
import * as store from '../store.js';

/* ---- the server strip ---------------------------------------------------- */
const COLS = 30;

/* One meter: its name, the reading, and what it is of. */
function card(key, label, value, unit, sub, over = false) {
  return `<div class="t4${over ? ' over' : ''}" data-m="${key}">
    <span class="k">${esc(label)}</span>
    <span class="v"><span class="num">${esc(value)}</span><em>${esc(unit)}</em></span>
    <div class="s">${esc(sub)}</div>
  </div>`;
}

/* Anything at 85% or above is written in the warning colour. */
function tile(key, label, percent, sub) {
  return card(key, label, percent.toFixed(0), '%', sub, percent >= 85);
}

/* The last readings of the two rates, so the chart means something between polls. */
const hist = { dn: [], up: [] };
function push(key, v) {
  const a = hist[key];
  a.push(v);
  while (a.length > COLS) a.shift();
  return a;
}

/* One series against the middle line. The newest reading is the right-hand end
   and the line starts where the readings do: nothing is drawn for time nobody
   measured. Each step is eased flat at both ends, so the curve never swings
   past a value that was actually read. */
function series(cls, values, peak, dir) {
  if (values.length < 2) return '';
  const at = v => (50 - dir * (v / peak) * 48).toFixed(2);
  const step = 100 / (COLS - 1);
  const x0 = 100 - (values.length - 1) * step;
  let d = `M${x0.toFixed(2)} ${at(values[0])}`;
  for (let i = 1; i < values.length; i++) {
    const x = x0 + i * step, mid = (x - step / 2).toFixed(2);
    d += ` C${mid} ${at(values[i - 1])} ${mid} ${at(values[i])} ${x.toFixed(2)} ${at(values[i])}`;
  }
  return `<path class="${cls} area" d="${d} L100 50 L${x0.toFixed(2)} 50 Z"/><path class="${cls} line" d="${d}"/>`;
}

/* What is moving right now. Both halves share one scale, the highest reading in
 * the window: the link speed is not something anything here knows. */
function traffic(s) {
  const down = push('dn', Number(s.downBps) || 0), up = push('up', Number(s.upBps) || 0);
  const peak = Math.max(...down, ...up, 1);
  const side = (cls, label, bytesPerSec) => {
    const [n, unit = ''] = speed(bytesPerSec || 0).split(' ');
    return `<span class="tf-side ${cls}" data-m="${cls}"><i></i>${label} <b>${esc(n)}<em>${esc(unit)}</em></b></span>`;
  };
  return `<div class="traffic">
    <div class="tf-head">
      <span class="tf-title">Traffic now</span>
      ${side('dn', 'Download', s.downBps)}
      ${side('up', 'Upload', s.upBps)}
    </div>
    <div class="tf-plot"><svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
      <path class="grid" d="M0 2H100M0 26H100M0 74H100M0 98H100"/><path class="grid zero" d="M0 50H100"/>
      ${series('dn', down, peak, 1)}${series('up', up, peak, -1)}
    </svg></div>
    <div class="s">Peak ${esc(speed(peak))} in the last ${COLS} readings</div>
  </div>`;
}

/* The sizes arrive already formatted — "5.1 GiB", not a count of bytes — so
 * they are printed, not converted. Dividing them by 1024³ is what put "NaN /
 * NaN GB" under Memory and Disk, and comparing one to 0 is what reported a
 * configured swap as "not configured". */
const size = (used, total) => {
  const u = String(used ?? '').trim(), t = String(total ?? '').trim();
  if (!u || !t) return '—';
  const uu = u.split(' ')[1], tu = t.split(' ')[1];
  return uu && uu === tu ? `${u.split(' ')[0]} / ${t}` : `${u} / ${t}`;
};
const hasSize = v => {
  const n = parseFloat(String(v ?? ''));
  return Number.isFinite(n) && n > 0;
};

function serverStrip(s) {
  return `<div class="sectitle"><h3>Server</h3><div class="ln"></div></div>
  <div class="RZ">
    ${tile('cpu', 'Processor', s.cpuPercent, `${s.cpuCores} cores · load ${s.load || '—'}`)}
    ${tile('mem', 'Memory', s.memPercent, size(s.memUsed, s.memTotal))}
    ${tile('dsk', 'Disk', s.diskPercent, size(s.diskUsed, s.diskTotal))}
    ${hasSize(s.swapTotal)
      ? tile('swp', 'Swap', s.swapPercent, size(s.swapUsed, s.swapTotal))
      : tile('swp', 'Swap', 0, 'Not configured')}
  </div>
  ${traffic(s)}`;
}


/* Mounts the strip and keeps it painted. Called once, at boot. */
export function mountStrip() {
  const host = $('#strip');
  if (!host) return;

  const paint = state => {
    if (!state.stats) return;
    host.innerHTML = serverStrip(state.stats);
  };
  store.subscribe(paint);

}
