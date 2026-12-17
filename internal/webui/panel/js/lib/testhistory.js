/* The saved Connection Tests, turned into what the panel's "Earlier tests"
 * table shows. The server compares; this only words it, the way the menu's
 * Compare does: steady runs are samples, not an uptime percentage. */

const GAMING = '+gaming';

/* "turbo+gaming" is a gaming test of the turbo preset (see SaveConnTestHistory):
 * the label drops the suffix and the flag carries it. */
function presetLabel(preset) {
  const p = String(preset || 'unknown');
  return p.endsWith(GAMING)
    ? { label: p.slice(0, -GAMING.length) || 'unknown', gaming: true }
    : { label: p, gaming: false };
}

/* One comparison group as the cells of a row. Loss and RTT appear only when
 * something was measured; a speed only when a healthy run gave one, so a gaming
 * group, which never measures speed, shows none. */
export function groupRow(g) {
  const { label, gaming } = presetLabel(g.preset);
  const kind = g.kind ? g.kind[0].toUpperCase() + g.kind.slice(1) : '';
  return {
    name: g.name || g.transport || '?',
    kind,
    where: [g.family, g.host].filter(Boolean).join(' · '),
    preset: label,
    gaming,
    steady: `${g.steady || 0}/${g.runs || 0} runs`,
    loss: g.sent > 0 ? `${Number(g.loss_pct || 0).toFixed(2)}% lost` : '',
    rtt: g.rtt_echoes > 0 ? `${Math.round(g.rtt_ms)} ms` : '',
    speed: g.speed_samples > 0
      ? `${Number(g.median_download_mbps).toFixed(1)} ↓ / ${Number(g.median_upload_mbps).toFixed(1)} ↑ Mb/s`
      : '',
  };
}

/* The one line above the table: how much is saved. */
export function historySummary(h) {
  const runs = (h && h.runs) || [];
  if (!runs.length) return 'Nothing saved yet — a finished test is kept here.';
  const partial = runs.filter(r => !r.complete).length;
  return `${runs.length} saved test${runs.length === 1 ? '' : 's'}`
    + (partial ? `, ${partial} stopped early and left out of the comparison` : '');
}
