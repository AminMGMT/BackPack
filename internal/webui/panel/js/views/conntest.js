/* Connection Test — which transports survive the path to a kharej server.
 *
 * The panel runs on the Iran server, which is the side a test starts from and
 * the side that judges it, so this is that side. Two panes of one size:
 *
 *   left   what to do now — the form, then the countdown and the one line to
 *          run on the kharej, then the test's own countdown, then the verdict
 *   right  the transports, waiting until the kharej joins, filling as each is
 *          tried, and at the end only the ones worth building on
 *
 * CLI: main menu → 0 Connection Test → Iran.
 */

import { $, esc, copyText, flashCopied } from '../lib/dom.js';
import * as api from '../api.js';
import { toast, oops } from '../ui/toast.js';
import { confirmBox } from '../ui/confirm.js';
import { svg } from '../lib/icons.js';
import { groupRow, historySummary } from '../lib/testhistory.js';

const PRESETS = [
  { v: 'balance', label: 'Balance', note: 'least memory' },
  { v: 'turbo', label: 'Turbo', note: 'the default' },
  { v: 'aggressive', label: 'Aggressive', note: 'fast links' },
];

const ACTIVE = ['starting', 'waiting', 'running'];
const KINDS = [
  { k: 'reverse', label: 'Reverse', note: 'kharej dials in' },
  { k: 'direct', label: 'Direct', note: 'Iran dials out · layer 3' },
  { k: 'spoof', label: 'IP spoofing', note: 'forged source, both ways' },
];

const ICON = {
  copy: '<svg viewBox="0 0 24 24"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 012-2h10"/></svg>',
  play: '<svg viewBox="0 0 24 24"><path d="M7 5l12 7-12 7z"/></svg>',
  stop: '<svg viewBox="0 0 24 24"><rect x="6" y="6" width="12" height="12" rx="2"/></svg>',
  again: '<svg viewBox="0 0 24 24"><path d="M3 12a9 9 0 0115.5-6.3L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 01-15.5 6.3L3 16"/><path d="M3 21v-5h5"/></svg>',
  term: '<svg viewBox="0 0 24 24"><rect x="3" y="4" width="18" height="16" rx="3"/><path d="M7 9l3 3-3 3"/><path d="M12.5 15H17"/></svg>',
  down: '<svg viewBox="0 0 24 24"><path d="M6 9l6 6 6-6"/></svg>',
  radar: '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="5"/><path d="M12 12l6-6"/></svg>',
  medal: '<svg viewBox="0 0 24 24"><circle cx="12" cy="14" r="6"/><path d="M8.5 9.2L6 3h4l2 4 2-4h4l-2.5 6.2"/><path d="M12 11.5l.9 1.8 2 .3-1.45 1.4.35 2-1.8-.95-1.8.95.35-2L9.1 13.6l2-.3z"/></svg>',
};

/* The test's phase — not a tunnel's state, which lib/tstate.js owns. */
const phase = v => v.state || 'idle';
const now = () => Math.floor(Date.now() / 1000);
const JOIN = 15 * 60;

const stepOf = st => (st === 'done' ? 3 : st === 'running' ? 2 : st === 'waiting' || st === 'starting' ? 1 : 0);

let preset = 'turbo';
let pathMode = '';
/* 'full' measures speed; 'gaming' measures what a game feels and skips the speed test. */
let mode = 'full';
/* The transports the next test is limited to; empty is all of them. `pick` is
   whether the chooser is open, kept apart so opening it does not limit anything. */
const chosen = new Set();
let pick = false;

function stepper(st) {
  const at = stepOf(st);
  const steps = [
    ['Start here', 'Test tunnels on this server'],
    ['Run on the kharej', 'One line, as root'],
    ['Read the verdict', 'Which transports held'],
  ];
  return `<ol class="ct-steps">${steps.map(([b, s], i) => {
    const cls = i < at ? 'done' : i === at ? 'on' : '';
    return `<li class="${cls}"><span class="n">${i < at ? svg('check') : i + 1}</span>
      <span class="tx"><b>${b}</b><small>${s}</small></span></li>`;
  }).join('<li class="bar" aria-hidden="true"></li>')}</ol>`;
}

/* ---- the clock ------------------------------------------------------------
   One dial for both countdowns: sixty ticks that go out as the time does, an
   arc over them, and the minutes in the middle. The ticks are the same
   drawing Manage's Auto Refresh uses, so the two read as one instrument. */
