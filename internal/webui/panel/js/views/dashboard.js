/* The dashboard: the server strip, then the fleet.
 *
 * The markup is the approved preview's, class for class — .RZ tiles and .c7
 * cards — so the design is the one that was signed off rather than a redraw of
 * it. What changed is only where the numbers come from.
 *
 * CLI: Manage → Status, and Manage → Manage Tunnels.
 */

import { $, delegate, esc } from '../lib/dom.js';
import { isUp, stateLabel, stateTone, serviceDown } from '../lib/tstate.js';
import { bytes, speed, kindLabel, flagMark } from '../lib/format.js';
import * as store from '../store.js';
import * as api from '../api.js';
import { toast, oops, onFix } from '../ui/toast.js';
import { confirmBox, askBox } from '../ui/confirm.js';
import { addPorts } from '../lib/ports.js';
import { peerAuthPrompt } from '../lib/peerauth.js';
import { pingLine, pingSummary } from '../lib/pingall.js';
import { newIranAddress, addBackupAddress } from '../lib/addresses.js';
import { go } from '../router.js';
import { statsOf, trendText, NEUTRAL_PCT } from '../lib/trend.js';
import { svg } from '../lib/icons.js';

/* Only a server end that carries forwarded ports over a reverse transport has
 * a list to add to. A direct tunnel keeps its ports on another form. */
function canAddPort(t) {
  return !!t.quotaSettable && t.role === 'server' && t.direction !== 'direct';
}

/* The kharej end of a reverse tunnel is the one that dials the Iran server, so
 * it is the one with an address to change and a list of backups to add to. */
function canChangeIran(t) {
  return t.role === 'client' && t.direction !== 'direct' && !!t.addr;
}

/* ---- the tunnel card ------------------------------------------------------
 *
 * One tunnel to a row, three columns: which tunnel it is, how it is doing now,
 * and how the last day went. Where the page is too narrow for three, the same
 * three stack, with nothing left out.
 */

/* Which view each card is in. Kept out here because a card is rebuilt whenever
   its data changes, and a toggle that reset itself every few seconds would be
   a toggle nobody could use. */
const cardView = new Map();   // name -> 'curve' | 'bars'

/* Which window each card draws, kept out here for the same reason: a card is
   rebuilt whenever any figure on it changes, so a choice held in the markup
   would be lost within seconds of being made. */
const cardPeriod = new Map(); // name -> period key

/* The windows a card can draw.
 *
 * `live` is the rate history the panel already holds — the engine writes a
 * metrics snapshot every 30 seconds and seriesOf takes the last 24 of them, so
 * it is about twelve minutes. Everything longer is the history the monitor
 * writes, and it is fetched only when it is asked for: the dashboard polls
 * every six seconds, and putting a per-tunnel history request on that path
 * would be one fetch per tunnel per poll for a figure nobody had asked to see.
 *
 * The unit changes with the window, and has to. live and 24h are rates — what
 * the tunnel was carrying at that moment. The day windows are totals, because
 * a total is what an hourly bucket adds up to; drawing them as a rate would
 * put a per-day number on an axis that means per-second. */
const PERIODS = [
  { key: 'live', label: 'Live',          unit: 'rate',  note: 'Last ~12 minutes' },
  { key: '24h',  label: 'Past 24 hours', unit: 'rate',  note: 'Speed, 5-minute samples' },
  { key: '7d',   label: 'Past 7 days',   unit: 'total', note: 'Total per day', days: 7 },
  { key: '30d',  label: 'Past 30 days',  unit: 'total', note: 'Total per day', days: 30 },
];

const periodOf = name =>
  PERIODS.find(p => p.key === cardPeriod.get(name)) || PERIODS[0];

/* Fetched history, per tunnel and window. The store behind it moves every five
   minutes, so a reading kept for one is fresh by definition and a card that is
   left open does not re-ask on every repaint. */
const HIST_TTL = 5 * 60 * 1000;
const histCache = new Map(); // `${name}|${key}` -> { at, points }

const point = (t, i, o) => ({ t, in: i || 0, out: o || 0, v: (i || 0) + (o || 0) });

async function loadPeriod(name, key) {
  const p = PERIODS.find(x => x.key === key);
  if (!p || p.unit === undefined || key === 'live') return;
  const ck = name + '|' + key;
  const got = histCache.get(ck);
  if (got && Date.now() - got.at < HIST_TTL) return;

  const data = await api.history(name, p.days);
  /* Nothing sampled yet is not an error — the monitor writes the first points
     five minutes after it starts. An empty series is cached so the card stops
     asking, and the card falls back to the live window. */
  const points = data.collecting ? []
    : p.unit === 'rate'
      ? (data.series || []).map(s => point(s.t, s.in, s.out))
      : (data.days || []).map((d, i) => point(i, d.in, d.out));
  histCache.set(ck, { at: Date.now(), points });
}

/* Rates are quoted in bits the way a link is sold; totals are bytes the way a
   quota is. The window decides which, so the figures over the chart and the
   chart can never disagree about what they are counting. */
const fmtOf = name => (periodOf(name).unit === 'total' ? bytes : speed);

/* The series a card draws: what the tunnel was carrying across the chosen
   window. A window whose history has not arrived — or has nothing in it yet —
   falls back to the live samples rather than blanking the chart, because an
   empty card says less than a short one. */
function seriesOf(t) {
  const p = periodOf(t.name);
  if (p.key !== 'live') {
    const got = histCache.get(t.name + '|' + p.key);
    if (got && got.points.length >= 2) return got.points;
  }
  return (t.rates || []).slice(-24).map(r => point(r.t, r.in, r.out));
}

/* Whether what is on screen is the window that was asked for. The control says
   so when it is not, so a card showing twelve minutes under a heading that
   says thirty days is never left to be read as thirty days. */
function periodReady(t) {
  const p = periodOf(t.name);
  if (p.key === 'live') return true;
  const got = histCache.get(t.name + '|' + p.key);
  return !!(got && got.points.length >= 2);
}

/* Download in the tunnel's state colour, upload in the text colour over it.
   The colour is the state and nothing else: green connected, red offline,
   plain while stopped or still trying. */
