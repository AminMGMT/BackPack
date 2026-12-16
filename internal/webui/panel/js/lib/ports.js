/* Adding forwarded ports to a tunnel that already has some.
 *
 * The Edit form asks for the whole list, so adding one port means copying the
 * others out and back. This is the other way in: say only what is new, and the
 * rest of the list is kept as it is. What the server will accept is the
 * server's to say — it reads every port — so this only does the two things
 * that are cheap to say before asking: it splits what was typed, and it refuses
 * a port the tunnel already forwards, which the server would also refuse but
 * only after a restart's worth of waiting. */

/* The port a user connects to: the part before "=", and after any address.
 * "443=127.0.0.1:8080" is port 443; "1.2.3.4:443" is too. */
function publicPort(entry) {
  return String(entry).split('=')[0].split(':').pop().trim();
}

/* have is the tunnel's current list, a comma-separated string. text is what was
 * typed: one entry, or several separated by commas, spaces or line breaks.
 * Returns the whole new list to send, or an error to show where it was typed. */
export function addPorts(text, have) {
  const wanted = String(text || '').split(/[\s,]+/).map(x => x.trim()).filter(Boolean);
  if (!wanted.length) return { error: 'Type the port to add.' };
  const current = String(have || '').split(',').map(x => x.trim()).filter(Boolean);
  const seen = new Set(current.map(publicPort));
  for (const entry of wanted) {
    const port = publicPort(entry);
    if (!port) return { error: `"${entry}" has no port in it.` };
    if (seen.has(port)) return { error: `Port ${port} is already forwarded.` };
    seen.add(port);
  }
  return { list: [...current, ...wanted].join(','), added: wanted };
}