function clockSVG() {
  const ticks = Array.from({ length: 60 }, (_, i) => {
    const a = (i / 60) * Math.PI * 2 - Math.PI / 2;
    const r1 = i % 5 ? 86 : 82, r2 = 93;
    const p = n => (100 + Math.cos(a) * n).toFixed(1) + ' ' + (100 + Math.sin(a) * n).toFixed(1);
    const [x1, y1] = p(r1).split(' '), [x2, y2] = p(r2).split(' ');
    return `<line data-i="${i}" x1="${x1}" y1="${y1}" x2="${x2}" y2="${y2}"/>`;
  }).join('');
  return `<svg class="ck-svg" viewBox="0 0 200 200" aria-hidden="true">
    <g class="ck-ticks">${ticks}</g>
    <circle class="ck-trk" cx="100" cy="100" r="72"/>
    <circle class="ck-arc" cx="100" cy="100" r="72" pathLength="1000"/>
  </svg>`;
}

function clock(label) {
  return `<div class="ct-clock" id="ctClock" style="--p:1">
    <div class="ck-glow"></div>${clockSVG()}
    <div class="ck-read"><b id="ctLeft">--:--</b><small>${label}</small></div>
  </div>`;
}

const mmss = left => `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`;

/* ---- left: what to do now ------------------------------------------------ */
function startPane(v) {
  const host = v.defaultHost || '';
  const addresses = v.addresses || [];
  const v4 = addresses.filter(a => a.family === 'IPv4');
  const v6 = addresses.filter(a => a.family === 'IPv6');
  if (!pathMode) pathMode = v4.length && v6.length ? 'both' : v6.length ? 'ipv6' : v4.length ? 'ipv4' : 'manual';
  const addressField = (family, items) => `<label class="tl-f ct-field"><span>${family} address</span>
    <input id="ct${family}" type="text" list="ct${family}Options" value="${esc(items[0]?.host || '')}" placeholder="${family} IP or hostname" autocomplete="off" spellcheck="false">
    <datalist id="ct${family}Options">${items.map(a => `<option value="${esc(a.host)}">${esc(a.interface || '')}</option>`).join('')}</datalist></label>`;
  return `<div class="ct-l-in fade">
    <span class="ct-kick">New test</span>
    <div class="tl-lede"><b>Every transport, tried for real between this server and one kharej.</b>
      <span>Five minutes of stability checks, then about 25–60 seconds of speed testing per healthy tunnel.
        Download and upload start at 4 connections and climb to 64 while the tunnel gets faster, one tunnel at a time;
        the max is the best second it carried. The test tunnels run on free ports and are
        removed when it ends — nothing is left behind on either server.</span></div>
    <div class="tl-f ct-field"><span>IP paths to test</span>
      <div class="tl-seg" id="ctPathMode">${[['both','Both, sequentially'],['ipv4','IPv4'],['ipv6','IPv6'],['manual','One address']].map(([value,label]) =>
        `<button type="button" data-path="${value}" class="${pathMode === value ? 'on' : ''}" aria-pressed="${pathMode === value}">${label}</button>`).join('')}</div></div>
    <div id="ctV4Field" ${['ipv4','both'].includes(pathMode) ? '' : 'hidden'}>${addressField('IPv4',v4)}</div>
    <div id="ctV6Field" ${['ipv6','both'].includes(pathMode) ? '' : 'hidden'}>${addressField('IPv6',v6)}</div>
    <label class="tl-f ct-field" id="ctManualField" ${pathMode === 'manual' ? '' : 'hidden'}><span>This server's address</span>
      <input id="ctHost" type="text" value="${esc(host)}" placeholder="IP or hostname · NAT/private addresses allowed" autocomplete="off" spellcheck="false"></label>
    <div class="tl-note">Detected public interface addresses are candidates. Kharej checks each selected path's reachability. You can choose another detected address or enter one manually.</div>
    <div class="tl-f ct-field"><span>Preset</span>
      <div class="tl-seg" id="ctPreset">${PRESETS.map(p =>
        `<button type="button" data-p="${p.v}" class="${p.v === preset ? 'on' : ''}">
           ${p.label}<small>${p.note}</small></button>`).join('')}</div></div>
    <div class="tl-f ct-field"><span>What to measure</span>
      <div class="tl-seg" id="ctMode">${[['full','Full test','speed and stability'],['gaming','Gaming','latency, jitter, loss']].map(([value,label,note]) =>
        `<button type="button" data-mode="${value}" class="${mode === value ? 'on' : ''}" aria-pressed="${mode === value}">${label}<small>${note}</small></button>`).join('')}</div>
      <div class="tl-note" id="ctModeNote" ${mode === 'gaming' ? '' : 'hidden'}>Ten echoes a second for thirty seconds per transport, no speed test — about two minutes in all. The best transport is the one with the lowest round trip, steadiest jitter and least loss, not the fastest.</div></div>
    <div class="tl-f ct-field"><span>Transports</span>
      <div class="tl-seg" id="ctScope">${[[false,'All of them'],[true,'Only some']].map(([value,label]) =>
        `<button type="button" data-scope="${value}" class="${pick === value ? 'on' : ''}" aria-pressed="${pick === value}">${label}</button>`).join('')}</div>
      <div class="ct-pick" id="ctPick" ${pick ? '' : 'hidden'}>${(v.transports || []).map(t =>
        `<label class="ct-chip"><input type="checkbox" data-t="${esc(t.id)}" ${chosen.has(t.id) ? 'checked' : ''}><span>${esc(t.name)}${t.direct ? '<small>direct</small>' : ''}</span></label>`).join('')}
        <div class="tl-note">Tick the ones to test. Nothing ticked tests them all; fewer transports is a much shorter test.</div></div></div>
    ${v.root ? '' : `<div class="tl-note wr">The panel is not running as root, so the direct tunnels, PCK and the IP-spoofing check are left out.</div>`}
    <span class="sp"></span>
    <button class="tl-btn solid ct-go" id="ctStart">${ICON.play}Start the test</button>
  </div>`;
}