const CHART_W = 340, CHART_H = 100;
function chartSVG(series, view, id) {
  if (series.length < 2) return '';
  const max = Math.max(...series.map(p => Math.max(p.in, p.out)), 1);
  const y = v => CHART_H - 2 - (v / max) * (CHART_H - 8);

  if (view === 'bars') {
    const slot = CHART_W / series.length;
    const bw = Math.max(2, slot * 0.64);
    const bar = (i, v, cls, fill) => {
      const top = y(v);
      return `<rect class="${cls}" x="${(slot * i + (slot - bw) / 2).toFixed(1)}" y="${top.toFixed(1)}" ` +
             `width="${bw.toFixed(1)}" height="${(CHART_H - top).toFixed(1)}" rx="2" fill="${fill}"/>`;
    };
    return series.map((p, i) => bar(i, p.in, 'dn', 'var(--mc)') + bar(i, p.out, 'up', 'var(--tx)')).join('');
  }
  const step = CHART_W / (series.length - 1);
  const at = (p, i, v) => `${(i * step).toFixed(1)} ${y(v).toFixed(1)}`;
  const line = series.map((p, i) => `${i ? 'L' : 'M'}${at(p, i, p.in)}`).join(' ');
  return `<defs><linearGradient id="${id}" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%" stop-color="var(--mc)" stop-opacity=".24"/>
      <stop offset="100%" stop-color="var(--mc)" stop-opacity="0"/></linearGradient></defs>` +
    `<path d="${line} L${CHART_W} ${CHART_H} L0 ${CHART_H} Z" fill="url(#${id})"/>` +
    `<path d="${line}" fill="none" stroke="var(--mc)" stroke-width="2" ` +
    `stroke-linecap="round" stroke-linejoin="round" vector-effect="non-scaling-stroke"/>` +
    `<polyline class="upline" points="${series.map((p, i) => at(p, i, p.out)).join(' ')}" vector-effect="non-scaling-stroke"/>`;
}

function chartHTML(t, idx) {
  const series = seriesOf(t);
  if (series.length < 2) return '<span class="wait">Collecting the first readings…</span>';
  return `<svg class="mchart" viewBox="0 0 ${CHART_W} ${CHART_H}" preserveAspectRatio="none" aria-hidden="true">${
    chartSVG(series, cardView.get(t.name) || 'bars', 'L' + idx)}</svg>`;
}

const RELAY_SVG = `<svg class="x" viewBox="0 0 24 24"><rect x="4" y="8" width="16" height="11" rx="3"/>
<path d="M12 4v4"/><circle cx="12" cy="3" r="1.4"/><path d="M9 13.5h.01M15 13.5h.01"/></svg>`;

/* The direction the window moved, end to end. Three states rather than two:
   a reading that barely moved is flat, and an arrow that commits to up or down
   on a half-percent drift is noise wearing the clothes of a measurement. */
const TREND = {
  up:   `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 19V5"/><path d="M5 12l7-7 7 7"/></svg>`,
  down: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14"/><path d="M5 12l7 7 7-7"/></svg>`,
  flat: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12h14"/><path d="M12 5l7 7-7 7"/></svg>`,
};
const CHEV = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg>`;

function trendHTML(st, unit) {
  if (!st) return '';
  const flat = Math.abs(st.pct) < NEUTRAL_PCT;
  const icon = flat ? TREND.flat : st.net >= 0 ? TREND.up : TREND.down;
  return `${icon}${trendText(st, unit)}`;
}

/* What the window reached and what it averaged; the lowest is in the title. */
function peakHTML(t) {
  const st = statsOf(seriesOf(t).map(p => p.v));
  if (!st) return '';
  const fmt = fmtOf(t.name);
  return `<span title="Lowest ${esc(fmt(st.low))}">peak <b>${esc(fmt(st.peak))}</b> · avg <b>${esc(fmt(st.avg))}</b></span>`;
}

/* The last reading of each direction, whatever window the chart covers. */
function nowHTML(t) {
  const r = (t.rates || [])[(t.rates || []).length - 1] || {};
  return `<span class="d"><i></i>↓ <b>${esc(speed(r.in || 0))}</b></span><span class="u"><i></i>↑ <b>${esc(speed(r.out || 0))}</b></span>`;
}

const VIEW = {
  curve: `<svg class="iB" viewBox="0 0 24 24"><path d="M3 17c4-1 5-9 9-9s5 5 9 4"/></svg>`,
  bars:  `<svg class="iB" viewBox="0 0 24 24"><rect x="4" y="12" width="3.4" height="8" rx="1"/><rect x="10.3" y="7" width="3.4" height="13" rx="1"/><rect x="16.6" y="14" width="3.4" height="6" rx="1"/></svg>`,
};

const BTN = {
  edit:  `<svg class="iA" viewBox="0 0 24 24"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 013 3L7 19l-4 1 1-4z"/></svg>`,
  logs:  `<svg class="iA" viewBox="0 0 24 24"><path d="M8 3H6a2 2 0 00-2 2v14a2 2 0 002 2h9a2 2 0 002-2v-2"/><path d="M16 3h4v4"/><path d="M9 8h5M9 12h6M9 16h4"/></svg>`,
  chart: `<svg class="iA" viewBox="0 0 24 24"><path d="M3 20h18"/><path d="M6 16l4-5 3.5 3L20 6"/></svg>`,
  more:  `<svg class="iA" viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.4"/><circle cx="12" cy="12" r="1.4"/><circle cx="19" cy="12" r="1.4"/></svg>`,
};

/* The chips: what the tunnel is, then what is switched on for it. */
function certChip(t) {
  if (t.certType === 'letsencrypt') return `<span class="s" title="${esc(t.certDomain || '')}">Let's Encrypt</span>`;
  if (t.certType !== 'self-signed') return '';
  if (!t.certExpiry) return '<span class="s">TLS self-signed</span>';
  const days = Math.floor((Date.parse(t.certExpiry) - Date.now()) / 86400000);
  return `<span class="s${days < 14 ? ' bad' : ''}" title="Self-signed certificate, until ${esc(t.certExpiry)}">` +
         `${days < 0 ? 'TLS expired' : `TLS ${days}d`}</span>`;
}

