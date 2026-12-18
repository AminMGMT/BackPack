/* Server tuning — what the Manage screen's card says about the host.
 *
 * The state comes from the server (/api/manage, "tuning"); this only words it,
 * as the menu's Optimize screen does, and says why a button is unavailable
 * rather than leaving it to fail. */

/* Why the card cannot act, or '' when it can. */
export function tuningBlock(t) {
  if (!t) return 'Reading this server…';
  if (!t.linux) return 'Host tuning is only supported on Linux.';
  if (!t.root) return 'The panel is not running as root, so it cannot change kernel settings.';
  return '';
}

/* The high-concurrency profile as a line. */
export function highConcurrencyText(t) {
  if (!t) return '';
  return t.highConcurrency
    ? `On — source ports ${t.highConcurrencyRange}`
    : 'Off — the kernel keeps its own source-port range';
}
