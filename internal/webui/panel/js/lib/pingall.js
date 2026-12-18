/* Ping all — one line a tunnel, as the menu and the Telegram bot print it:
 * what the path to the far end measured, or why nothing was. */

/* A row from /api/pingall as the line shown for it and the icon beside it. */
export function pingLine(row) {
  switch (row.result) {
    case 'good':
      return { icon: 'check', text: `${row.name} — ${row.ms} ms · loss ${Math.round(row.loss || 0)}%` };
    case 'lossy':
      return { icon: 'warn', text: `${row.name} — ${row.ms} ms · loss ${Math.round(row.loss || 0)}%` };
    case 'silent':
      return { icon: 'warn', text: `${row.name} — no reply (${row.target})` };
    default:
      return { icon: 'logs', text: `${row.name} — not connected` };
  }
}

/* The sentence above the lines. */
export function pingSummary(v) {
  const rows = v.rows || [];
  if (!rows.length) return 'No tunnels configured.';
  const down = rows.filter(r => r.result === 'silent').length;
  const lossy = rows.filter(r => r.result === 'lossy').length;
  const parts = [`${rows.length} tunnel${rows.length === 1 ? '' : 's'} measured`];
  if (down) parts.push(`${down} not answering`);
  if (lossy) parts.push(`${lossy} losing packets`);
  if (v.more) parts.push(`${v.more} more not listed`);
  return parts.join(' · ') + '.';
}