function chipsHTML(t) {
  const dir = t.direction === 'direct' ? 'Direct' : 'Reverse';
  // naive is shown by its name in the menus, Native.
  const carrier = ({ naive: 'native' }[t.carrier] || t.carrier || t.transport || '').toUpperCase();
  // ports arrives as one ", "-joined string. Just the numbers: "port :8080"
  // said the word, the colon and then the thing.
  const ports = String(t.ports || '').split(',')
    .map(p => p.trim()).filter(Boolean)
    .map(p => p.split('=')[0]).join(', ');
  const backups = (t.fallbackAddrs || []).length;
  return `<span>${dir}</span><span>${esc(carrier)}</span>` +
    (t.preset ? `<span class="pr" title="Performance preset">${esc(t.preset)}</span>` : '') +
    (ports ? `<span class="q" title="Forwarded ports">${esc(ports)}</span>` : '') +
    certChip(t) +
    (t.peerAuth ? '<span class="s" title="Strict peer authentication">Peer auth</span>' : '') +
    (t.proxyProtocol ? '<span class="s" title="PROXY protocol">PROXY</span>' : '') +
    (t.loadBalance ? '<span class="s">Load balance</span>' : '') +
    (backups ? `<span class="s" title="${esc(t.fallbackAddrs.join(', '))}">+${backups} backup</span>` : '') +
    (t.botRelay ? `<span class="s relay" title="Bot Relay">${RELAY_SVG}</span>` : '') +
    (t.node ? `<span class="s" title="The other end is on this server">⇄ ${esc(t.node)}</span>` : '');
}

/* host and port of "1.2.3.4:443" or "[2a01::1]:443" — split at the last colon,
   since an IPv6 address is full of them. */
function splitAddr(addr) {
  const a = String(addr || '');
  const i = a.lastIndexOf(':');
  if (i < 0 || (a.includes(']') && a.lastIndexOf(']') > i)) return [a.replace(/[[\]]/g, ''), ''];
  return [a.slice(0, i).replace(/[[\]]/g, ''), a.slice(i + 1)];
}

/* Both ends, each under its own name, the tunnel's port on the one that
   listens: Iran on a reverse tunnel, kharej on a direct one. */
function endsHTML(t) {
  const [fallbackIP, port] = splitAddr(t.addr);
  const pt = /^(ip6)?gre$/i.test(t.carrier || '') ? 'GRE'
    : (port || t.tunnelPort) ? ':' + (port || t.tunnelPort) : '';
  const box = (name, ip, extra) =>
    `<div><small>${name}</small><b title="${esc(ip || '')}">${esc(ip || '—')}${extra ? `<em>${esc(extra)}</em>` : ''}</b></div>`;
  if (!t.iranIP && !t.kharejIP) return box('Address', fallbackIP, pt);
  const listens = t.direction === 'direct' ? 'Kharej' : 'Iran';
  return box('Iran', t.iranIP, listens === 'Iran' ? pt : '') +
    '<span class="wire"></span>' +
    box('Kharej', t.kharejIP, listens === 'Kharej' ? pt : '');
}

const whereHTML = t => {
  /* The address is the fallback, not a dash. A location comes from a lookup
     that can fail, and the one thing this card can always say about the far
     end is where it is. */
  const where = [t.peerLocation, t.peerISP].filter(Boolean).join(' · ') || splitAddr(t.addr)[0] || '—';
  return esc(where) + (t.uptime && isUp(t) ? ` · up ${esc(t.uptime)}` : '');
};

/* The four readings of the path. A dash is "not measured", never a zero. */
function tilesHTML(t) {
  const num = v => (v < 10 ? v.toFixed(1) : String(Math.round(v)));
  const tile = (name, value, unit, bad, title) =>
    `<div class="tile${bad ? ' bad' : ''}${value === null ? ' none' : ''}" title="${esc(title)}">` +
    `<small>${name}</small><b>${value === null ? '—' : value}<em>${unit}</em></b></div>`;
  const hasPing = t.ping !== undefined && t.ping >= 0;
  const jit = typeof t.jitterMs === 'number' ? t.jitterMs : null;
  const loss = typeof t.lossPct === 'number' ? t.lossPct : null;
  const r = t.resent && typeof t.resent.percent === 'number' ? t.resent : null;
  return tile('Ping', hasPing ? t.ping : null, 'ms', hasPing && t.ping > 250, hasPing ? 'Round trip to the far end' : 'No ping') +
    tile('Jitter', jit === null ? null : num(jit), 'ms', jit > 30, 'How much the round trip moves') +
    tile('Loss', loss === null ? null : num(loss), '%', loss > 2, 'Probes of the far end that got no answer') +
    tile('Resent', r ? (r.percent < 10 ? r.percent.toFixed(2) : r.percent.toFixed(1)) : null, '%', r && r.percent > 2,
      !r ? 'Not enough sent to say' : (r.source === 'kcp' ? 'KCP resends and losses' : 'Resent segments since first watched') +
        (r.bytes ? ` · ${bytes(r.bytes)}` : ''));
}

/* Availability, rounded down: 99.96 must not read as a clean 100. */
const share = v => (v >= 100 ? '100' : (Math.floor(v * 10) / 10).toFixed(1));
const MARKS = { u: 'ok', p: 'wr', d: 'er', '-': '' };

function availHTML(t) {
  const d = t.day;
  const marks = d ? d.marks : '-'.repeat(48);
  const bits = [];
  if (d && typeof d.up24 === 'number') bits.push(`<span class="${d.up24 < 99 ? 'bad' : ''}">24h <b>${share(d.up24)}%</b></span>`);
  if (d && typeof d.up7 === 'number') bits.push(`<span class="${d.up7 < 99 ? 'bad' : ''}">7d <b>${share(d.up7)}%</b></span>`);
  if (d) bits.push(`<span><b>${d.drops}</b> drop${d.drops === 1 ? '' : 's'}</span>`);
  return `<div class="lbl"><span>Availability</span><span class="r">${bits.join(' · ') || 'first reading within 5 minutes'}</span></div>` +
    `<div class="strip" title="The last 24 hours, a mark for each half hour">${
      [...marks].map(m => `<i class="${MARKS[m] || ''}"></i>`).join('')}</div>`;
}

function ago(seconds) {
  const s = Math.max(0, Date.now() / 1000 - seconds);
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  return `${Math.floor(s / 86400)}d ago`;
}

