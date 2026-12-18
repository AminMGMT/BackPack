/* Review changes — the list shown before an edit is written, as the menu's
 * Review Changes prints it: each setting, what it was and what it becomes.
 * Credentials never reach it; the server hides them. */

/* One change as the line the dialog shows. */
export function changeLine(c) {
  return { icon: 'logs', text: `${c.field}: ${c.before} → ${c.after}` };
}

/* What to say when the edit is not a change. The server answers "nothing to
 * change" for a form that matches the tunnel, and an empty list for a form that
 * differs only in layout. */
export function isNoChange(err, changes) {
  if (changes && !changes.length) return true;
  return /nothing to change/i.test(String((err && err.message) || err || ''));
}