function waitPane(v) {
  const starting = phase(v) === 'starting';
  return `<div class="ct-l-in fade">
    <span class="ct-kick">Step 2 · on the kharej</span>
    ${clock('to join')}
    <div class="ct-wtitle"><b>${starting ? 'Starting the test tunnels' : 'Waiting for the kharej'}</b><i class="ct-dots"><i></i><i></i><i></i></i></div>
    ${v.command ? `<div class="ct-cmd">
        <span class="pr">${ICON.term}</span>
        <code id="ctCmd">${esc(v.command)}</code>
        <button class="tl-btn" data-copy="#ctCmd">${ICON.copy}<span>Copy</span></button>
      </div>
      <details class="ct-more">
        <summary>${ICON.down}The kharej has no Backpack yet</summary>
        <p>This installs it and runs the test in one go. Nothing stays installed as a tunnel.</p>
        <div class="ct-cmd sm"><code id="ctInst">${esc(v.install || '')}</code>
          <button class="tl-btn" data-copy="#ctInst">${ICON.copy}<span>Copy</span></button></div>
      </details>` : '<div class="ct-cmd ghost"><code>building the test tunnels…</code></div>'}
    <span class="sp"></span>
    <div class="ct-foot"><span class="tl-meta">From <b>${esc(v.host || '')}</b> · ${esc(title(v.preset))}</span>
      <button class="tl-btn ghost" id="ctStop">${ICON.stop}Stop</button></div>
  </div>`;
}

function runPane(v) {
  return `<div class="ct-l-in fade">
    <span class="ct-kick">Step 3 · testing</span>
    ${clock('left')}
    <div class="ct-wtitle"><b>Testing against ${esc(v.kharej || 'the kharej')}</b><i class="ct-dots"><i></i><i></i><i></i></i></div>
    <p class="ct-wsub" id="ctSettled">${settled(v)}</p>
    <span class="sp"></span>
    <div class="ct-foot"><span class="tl-meta">From <b>${esc(v.host || '')}</b> · ${esc(title(v.preset))}</span>
      <button class="tl-btn ghost" id="ctStop">${ICON.stop}Stop</button></div>
  </div>`;
}

function settled(v) {
  const live = (v.rows || []).filter(r => r.status !== 'skipped');
  const speed = live.find(r => r.phase === 'speed' || r.phase === 'speed-second');
  if (speed && speed.phase === 'speed-second') return `Speed, second pass in reverse order: ${esc(speed.name)} — ${live.filter(r => r.phase === 'speed-again').length} to go.`;
  if (speed) return `Measuring download and upload on ${esc(speed.name)} — ${live.filter(r => r.phase === 'speed-queued').length} healthy tunnels waiting.`;
  const done = live.filter(r => r.status !== 'testing').length;
  return live.length ? `${done} of ${live.length} transports judged.`
    : 'The kharej is building its end of each test tunnel.';
}

const title = s => (s ? s[0].toUpperCase() + s.slice(1) : 'Turbo');