/* The newest thing the diagnosis recorded about this tunnel, unless something
   is wrong with it now, which is said in its place. */
function eventHTML(t) {
  /* The far service not answering is the one failure where every other reading
     on the card is green and correct. A config v2.0.0 left unable to start — a
     [direct] stream tunnel, or a udp or quic carrier — is said in the engine's
     words, so "Stopped" is not read as something Start will fix. */
  const wrong = t.unrunnable || (serviceDown(t) ? t.serviceDown : '');
  if (wrong) return `<div class="nosvc">${esc(wrong)}</div>`;
  const e = t.last;
  if (!e) return '<div class="ev quiet"><i></i><span>Nothing recorded this week.</span></div>';
  const text = e.summary + (e.reason ? ` — ${e.reason}` : '');
  return `<div class="ev ${esc(e.severity)}" title="${esc(text)}"><i></i><span><b>${ago(e.t)}</b> · ${esc(text)}</span></div>`;
}

/* The figures that are only there when the tunnel has them. */
function factsHTML(t) {
  const rows = [];
  const add = (k, v, title) => rows.push(`<span${title ? ` title="${esc(title)}"` : ''}><em>${k}</em><b>${esc(v)}</b></span>`);
  if (t.day) add('Today', bytes(t.day.today), 'Carried since midnight, server time');
  if (!t.quotaSettable) add('Total', bytes(t.totalBytes || 0));
  if (t.pool) add('Pool', `${t.pool.live} / ${t.pool.target}`, 'Connections held open, of the number wanted');
  if (t.role === 'server' || t.maxConnections || t.bandwidthMbps) {
    add('Max conn', t.maxConnections || '∞');
    add('Speed limit', t.bandwidthMbps ? `${t.bandwidthMbps} Mb/s` : '∞');
  }
  if (t.heapBytes) add('Memory', bytes(t.heapBytes), 'Held by the tunnel process');
  if (t.openFiles) add('Open files', t.openFiles, 'Sockets and files the tunnel process has open');
  if (t.kcp) {
    add('FEC fixed', t.kcp.fec_recovered, 'Packets rebuilt from parity instead of waited for');
    add('Lost', t.kcp.lost, 'Segments KCP concluded never arrived');
    add('Duplicate', t.kcp.duplicated, 'Segments that arrived more than once');
  }
  return rows.join('');
}

const totHTML = t => `<i>↓</i>${esc(bytes(t.inBytes || 0))}<i>↑</i>${esc(bytes(t.outBytes || 0))}`;

const toneDot = t => {
  const tone = stateTone(t);
  return tone === 'off' ? 'dot off' : (tone === 'warn' || t.kcpLossPercent > 2 ? 'dot wr' : 'dot');
};

function card(t, idx) {
  const series = seriesOf(t);
  const st = statsOf(series.map(p => p.v));
  const view = cardView.get(t.name) || 'bars';
  const per = periodOf(t.name);

  return `<div class="c7 ${isUp(t) ? '' : 'off'} st-${esc(t.state || 'unknown')}" data-name="${esc(t.name)}">
<div class="col who">
  <div class="hd">
    <div class="fl">${flagMark(t)}</div>
    <div class="id"><b>${esc(t.name)}</b><small>${whereHTML(t)}</small></div>
    <span class="stt"><span class="${toneDot(t)}"></span>${stateLabel(t)}</span>
  </div>
  <div class="kind">${chipsHTML(t)}</div>

  <div class="ends">${endsHTML(t)}</div>
</div>

<div class="col live">
  <div class="tiles">${tilesHTML(t)}</div>
  <div class="rate">
    <span class="now">${nowHTML(t)}</span>
    ${st ? `<div class="vw" role="group" aria-label="Chart shape">
      <button data-view="curve" class="${view === 'curve' ? 'on' : ''}" title="Line">${VIEW.curve}</button>
      <button data-view="bars"  class="${view === 'bars'  ? 'on' : ''}" title="Bars">${VIEW.bars}</button>
    </div>
    <button type="button" class="per" data-per-open aria-haspopup="true"
      title="What the chart covers">${esc(per.label)}${CHEV}</button>
    <div class="permenu">
      <i>Chart window</i>
      ${PERIODS.map(o => `<button data-per="${o.key}" class="${o.key === per.key ? 'on' : ''}"
        title="${esc(o.note)}">${esc(o.label)}</button>`).join('')}
    </div>` : ''}
  </div>
  <div class="chart">${chartHTML(t, idx)}</div>
  <div class="under">
    <span class="peaks">${peakHTML(t)}</span>
    <span class="trend" title="Change across the window drawn">${trendHTML(st, per.unit)}</span>
  </div>
</div>

<div class="col day">
  <div class="avail">${availHTML(t)}</div>
  <div class="slot">
    <div class="evbox">${eventHTML(t)}</div>
    <div class="kv">${factsHTML(t)}</div>
  </div>
  <div class="mfoot">${t.quotaSettable ? quotaMeter(t) : ''}</div>
  <div class="foot">
    <span class="tot">${totHTML(t)}</span>
    <span class="sp2"></span>
    <button class="btn" data-act="edit"   title="Edit">${BTN.edit}</button>
    <button class="btn" data-act="logs"   title="Logs">${BTN.logs}</button>
    <button class="btn" data-act="detail" title="Metrics">${BTN.chart}</button>
    <button class="btn" data-act="more"   title="Start, stop, restart, delete">${BTN.more}</button>
  </div>
</div>

<div class="card-more">
  <button data-do="start"><span>${svg('play')}</span>Start</button>
  <button data-do="stop"><span>${svg('stop')}</span>Stop</button>
  <button data-do="restart"><span>${svg('restart')}</span>Restart</button>
  ${canAddPort(t) ? `<button data-do="addport"><span>${svg('plus')}</span>Add port…</button>` : ''}
  ${t.peerAuthable ? `<button data-do="peerauth"><span>${svg('link')}</span>Strict peer auth: ${t.peerAuth ? 'on' : 'off'}…</button>` : ''}
  ${canChangeIran(t) ? `<button data-do="iranaddr"><span>${svg('link')}</span>Change Iran address…</button>
  <button data-do="backupaddr"><span>${svg('plus')}</span>Add backup Iran address…</button>` : ''}
  <div class="sep2"></div>
  <!-- Offered only while the other end is unknown. Everything the fleet does
       for a tunnel is gated on knowing where that end lives, and a tunnel not
       built through the fleet has never had a way to say. -->
  <!-- The line that builds the other end, as the menu prints it. -->
  <button data-do="share"><span>${svg('link')}</span>Setup link…</button>
  ${t.node
    ? `<button data-do="unlink"><span>${svg('link')}</span>Unlink from ${esc(t.node)}</button>`
    : `<button data-do="adopt"><span>${svg('link')}</span>Link to a server…</button>`}
  <div class="sep2"></div>
  <button class="danger" data-do="delete"><span>${svg('trash')}</span>Delete</button>
</div>
</div>`;
}

