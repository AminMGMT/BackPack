/* The server strip: this machine, on every page.
 *
 * It used to be the top of the dashboard, which meant that watching the box
 * while doing anything else — adding a server, reading a tunnel's settings —
 * required leaving the thing you were doing. It is chrome now, rendered once
 * into #strip and repainted from the store, so the meters are wherever you are.
 *
 * The markup is the approved preview's, class for class: .RZ tiles, .factline.
 */

import { $, esc } from '../lib/dom.js';
import { speed } from '../lib/format.js';
import * as store from '../store.js';

/* ---- the server strip ---------------------------------------------------- */
const COLS = 22;
const MARKS = {
  cpu: '<rect x="6" y="6" width="12" height="12" rx="2.5"/><path d="M9.5 3v3M14.5 3v3M9.5 18v3M14.5 18v3M3 9.5h3M3 14.5h3M18 9.5h3M18 14.5h3"/>',
  mem: '<rect x="3" y="7" width="18" height="10" rx="2"/><path d="M7 10.5v3M12 10.5v3M17 10.5v3"/>',
  dsk: '<ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>',
  swp: '<path d="M4 8h15M15 4l4 4-4 4M20 16H5M9 12l-4 4 4 4"/>',
  dn: '<path d="M12 4v15M6 13l6 6 6-6"/>',
  up: '<path d="M12 20V5M6 11l6-6 6 6"/>',
};

/* The recent readings as one smooth line over its own ground, with a dot on
   the reading now. Each step is eased flat at both ends, so the curve never
   swings past a value that was actually read. */
function spark(key, values, top) {
  const at = v => 38 - Math.max(0, Math.min(1, v / top)) * 34;
  const step = 100 / (values.length - 1);
  let d = `M0 ${at(values[0]).toFixed(2)}`;
  for (let i = 1; i < values.length; i++) {
    const x = i * step, mid = (x - step / 2).toFixed(2);
    d += ` C${mid} ${at(values[i - 1]).toFixed(2)} ${mid} ${at(values[i]).toFixed(2)} ${x.toFixed(2)} ${at(values[i]).toFixed(2)}`;
  }
  const now = at(values[values.length - 1]);
  return `<div class="spark"><svg viewBox="0 0 100 40" preserveAspectRatio="none" aria-hidden="true">
      <defs><linearGradient id="sg-${key}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="s0"/><stop offset="1" class="s1"/></linearGradient></defs>
      <path d="${d} L100 40 L0 40 Z" fill="url(#sg-${key})"/><path class="ln" d="${d}"/>
    </svg><i style="top:${(now / 40 * 100).toFixed(1)}%"></i></div>`;
}

/* One meter: its name, the reading, the last readings, and what it is of. */
function card(key, label, value, unit, line, sub, over = false) {
  return `<div class="t4${over ? ' over' : ''}" data-m="${key}">
    <div class="head6">
      <span class="mark"><svg viewBox="0 0 24 24">${MARKS[key]}</svg></span>
      <span class="k">${esc(label)}</span><span class="trend"></span>
    </div>
    <span class="v"><span class="num">${esc(value)}</span><em>${esc(unit)}</em></span>
    ${line}
    <div class="s">${esc(sub)}</div>
  </div>`;
}

/* Anything at 85% or above turns the card to the warning colour. */
function tile(key, label, percent, sub, history) {
  return card(key, label, percent.toFixed(0), '%',
    spark(key, history || Array(COLS).fill(percent), 100), sub, percent >= 85);
}

/* One short history per meter so the columns mean something between polls. */
const hist = { cpu: [], mem: [], dsk: [], swp: [], dn: [], up: [] };
function push(key, v) {
  const a = hist[key];
  a.push(v);
  while (a.length > COLS) a.shift();
  return Array.from({ length: COLS }, (_, i) => a[i] ?? v);
}

/* What is moving right now. The line is scaled to the highest value in the
 * window rather than to the link speed, which nothing here knows, so a quiet
 * tunnel still draws a readable one. */
function rateTile(key, label, bytesPerSec) {
  const hist = push(key, Number(bytesPerSec) || 0);
  const peak = Math.max(...hist, 1);
  const [n, unit = ''] = speed(bytesPerSec || 0).split(' ');
  return card(key, label, n, unit, spark(key, hist, peak), `peak ${speed(peak)} in the last ${COLS} readings`);
}

function totalsRow(s) {
  return `<div class="RZ rates">
    ${rateTile('dn', 'Download', s.downBps)}
    ${rateTile('up', 'Upload', s.upBps)}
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
    ${tile('cpu', 'Processor', s.cpuPercent, `${s.cpuCores} cores · load ${s.load || '—'}`, push('cpu', s.cpuPercent))}
    ${tile('mem', 'Memory', s.memPercent, size(s.memUsed, s.memTotal), push('mem', s.memPercent))}
    ${tile('dsk', 'Disk', s.diskPercent, size(s.diskUsed, s.diskTotal), push('dsk', s.diskPercent))}
    ${hasSize(s.swapTotal)
      ? tile('swp', 'Swap', s.swapPercent, size(s.swapUsed, s.swapTotal), push('swp', s.swapPercent))
      : tile('swp', 'Swap', 0, 'not configured', push('swp', 0))}
  </div>
  ${totalsRow(s)}`;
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