function bestPane(v) {
  const b = v.best;
  const finished = v.finished ? new Date(v.finished * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '';
  const foot = `<span class="sp"></span>
    <div class="ct-foot"><span class="tl-meta">Tested with <b>${esc(title(v.preset))}</b>${finished ? ` · ${finished}` : ''}</span>
      ${v.suiteActive ? '<span class="tl-meta">Other IP path in progress</span>' : `<button class="tl-btn solid" id="ctNew">${ICON.again}Test again</button>`}</div>`;
  if (!b || !b.tr) {
    return `<div class="ct-l-in ct-best none">
      <span class="ct-kick er">Verdict</span>
      <div class="tl-lede"><b>Nothing held on this path.</b>
        <span>Every transport either never connected or dropped its echoes. The rows that failed are
          in the kharej's table; a different kharej, or its provider's firewall, is the usual answer.</span></div>
      ${foot}</div>`;
  }
  const cell = (k, val, unit = '') => (val || val === 0) && val !== ''
    ? `<div class="ct-bc"><span>${k}</span><b>${esc(String(val))}${unit ? `<em>${unit}</em>` : ''}</b></div>` : '';
  return `<div class="ct-l-in ct-best">
    <div class="ct-best-head">
      <span class="ct-medal">${ICON.medal}</span>
      <div><span class="badge">Best for this path</span><b class="tr">${esc(b.tr)}</b></div>
    </div>
    <div class="ct-bgrid">
      ${cell('IP path', b.family || '')}
      ${cell('Server address', b.host || '')}
      ${cell('Download', b.mb ? b.mb.toFixed(b.mb < 10 ? 1 : 0) : '', 'Mb/s')}
      ${cell('Upload', b.upload_mb ? b.upload_mb.toFixed(b.upload_mb < 10 ? 1 : 0) : '', 'Mb/s')}
      ${cell('Max download', b.peak_mb ? mbps(b.peak_mb) : '', 'Mb/s')}
      ${cell('Max upload', b.upload_peak_mb ? mbps(b.upload_peak_mb) : '', 'Mb/s')}
      ${cell('Round trip', b.rt, 'ms')}
      ${cell('Jitter', b.ji, 'ms')}
      ${cell('Worst', b.wo, 'ms')}
      ${cell('Loss', b.lo ? b.lo.toFixed(1) : '0', '%')}
      ${cell('Suggested preset', title(b.pr))}
      ${cell('Path MTU', b.pm)}
      ${cell('MSS', b.ms)}
      ${cell('Keepalive', b.ka, 's')}
      ${cell('Heartbeat', b.hb, 's')}
      ${b.fd ? cell('FEC', `${b.fd}+${b.fp}`) : ''}
    </div>
    <div class="tl-note">Build it from <b>Tunnels → Add tunnel</b>. The suggested preset is the one this path's
      speed and round trip call for; the test itself ran on ${esc(title(v.preset))}.</div>
    ${foot}</div>`;
}

function endPane(v) {
  const failed = phase(v) === 'failed';
  return `<div class="ct-l-in fade">
    <span class="ct-kick ${failed ? 'er' : ''}">${failed ? 'Did not finish' : 'Stopped'}</span>
    <div class="tl-lede"><b>${failed ? 'The test did not finish' : 'The test was stopped'}</b>
      <span>${v.error ? esc(v.error) : 'Every test tunnel has been removed.'}</span></div>
    <span class="sp"></span>
    <button class="tl-btn solid ct-go" id="ctNew">${ICON.again}Start a new test</button>
  </div>`;
}

/* ---- right: the transports ----------------------------------------------- */
const tone = st => ({ ok: 'ok', unstable: 'wr', down: 'er', skipped: 'sk' }[st] || 'run');
const statusWord = st => ({ ok: 'Held', unstable: 'Unstable', down: 'Down', skipped: 'Skipped', testing: 'Testing' }[st] || st);
const keyOf = r => `${r.kind}:${r.tr}`;

function rowHTML() {
  return `<span class="dot"></span>
    <span class="nm"><b></b><small></small></span>
    <span class="bar"><i></i></span>
    <span class="ec"></span>
    <span class="fg"></span>
    <span class="st"></span>`;
}

/* A rate as the rows print it: one decimal under ten, whole above. */
const mbps = v => v.toFixed(v < 10 ? 1 : 0);
/* The best second leads; the sustained rate sits beside it, quieter. */
/* The same ranking the verdict uses: the average round trip, twice the jitter, ten ms per percent lost. */
const latencyScore = r => (r.rtt || 0) + 2 * (r.jitterMs || 0) + 10 * (r.lossPct || 0);
const rate = (avg, peak) => `<b>${mbps(Math.max(avg, peak || 0))}</b> Mb/s${peak > avg ? ` <span class="mx">avg ${mbps(avg)}</span>` : ''}`;

/* A row is patched, never redrawn, so its bar slides from where it was and the
   list does not flicker every two seconds. */
function fillRow(n, r) {
  const total = r.total || 60;
  const testing = r.status === 'testing';
  const share = Math.max(0, Math.min(1, testing ? (r.tried / total) : (r.ok / total)));
  n.className = `ct-row ${tone(r.status)}${r.uploadMbps ? ' has-speed' : ''}`;
  const nb = n.querySelector('.nm b');
  nb.textContent = r.name;
  nb.title = r.name;
  const sm = n.querySelector('.nm small');
  sm.textContent = r.detail || (r.uploadMbps ? 'max: best second of both passes' : '');
  sm.title = r.detail || '';
  n.querySelector('.bar i').style.setProperty('--w', (share * 100).toFixed(1) + '%');
  n.querySelector('.ec').textContent = r.status === 'skipped' ? '—' : `${testing ? r.tried : r.ok}/${total}`;
  n.querySelector('.fg').innerHTML = [
    r.rtt ? `<span><b>${r.rtt}</b> ms</span>` : '',
    r.gaming && r.status === 'ok' ? `<span>±<b>${r.jitterMs || 0}</b> ms</span><span>worst <b>${r.worstMs || 0}</b> ms</span><span><b>${(r.lossPct || 0).toFixed(1)}</b>% lost</span>` : '',
    r.mbps ? `<span>↓ ${rate(r.mbps, r.peakMbps)}</span>` : '',
    r.uploadMbps ? `<span>↑ ${rate(r.uploadMbps, r.uploadPeakMbps)}</span>` : '',
  ].join('');
  n.querySelector('.st').textContent = r.phase === 'speed' || r.phase === 'speed-second' ? 'Speed test' : r.phase === 'speed-queued' ? 'Queued' : statusWord(r.status);
}

function emptyRight(st) {
  const waiting = st === 'waiting' || st === 'starting';
  return `<div class="ct-empty ${waiting ? 'live' : ''}">
    <div class="ct-radar"><i></i><i></i><i></i><span>${ICON.radar}</span></div>
    <b>${waiting ? 'Waiting for the kharej to join' : 'Results land here'}</b>
    <small>${waiting ? 'Each transport gets a row once it checks in.'
      : 'Each transport gets a row once the kharej runs its line.'}</small>
    <div class="ct-ghosts">${'<span><i></i><i></i><i></i></span>'.repeat(4)}</div>
  </div>`;
}

export function connTestView(ctx) {
  const view = $('#view');
  view.innerHTML = `<div class="tl-page ct">
    <div class="sech2 tl-head"><h2>Connection test</h2><span class="cnt" id="ctState">—</span><span class="sp"></span></div>
    <p class="tl-sub">Which transports actually survive the route between this Iran server and a kharej — measured, not guessed.</p>
    <div id="ctSteps"></div>
    <div id="ctPaths" class="ct-paths" aria-label="IP path comparison"></div>
    <div class="ct-duo">
      <section class="tl-card ct-l" id="ctLeft"></section>
      <section class="tl-card ct-r" id="ctRight">
        <div class="ct-rh" id="ctRHead"></div>
        <div class="ct-list" id="ctList"></div>
        <div class="ct-rf" id="ctRFoot" hidden></div>
      </section>
    </div>
    <section class="tl-card ct-hist" id="ctHist" aria-label="Earlier tests">
      <div class="ct-rt"><b>Earlier tests</b><small id="ctHistSum">…</small></div>
      <div class="ct-hbody" id="ctHistBody"></div>
    </section>
  </div>`;
  const steps = $('#ctSteps', view), stateEl = $('#ctState', view);
  const left = $('#ctLeft', view), rHead = $('#ctRHead', view), list = $('#ctList', view), rFoot = $('#ctRFoot', view);
  let last = null, fresh = false, timer = null, tick = null, alive = true;
  let leftSig = '', rightMode = '', headSig = '';
  let selectedPath = -1, pathsSig = '';
  const rows = new Map();

  const dockDot = st => {
    const n = document.getElementById('dock-c');
    if (n) n.textContent = ACTIVE.includes(st) ? '●' : '';
  };

  /* The dial: which deadline it counts to depends on the phase. */
  const paintClock = () => {
    const c = $('#ctClock', left);
    if (!c || !last) return;
    const running = phase(last) === 'running';
    const end = running ? last.ends : last.deadline;
    if (!end) return;
    const span = running ? Math.max(60, end - (last.ran || end - 180)) : JOIN;
    const leftS = Math.max(0, end - now());
    const p = Math.min(1, leftS / span);
    const lbl = $('#ctLeft', c);
    if (lbl) lbl.textContent = running && leftS === 0 ? 'soon' : mmss(leftS);
    c.style.setProperty('--p', p.toFixed(4));
    const lit = Math.round(p * 60);
    c.querySelectorAll('.ck-ticks line').forEach((l, i) => l.classList.toggle('on', i < lit));
    c.classList.toggle('late', !running && leftS < 120);
  };

  const paintLeft = (v, st) => {
    const sig = JSON.stringify([fresh, st, v.command, v.error, v.kharej, v.best, v.host, v.suiteActive, st === 'idle' || fresh ? v.root : 0]);
    if (sig === leftSig) {
      if (st === 'running') { const s = $('#ctSettled', left); if (s) s.textContent = settled(v); }
      return;
    }
    leftSig = sig;
    const keep = ['ctHost','ctIPv4','ctIPv6'].map(id => [id, $('#' + id, left)?.value]);
    let html;
    if (fresh || st === 'idle') html = startPane(v);
    else if (st === 'starting' || st === 'waiting') html = waitPane(v);
    else if (st === 'running') html = runPane(v);
    else if (st === 'done') html = bestPane(v);
    else html = endPane(v);
    left.innerHTML = html;
    left.dataset.ph = fresh ? 'idle' : st;
    for (const [id,value] of keep) if (value !== undefined && $('#' + id,left)) $('#' + id,left).value = value;
    paintClock();
  };

  const paintRight = (v, st) => {
    const showRows = !fresh && (st === 'running' || st === 'done' || ((st === 'failed' || st === 'stopped') && v.rows?.length));
    const mode = (showRows ? 'rows' : (fresh ? 'idle' : st)) + ':' + (v.host || '');
    const all = v.rows || [];
    /* Keep failed and unsupported rows visible for the selected family. */
    const final = st === 'done';
    const shown = showRows ? all : [];

    if (mode !== rightMode) {
      rightMode = mode;
      rows.clear();
      list.innerHTML = showRows ? '' : v.error ? `<div class="ct-empty"><b>${esc(v.family || 'Path')} unavailable</b><small>${esc(v.error)}</small></div>` : emptyRight(st);
      list.classList.toggle('rows', showRows);
    }

    // head
    const count = s => all.filter(r => r.status === s).length;
    const liveRows = all.filter(r => r.status !== 'skipped');
    const tried = liveRows.reduce((a, r) => a + (r.status === 'testing' ? r.tried : (r.total || 60)), 0);
    const whole = liveRows.reduce((a, r) => a + (r.total || 60), 0) || 1;
    const pct = Math.round((tried / whole) * 100);
    const head = !showRows
      ? `<div class="ct-rt"><b>Transports</b><small>${st === 'waiting' || st === 'starting' ? 'standing by' : 'none yet'}</small></div>`
      : st === 'running'
        ? `<div class="ct-rt"><b>Transports</b><small>${esc(v.kharej || '')}</small><span class="sp"></span><span class="pc">${pct}%</span></div>
           <div class="ct-track"><i style="--w:${pct}%"></i></div>`
        : `<div class="ct-rt"><b>${final ? 'Path results' : 'Transports'}</b><span class="sp"></span>
            <span class="tl-pill ok"><i></i>${count('ok')} held</span>
            <span class="tl-pill wr"><i></i>${count('unstable')} unstable</span></div>`;
    if (head !== headSig) {
      const bar = rHead.querySelector('.ct-track i');
      if (bar && head.includes('ct-track')) {
        bar.style.setProperty('--w', pct + '%');
        const pc = rHead.querySelector('.pc'); if (pc) pc.textContent = pct + '%';
      } else rHead.innerHTML = head;
      headSig = head;
    }

    // foot: the selected path's down and skipped totals
    const hidden = final ? count('down') + count('skipped') : 0;
    rFoot.hidden = !hidden;
    if (hidden) {
      rFoot.innerHTML = `<span class="tl-pill er"><i></i>${count('down')} down</span>
        ${count('skipped') ? `<span class="tl-pill"><i></i>${count('skipped')} skipped</span>` : ''}
        <span class="tl-meta">see the rows for failure and unsupported-carrier details</span>`;
    }

    if (!showRows) return;
    if (final && !shown.length) {
      if (!list.querySelector('.ct-empty')) {
        list.innerHTML = `<div class="ct-empty"><b>No transport held</b><small>Every one of them was down or skipped on this path.</small></div>`;
        rows.clear();
      }
      return;
    }
    list.querySelector('.ct-empty')?.remove();

    /* Grouped by kind; best first once finished, in the order they were
       started while running so a row does not jump around under the eye. */
    const order = { ok: 0, unstable: 1, testing: 1, down: 2, skipped: 3 };
    const want = new Set(shown.map(keyOf));
    for (const [k, n] of rows) if (!want.has(k)) { n.remove(); rows.delete(k); }
    KINDS.forEach(g => {
      let items = shown.filter(r => r.kind === g.k);
      let grp = list.querySelector(`.ct-group[data-k="${g.k}"]`);
      if (!items.length) { grp?.remove(); return; }
      if (st !== 'running') {
        items = items.slice().sort((a, b) => (order[a.status] - order[b.status]) ||
          (a.gaming && b.gaming ? latencyScore(a) - latencyScore(b) : (b.mbps || 0) - (a.mbps || 0)));
      }
      if (!grp) {
        grp = document.createElement('div');
        grp.className = 'ct-group';
        grp.dataset.k = g.k;
        grp.innerHTML = `<div class="ct-gh"><b>${g.label}</b><small>${g.note}</small><span class="ln"></span></div>`;
        const later = KINDS.slice(KINDS.indexOf(g) + 1).map(x => list.querySelector(`.ct-group[data-k="${x.k}"]`)).find(Boolean);
        list.insertBefore(grp, later || null);
      }
      items.forEach((r, i) => {
        let n = rows.get(keyOf(r));
        if (!n) {
          n = document.createElement('div');
          n.innerHTML = rowHTML();
          n.style.setProperty('--d', `${Math.min(i, 12) * 45}ms`);
          rows.set(keyOf(r), n);
        }
        fillRow(n, r);
        const at = grp.children[i + 1];
        if (at !== n) grp.insertBefore(n, at || null);
      });
    });
  };

  const paint = v => {
    last = v;
    const st = phase(v);
    stateEl.textContent = { idle: 'Ready', starting: 'Starting', waiting: 'Waiting', running: 'Testing',
      done: 'Finished', failed: 'Failed', stopped: 'Stopped' }[st] || st;
    stateEl.className = 'cnt ' + (ACTIVE.includes(st) ? 'live' : st === 'done' ? 'ok' : st === 'failed' ? 'er' : '');
    dockDot(st);
    const stp = stepper(fresh ? 'idle' : st);
    if (steps.innerHTML !== stp) steps.innerHTML = stp;
    const paths = v.paths || [];
    const active = paths.findIndex(p => phase(p) === 'running');
    const recommended = paths.findIndex(p => p.host === v.best?.host);
    const at = selectedPath >= 0 && selectedPath < paths.length ? selectedPath : active >= 0 ? active : recommended >= 0 ? recommended : 0;
    const ps = JSON.stringify([fresh, st, paths.map(p => [p.host,p.state,p.error,p.best]),at,v.best]);
    if (ps !== pathsSig) {
      pathsSig = ps;
      $('#ctPaths',view).innerHTML = fresh || !paths.length ? '' : `<div class="tl-seg">${paths.map((p,i) =>
        `<button type="button" data-route="${i}" class="${i === at ? 'on' : ''}" aria-pressed="${i === at}"><b>${esc(p.family)} · ${esc(p.host)}</b><small>${esc(p.state)}${p.best?.tr ? ` · ${esc(p.best.tr)} · ${(p.best.mb || 0).toFixed(2)} ↓ / ${(p.best.upload_mb || 0).toFixed(2)} ↑ Mb/s · ${p.best.rt || 0} ms` : ''}</small></button>`).join('')}</div>
        ${ACTIVE.includes(st) ? '<button type="button" class="tl-btn" id="ctStopPaths">Stop all IP paths</button>' : ''}
        ${v.best?.tr ? `<p class="tl-meta">Recommended: ${esc(v.best.family)} · ${esc(v.best.host)} · ${esc(v.best.tr)}</p>` : ''}`;
    }
    const p = !fresh && !['idle','starting'].includes(st) ? paths[at] : null;
    const detail = p ? { ...v, ...p, state: phase(p) === 'unavailable' ? 'failed' : p.state, ran: p.started, best: p.best?.tr ? p.best : null } : v;
    if (ACTIVE.includes(st) && p && phase(p) === 'done') detail.suiteActive = true;
    paintLeft(detail, phase(detail));
    paintRight(detail, phase(detail));
  };

  /* The saved tests, as the menu's Test history prints them. Read when the
     page opens and again each time a test settles, which is when one is saved.
     A failure leaves what was there: this is a reference under the test, and
     must not take the test's own page down with it. */
  let histFor = '';
  const loadHistory = async () => {
    try {
      const h = await api.connTestHistory();
      $('#ctHistSum', view).textContent = historySummary(h);
      const rows = (h.compare || []).map(groupRow);
      $('#ctHistBody', view).innerHTML = (h.warning ? `<p class="tl-meta">${esc(h.warning)}</p>` : '') + (rows.length
        ? `<table class="ct-htab"><thead><tr><th>Transport</th><th>Path</th><th>Steady</th><th>Loss</th><th>RTT</th><th>Speed</th></tr></thead><tbody>${
          rows.map(r => `<tr><td><b>${esc(r.name)}</b> <small>${esc(r.kind)}</small>${r.gaming ? ' <span class="tl-pill"><i></i>gaming</span>' : ''}</td>
            <td>${esc(r.where || '—')} <small>${esc(r.preset)}</small></td><td>${esc(r.steady)}</td><td>${esc(r.loss || '—')}</td>
            <td>${esc(r.rtt || '—')}</td><td>${esc(r.speed || '—')}</td></tr>`).join('')}</tbody></table>
          <p class="tl-meta">Steady is how many saved runs held, not an uptime percentage. Tests stopped early and skipped rows are left out; a gaming test is compared only with other gaming tests.</p>`
        : '<p class="tl-meta">Run a test and its result stays here, so a transport can be compared across days.</p>');
    } catch (e) { if (!histFor) $('#ctHistSum', view).textContent = 'could not be read'; }
  };

  const load = async () => {
    try {
      const v = await api.connTest();
      paint(v);
      /* A test that has just settled has just been saved. */
      const key = ['done', 'failed', 'stopped'].includes(phase(v)) ? `${phase(v)}:${v.finished || v.started || ''}` : '';
      if (key !== histFor) { histFor = key; loadHistory(); }
    } catch (e) { if (!last) oops(e); }
  };

  const schedule = () => {
    clearTimeout(timer);
    if (!alive) return;
    timer = setTimeout(async () => { if (!document.hidden) await load(); schedule(); },
      ACTIVE.includes(last?.state) ? 2000 : 8000);
  };

  view.addEventListener('click', async ev => {
    const b = ev.target.closest('button');
    if (!b || !view.contains(b)) return;
    if (b.dataset.route !== undefined) { selectedPath = Number(b.dataset.route); paint(last); return; }
    if (b.dataset.path) {
      pathMode = b.dataset.path;
      b.parentElement.querySelectorAll('button').forEach(x => { x.classList.toggle('on', x === b); x.setAttribute('aria-pressed', String(x === b)); });
      $('#ctV4Field',view).hidden = !['ipv4','both'].includes(pathMode);
      $('#ctV6Field',view).hidden = !['ipv6','both'].includes(pathMode);
      $('#ctManualField',view).hidden = pathMode !== 'manual';
      return;
    }
    if (b.dataset.mode) {
      mode = b.dataset.mode;
      b.parentElement.querySelectorAll('button').forEach(x => { x.classList.toggle('on', x === b); x.setAttribute('aria-pressed', String(x === b)); });
      $('#ctModeNote',view).hidden = mode !== 'gaming';
      return;
    }
    if (b.dataset.scope !== undefined) {
      pick = b.dataset.scope === 'true';
      b.parentElement.querySelectorAll('button').forEach(x => { x.classList.toggle('on', x === b); x.setAttribute('aria-pressed', String(x === b)); });
      $('#ctPick',view).hidden = !pick;
      return;
    }
    if (b.dataset.p) {
      preset = b.dataset.p;
      b.parentElement.querySelectorAll('button').forEach(x => x.classList.toggle('on', x === b));
      return;
    }
    if (b.dataset.copy) {
      const src = $(b.dataset.copy, view);
      const ok = await copyText(src?.textContent.trim() || '');
      flashCopied(b.querySelector('span') || b, ok);
      if (!ok) toast('The browser would not copy it — select the line and copy it by hand.', true);
      return;
    }
    if (b.id === 'ctNew') { fresh = true; leftSig = ''; paint(last || { state: 'idle' }); return; }
    if (b.id === 'ctStart') {
      const host = $('#ctHost', view)?.value.trim();
      const ipv4 = $('#ctIPv4',view)?.value.trim() || '';
      const ipv6 = $('#ctIPv6',view)?.value.trim() || '';
      if ((pathMode === 'manual' && !host) || (['ipv4','both'].includes(pathMode) && !ipv4) || (['ipv6','both'].includes(pathMode) && !ipv6)) {
        toast('Enter an address for each selected IP path.',true); return;
      }
      b.disabled = true;
      b.innerHTML = `${ICON.play}Starting…`;
      try {
        fresh = false; selectedPath = -1;
        paint(await api.connTestStart({ host, preset, path: pathMode, ipv4, ipv6, only: pick ? [...chosen] : [], mode }));
        schedule();
      } catch (e) { oops(e); b.disabled = false; b.innerHTML = `${ICON.play}Start the test`; }
      return;
    }
    if (b.id === 'ctStop' || b.id === 'ctStopPaths') {
      if (!await confirmBox({ title: 'Stop the test?', body: 'Every test tunnel here is taken down; the kharej stops too.', go: 'Stop' })) return;
      try { paint(await api.connTestStop()); toast('Stopping the test…'); } catch (e) { oops(e); }
      setTimeout(load, 1200);
    }
  });

  /* A ticked transport joins the test's limit; the repaint on the next poll
     reads it back from `chosen`, so ticking one is never lost to it. */
  view.addEventListener('change', e => {
    const box = e.target.closest?.('input[data-t]');
    if (!box) return;
    if (box.checked) chosen.add(box.dataset.t); else chosen.delete(box.dataset.t);
  });

  /* The dial moves every second between polls. */
  tick = setInterval(paintClock, 1000);

  loadHistory();
  load().then(schedule);
  ctx.setTeardown(() => { alive = false; clearTimeout(timer); clearInterval(tick); });
}