/* The chart moves on every poll and the rest of the card does not, so it is
   redrawn into the box that is already there. Rebuilding the card for it would
   restart the entrance animation four times a minute — the fault the signature
   exists to avoid. */
function updateSpark(el, t, idx) {
  const box = el.querySelector('.chart');
  if (!box) return;
  const old = box.querySelector('linearGradient')?.id;
  setHTML(box, chartHTML(t, old ? old.slice(1) : idx));
  paintTrend(el, t);
}

/* The figures over the chart come from the same window as the chart, so they
 * are written whenever it is.
 *
 * The card's colour is its state and nothing else. It used to be the direction
 * of the traffic, which meant the same green stood for "up" on a tunnel that
 * was down; one colour has to mean one thing. */
function paintTrend(el, t) {
  el.classList.remove('st-online', 'st-offline', 'st-stopped', 'st-unknown');
  el.classList.add('st-' + (serviceDown(t) ? 'offline' : (t.state || 'unknown')));
  setHTML(el.querySelector('.peaks'), peakHTML(t));
  const st = statsOf(seriesOf(t).map(p => p.v));
  if (!st) return;

  /* The trend moves with the chart, so it is written here rather than left to
     the next rebuild — a percentage describing a window the card has already
     stopped drawing is worse than none. */
  const flat = Math.abs(st.pct) < NEUTRAL_PCT;
  setHTML(el.querySelector('.trend'), (flat ? TREND.flat : st.net >= 0 ? TREND.up : TREND.down) +
    trendText(st, periodOf(t.name).unit));
  const lbl = el.querySelector('[data-per-open]');
  if (lbl) {
    const p = periodOf(t.name);
    setHTML(lbl, esc(p.label) + (periodReady(t) ? '' : ' ·') + CHEV);
  }
}

const EMPTY = `<div class="emptybox">
  <b>No tunnels yet</b>
  <span>Add one above, or from the CLI menu (<code>sudo backpack</code>).</span>
</div>`;

const ACTION_DONE = {
  start: 'Tunnel started.', stop: 'Tunnel stopped.',
  restart: 'Tunnel restarted.', delete: 'Tunnel deleted.',
};

/* The traffic limit, in the card's bottom band: what has been used of it, as
 * a figure and a line, and the button that changes it. On the Iran end only —
 * the one a limit is set on. With none set it says so, with the same button. */
/* A gauge, not a second pencil: the card's own pencil edits the tunnel. */
const LIMIT = '<svg viewBox="0 0 24 24"><path d="M12 14l4-4"/><path d="M4.5 18a9 9 0 1115 0"/></svg>';
function quotaMeter(t) {
  const used = t.totalBytes || 0, lim = t.quotaLimit || 0;
  const pct = lim ? Math.min(100, (used / lim) * 100) : 0;
  const tone = !lim ? 'none' : t.quotaHit || pct >= 100 ? 'er' : pct >= 90 ? 'er' : pct >= 70 ? 'wr' : 'ok';
  return `<span class="qm ${tone}" title="${lim ? `${pct.toFixed(1)}% of the traffic limit used` : 'No traffic limit'}">
    <span class="qm-tx"><b>${esc(bytes(used))}</b><i>/</i>${lim ? esc(bytes(lim)) : '<em>∞</em>'}</span>
    <span class="qm-bar"><i style="--w:${pct.toFixed(2)}%"></i></span>
    ${lim ? `<span class="qm-pc">${pct >= 99.95 && !t.quotaHit ? '99.9' : pct.toFixed(pct < 10 ? 1 : 0)}%</span>` : ''}
  </span>
  <button class="qm-ed" data-act="quota" title="${lim ? 'Change the traffic limit' : 'Set a traffic limit'}" aria-label="Traffic limit">${LIMIT}</button>`;
}

/* What decides a card's shape: what is there to draw, not the figures in it.
 *
 * The figures and the chart are left out on purpose. Bytes, uptime, ping and
 * the chart's points move on nearly every poll, so a signature holding them
 * never matched and every card was rebuilt every few seconds: thousands of
 * elements and every entrance animation again, enough to hang a phone's
 * browser with a dozen tunnels (#129). They are written into the card that is
 * already there instead; see updateFigures and updateSpark.
 */
function cardSig(t) {
  return JSON.stringify([
    t.state, t.serviceDown, t.unrunnable, t.role, t.direction, t.transport, t.carrier, t.addr, t.ports,
    t.kcpLossPercent > 2, seriesOf(t).length >= 2,
    t.country, t.peerCountry, t.botRelay, t.botRelayPort, t.tunnelPort, t.node,
    t.preset, t.certType, t.certDomain, t.certExpiry, t.peerAuth, t.peerAuthable,
    t.proxyProtocol, t.loadBalance, t.fallbackAddrs,
    t.quotaLimit, t.quotaHit, t.quotaSettable,
  ]);
}

/* Markup is written only when it differs from what was last written there. */
const drawn = new WeakMap();
function setHTML(el, html) {
  if (!el || drawn.get(el) === html) return;
  drawn.set(el, html);
  el.innerHTML = html;
}

function updateFigures(el, t) {
  setHTML(el.querySelector('.id small'), whereHTML(t));
  setHTML(el.querySelector('.ends'), endsHTML(t));
  setHTML(el.querySelector('.tiles'), tilesHTML(t));
  setHTML(el.querySelector('.now'), nowHTML(t));
  setHTML(el.querySelector('.avail'), availHTML(t));
  setHTML(el.querySelector('.evbox'), eventHTML(t));
  setHTML(el.querySelector('.kv'), factsHTML(t));
  setHTML(el.querySelector('.tot'), totHTML(t));
  if (!t.quotaSettable) return;
  const meter = el.querySelector('.mfoot .qm');
  if (!meter) return;
  const box = document.createElement('div');
  box.innerHTML = quotaMeter(t);
  const fresh = box.querySelector('.qm');
  if (meter.outerHTML !== fresh.outerHTML) meter.replaceWith(fresh);
}

export function dashboard(ctx) {
  const view = $('#view');

  view.innerHTML = `
    <div class="sech2">
      <h2>Tunnels</h2>
      <span class="cnt" id="tCount">0</span>
      <span class="sp"></span>
      <button class="sb" data-act="pingall" title="Latency and loss to every tunnel's far end">Ping all</button>
      <button class="sb" data-act="restartall">Restart all</button>
      <button class="sb primary" data-act="add">Add tunnel</button>
    </div>
    <div class="tlist" id="tGrid"></div>`;

  const grid = $('#tGrid', view);
  const held = new Map();   // name -> { el, sig }

  /* Painting without rebuilding.
   *
   * The obvious paint writes the whole grid on every poll — and every four
   * seconds that destroyed every card and made it again, which restarted the
   * draw animation on each chart. That is the white line people see sweeping
   * across the metrics: not a refresh, the same one-shot animation running over
   * and over because the element it belongs to keeps being a new element.
   *
   * So a card is rebuilt only when something it draws has changed, and the
   * chart — the one part that changes on every poll — is updated in place. An
   * animation that has already finished stays finished when its path is given
   * new points.
   */
  const paint = state => {
    const tuns = state.tunnels || [];
    $('#tCount', view).textContent = String(tuns.length);

    if (!tuns.length) {
      held.clear();
      if (!grid.querySelector('.emptybox')) grid.innerHTML = EMPTY;
      return;
    }
    if (grid.querySelector('.emptybox')) grid.innerHTML = '';

    const want = new Set(tuns.map(t => t.name));
    for (const [name, h] of held) {
      if (!want.has(name)) { h.el.remove(); held.delete(name); }
    }

    let at = null;
    tuns.forEach((t, i) => {
      const sig = cardSig(t);
      let h = held.get(t.name);
      if (!h || h.sig !== sig) {
        const box = document.createElement('div');
        box.innerHTML = card(t, i);
        const fresh = box.firstElementChild;
        if (h) h.el.replaceWith(fresh); else if (at) at.after(fresh); else grid.prepend(fresh);
        h = { el: fresh, sig };
        held.set(t.name, h);
      } else {
        if (at ? h.el.previousElementSibling !== at : grid.firstElementChild !== h.el) {
          if (at) at.after(h.el); else grid.prepend(h.el);
        }
        updateFigures(h.el, t);
        updateSpark(h.el, t, i);
      }
      at = h.el;
    });
  };

  const unsub = store.subscribe(paint);

  /* The chart's shape is a per-card choice and is remembered, so a poll a
     second later does not put it back. */
  const offView = delegate(view, 'click', '[data-view]', (ev, btn) => {
    ev.stopPropagation();
    const card = btn.closest('.c7');
    const name = card?.dataset.name;
    if (!name) return;
    cardView.set(name, btn.dataset.view);
    card.querySelectorAll('[data-view]').forEach(b => b.classList.toggle('on', b === btn));
    const t = store.tunnel(name);
    if (t) updateSpark(card, t, 0);
  });

  /* The window the chart covers, on the same terms as its shape: remembered
     per card, and the menu closes whatever else was open. */
  const offPerOpen = delegate(view, 'click', '[data-per-open]', (ev, btn) => {
    ev.stopPropagation();
    const card = btn.closest('.c7');
    const menu = card?.querySelector('.permenu');
    if (!menu) return;
    const was = menu.classList.contains('on');
    view.querySelectorAll('.permenu.on,.card-more.on').forEach(m => m.classList.remove('on'));
    menu.classList.toggle('on', !was);
  });

  const offPerPick = delegate(view, 'click', '[data-per]', async (ev, btn) => {
    ev.stopPropagation();
    const card = btn.closest('.c7');
    const name = card?.dataset.name;
    const key = btn.dataset.per;
    if (!name) return;

    cardPeriod.set(name, key);
    card.querySelector('.permenu')?.classList.remove('on');
    card.querySelectorAll('[data-per]').forEach(b => b.classList.toggle('on', b === btn));

    /* Drawn from what is already held first, so the card answers the click at
       once, and again when the history lands. A window that turns out to hold
       nothing keeps the live line rather than emptying the card. */
    const before = store.tunnel(name);
    if (before) updateSpark(card, before, 0);
    try { await loadPeriod(name, key); } catch (e) { oops(e); }
    const after = store.tunnel(name);
    if (after && card.isConnected) updateSpark(card, after, 0);
  });

  const offAct = delegate(view, 'click', '[data-act]', async (ev, btn) => {
    const name = btn.closest('.c7')?.dataset.name;
    switch (btn.dataset.act) {
      case 'more': {
        ev.stopPropagation();
        const sheet = btn.closest('.c7').querySelector('.card-more');
        const was = sheet.classList.contains('on');
        view.querySelectorAll('.card-more.on').forEach(s => s.classList.remove('on'));
        sheet.classList.toggle('on', !was);
        break;
      }
      case 'edit':   go(`/t/${encodeURIComponent(name)}/edit`); break;
      case 'quota':  go(`/t/${encodeURIComponent(name)}/quota`); break;
      case 'logs':   go(`/t/${encodeURIComponent(name)}/logs`); break;
      case 'detail': go(`/t/${encodeURIComponent(name)}/metrics`); break;
      /* The link test is no longer a button on the card: the card is for the
         tunnel, and measuring the path is the Connection Test section's job.
         Its screen is still reachable from the metrics dialog. */
      case 'add':    go('/add'); break;
      case 'pingall': await pingAll(btn); break;
      case 'restartall': {
        if (!await confirmBox({
          title: 'Restart every tunnel?',
          body: 'Traffic stops briefly.',
          go: 'Restart all',
        })) return;
        toast('Restarting every tunnel…');
        try {
          const r = await api.restartAll();
          toast(r.failed ? `Restarted ${r.restarted}, failed ${r.failed}`
                         : `Restarted ${r.restarted || 0}.`, !!r.failed);
        } catch (e) { oops(e); }
        store.refresh();
        break;
      }
    }
  });

  const offDo = delegate(view, 'click', '[data-do]', async (ev, btn) => {
    const cardEl = btn.closest('.c7');
    const name = cardEl.dataset.name;
    const action = btn.dataset.do;
    cardEl.querySelector('.card-more').classList.remove('on');

    if (action === 'addport') { await addPort(name); return; }
    if (action === 'peerauth') { await togglePeerAuth(name); return; }
    if (action === 'iranaddr') { await changeIranAddress(name); return; }
    if (action === 'backupaddr') { await addBackupIranAddress(name); return; }
    if (action === 'share') { go(`/t/${encodeURIComponent(name)}/share`); return; }
    if (action === 'adopt') { await linkToServer(name); store.refresh(); return; }
    if (action === 'unlink') {
      const t = store.tunnel(name);
      const ok = await confirmBox({
        title: `Unlink <q>${esc(name)}</q> from ${esc(t && t.node || '')}?`,
        body: 'Nothing is deleted or stopped.',
        go: 'Unlink',
      });
      if (!ok) return;
      try { await api.unlinkTunnel(name); toast('Unlinked.'); } catch (e) { oops(e); }
      store.refresh();
      return;
    }

    const extra = {};
    if (action === 'delete') {
      const ok = await confirmBox({
        title: `Delete <q>${esc(name)}</q>?`,
        body: 'Config and service removed. No undo.',
        lines: [
          { text: `/etc/backpack/${name}.toml` },
          { text: `backpack-${name}.service` },
        ],
        go: 'Delete', danger: true,
      });
      if (!ok) return;

      /* The far end is a second machine and therefore a second question.
         Asked only when there is one, asked after this end is settled, and
         answered "leave it" by every reflex — Esc, Enter and the button under
         the cursor — because saying nothing must not delete something
         somewhere else. */
      const t = store.tunnel(name);
      if (t && t.node) {
        const far = t.peerName || name;
        const alsoFar = await confirmBox({
          title: `Also delete <q>${esc(far)}</q> on ${esc(t.node)}?`,
          body: `${name} is gone here. This removes the other half — no undo.`,
          lines: [{ text: `${t.node}: ${far}` }],
          go: 'Delete there too', danger: true, defaultNo: true,
        });
        if (alsoFar) extra.alsoFarEnd = '1';
      }
    }
    cardEl.style.opacity = '.5';
    try {
      const r = await api.tunnelAction(name, action, extra);
      /* A tunnel built across a managed server is one tunnel in two places, and
         the button reaches both. When only one end moved, that is the thing
         worth saying — "Tunnel stopped" over a far end still dialling is the
         message that costs somebody an afternoon. */
      if (r && r.status === 'partial') {
        toast(r.peerHint || r.peerError || 'Only this end changed.', true);
      } else {
        /* The server says what actually happened when it is not simply "both
           ends". A delete crosses only when it was asked to, so what happened
           to the far end is the server's to report, not something to append
           here — saying "Both ends" over a far end still running is the message
           that costs somebody an afternoon. */
        toast(r && r.note
          ? `${ACTION_DONE[action] || 'Done.'} ${r.note}`
          : (ACTION_DONE[action] || 'Done.')
            + (r && r.node ? ` Both ends, here and on ${r.node}.` : ''));
      }
    } catch (e) { oops(e); }
    cardEl.style.opacity = '';
    store.refresh();
  });

  /* The quick way to forward one more port: ask for it, keep the rest of the
     list as it is, and let the tunnel's own edit do the write and the restart —
     the same call the Edit dialog makes. */
  async function addPort(name) {
    const t = store.tunnel(name);
    if (!t) return;
    const text = await askBox({
      title: `Add a port to <q>${esc(name)}</q>`,
      body: '8443, or 8443=127.0.0.1:80.',
      label: 'Port', placeholder: '8443', go: 'Add port',
      check: v => addPorts(v, t.ports).error,
    });
    if (text === null) return;
    const r = addPorts(text, t.ports);
    if (r.error) { toast(r.error, true); return; }
    toast('Adding port — restarting…');
    try {
      await api.tunnelEdit({ name, ports: r.list });
      toast(r.added.length === 1 ? `Port ${r.added[0].split('=')[0]} is forwarded.` : `${r.added.length} ports are forwarded.`);
    } catch (e) { oops(e); }
    store.refresh();
  }

  /* Moving the tunnel to another Iran server: only the host changes, the tunnel
     keeps its port, and the edit does the write and the one restart. */
  async function changeIranAddress(name) {
    const t = store.tunnel(name);
    if (!t) return;
    const text = await askBox({
      title: `Change the Iran address of <q>${esc(name)}</q>`,
      body: `Now ${esc(t.addr)}. Iran must already listen on the new one. Restarts once.`,
      label: 'Iran address', placeholder: '203.0.113.9', go: 'Change address',
      check: v => newIranAddress(v, t.addr).error,
    });
    if (text === null) return;
    const r = newIranAddress(text, t.addr);
    if (r.error) { toast(r.error, true); return; }
    toast('Changing address — restarting…');
    try {
      await api.tunnelEdit({ name, serverAddr: r.host });
      toast(`The tunnel now dials ${r.host}.`);
    } catch (e) { oops(e); }
    store.refresh();
  }

  /* A second way to reach the Iran end, kept for when the first stops answering.
     The connection block is sent whole, as the Edit form sends it, so what else
     is in it (a proxy, a pinned interface) is written back as it was. */
  async function addBackupIranAddress(name) {
    const t = store.tunnel(name);
    if (!t) return;
    const have = t.fallbackAddrs || [];
    const text = await askBox({
      title: `Add a backup Iran address to <q>${esc(name)}</q>`,
      body: `Used if ${esc(t.addr)} fails. Add :port for another port.`,
      label: 'Backup address', placeholder: '203.0.113.9', go: 'Add address',
      check: v => addBackupAddress(v, t.addr, have).error,
    });
    if (text === null) return;
    const r = addBackupAddress(text, t.addr, have);
    if (r.error) { toast(r.error, true); return; }
    toast('Adding — restarting…');
    try {
      const cur = await api.tunnelSettings(name);
      const conn = { ...(cur.conn || {}), fallbackAddrs: r.list };
      await api.tunnelEdit({ name, conn });
      toast(`${r.value} is now a backup.`);
    } catch (e) { oops(e); }
    store.refresh();
  }

  /* Strict peer authentication, either end. The connection block is sent whole,
     as the Edit form sends it, with only this switch changed. */
  async function togglePeerAuth(name) {
    const t = store.tunnel(name);
    if (!t) return;
    const on = !!t.peerAuth;
    if (!await confirmBox(peerAuthPrompt(esc(name), on))) return;
    toast('Changing — restarting…');
    try {
      const cur = await api.tunnelSettings(name);
      await api.tunnelEdit({ name, conn: { ...(cur.conn || {}), peerAuth: !on } });
      toast(`Strict peer authentication is ${on ? 'off' : 'on'}.`);
    } catch (e) { oops(e); }
    store.refresh();
  }

  /* The path to every tunnel's far end, measured in the background (about ten
     seconds a distinct server) and read back until it is done. Shown as the
     list the menu prints; Ping again measures afresh. */
  async function pingAll(btn) {
    for (;;) {
      btn.disabled = true;
      toast('Measuring…');
      let v;
      try {
        await api.pingAllStart().catch(e => { if (!/already running/.test(String(e.message || e))) throw e; });
        do {
          await new Promise(r => setTimeout(r, 1500));
          v = await api.pingAll();
        } while (v.busy && document.body.contains(btn));
      } catch (e) { oops(e); btn.disabled = false; return; }
      btn.disabled = false;
      if (!document.body.contains(btn)) return;
      const again = await confirmBox({
        title: 'Ping all', body: pingSummary(v), go: 'Ping again', icon: 'logs',
        lines: (v.rows || []).map(pingLine),
      });
      if (!again) return;
    }
  }

  const closeSheets = () =>
    view.querySelectorAll('.card-more.on,.permenu.on').forEach(s => s.classList.remove('on'));
  document.addEventListener('click', closeSheets);

  ctx.setTeardown(() => {
    unsub();
    offView();
    offPerOpen();
    offPerPick();
    offAct();
    offDo();
    document.removeEventListener('click', closeSheets);
  });
}

/* The refusal a measurement gives when it does not know where the other end is
   carries a button, and this is what the button does. Registered here because
   this is the screen that knows how to link a tunnel; toast.js only has to know
   that something does. */
onFix.link = name => { if (name) linkToServer(name).then(() => store.refresh()); };

/* Linking a tunnel to the server that holds its other end.
 *
 * Two steps, because they are two different questions. Which server is the
 * operator's to answer and the panel cannot guess it. Which tunnel on that
 * server the panel can often demonstrate — a reverse client aimed at this
 * machine's address, on this tunnel's port, is this tunnel's other half and
 * nothing about the names has to agree — so it says so, and still asks.
 *
 * It never links on its own. A pairing decides where the next edit is sent,
 * and a wrong one sends it to a tunnel somebody else is using.
 */
async function linkToServer(name) {
  /* Asked for here rather than read from the store: the store carries what the
     tunnels screen polls, and the fleet is not part of that. Reading it from
     there returned undefined every time, which reads as an empty fleet — so the
     one thing this screen needs the fleet for said there was none. */
  let servers = [];
  try {
    servers = ((await api.nodes()).nodes || []).map(n => n.name);
  } catch (e) { oops(e); return; }
  if (!servers.length) {
    toast('No servers yet — add one first.', true);
    return;
  }

  const server = servers.length === 1 ? servers[0] : await pickOne(
    'Which server is the other end?', servers.map(s => ({ value: s, label: s })));
  if (!server) return;

  let list;
  try {
    list = (await api.adoptCandidates(name, server)).tunnels || [];
  } catch (e) { oops(e); return; }

  if (!list.length) {
    toast(`${server} has no tunnels.`, true);
    return;
  }
  /* The demonstrated ones first, and labelled with what the match rests on, so
     the operator confirming can see whether it was shown or merely guessed. */
  list.sort((a, b) => (b.certain ? 1 : 0) - (a.certain ? 1 : 0));
  const peer = await pickOne(
    `Which tunnel on ${server} is the other end of ${name}?`,
    list.map(t => ({
      value: t.name,
      label: t.name + (t.role ? ` · ${t.role}` : ''),
      note: t.why || 'no shared address',
      strong: !!t.certain,
    })));
  if (!peer) return;

  try {
    await api.adoptTunnel(name, server, peer);
    toast(`${name} is linked to ${peer} on ${server}.`);
  } catch (e) { oops(e); }
}

/* A one-of-many chooser, built on the confirm box's scrim so it looks like the
   rest of the panel's questions rather than a browser prompt. */
function pickOne(title, options) {
  return new Promise(resolve => {
    const scrim = document.createElement('div');
    scrim.className = 'cfZ pickZ';
    scrim.innerHTML = `<div class="veilZ"></div><div class="boxZ">
      <h2>${esc(title)}</h2>
      <div class="pickL">${options.map(o => `
        <button class="pickI${o.strong ? ' strong' : ''}" data-v="${esc(o.value)}">
          <b>${esc(o.label)}</b>${o.note ? `<span>${esc(o.note)}</span>` : ''}
        </button>`).join('')}</div>
      <div class="actZ"><button class="pickX">Cancel</button></div>
    </div>`;
    document.body.append(scrim);
    requestAnimationFrame(() => scrim.classList.add('on'));

    const done = v => {
      document.removeEventListener('keydown', key);
      scrim.classList.remove('on');
      setTimeout(() => scrim.remove(), 280);
      resolve(v);
    };
    const key = ev => { if (ev.key === 'Escape') done(null); };
    document.addEventListener('keydown', key);
    scrim.addEventListener('click', ev => {
      if (ev.target === scrim) return done(null);
      const b = ev.target.closest('.pickI');
      if (b) return done(b.dataset.v);
      if (ev.target.closest('.pickX')) done(null);
    });
  });
}
