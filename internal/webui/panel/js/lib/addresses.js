/* Changing the Iran server's address on a kharej tunnel, and adding a backup one.
 *
 * The Edit form already has both fields, but finding them means opening the whole
 * form for what is one value. These are the two quick ways in — say only the new
 * address — and what is checked here is what is cheap to say before a restart's
 * worth of waiting: that what was typed is an address at all, and is not one the
 * tunnel already has. Whether it is reachable is the tunnel's to find out. */

const V4 = /^(25[0-5]|2[0-4]\d|1?\d?\d)(\.(25[0-5]|2[0-4]\d|1?\d?\d)){3}$/;
const NAME = /^(?=.{1,253}$)[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$/i;

/* Splits what was typed into { host, port }, port being '' when there is none.
 * Returns { error } for anything that is not an address. */
function parseAddress(raw) {
  let s = String(raw || '').trim();
  if (!s) return { error: 'Type the address.' };
  let host = s;
  let port = '';
  if (s.startsWith('[')) {
    const end = s.indexOf(']');
    if (end < 0) return { error: `"${s}" has an opening [ and no closing ].` };
    host = s.slice(1, end);
    const rest = s.slice(end + 1);
    if (rest) {
      if (!rest.startsWith(':')) return { error: `"${s}" has something after the ] that is not a port.` };
      port = rest.slice(1);
    }
  } else if ((s.match(/:/g) || []).length === 1) {
    [host, port] = s.split(':');
  }
  if (port !== '' && !(/^\d{1,5}$/.test(port) && +port >= 1 && +port <= 65535)) {
    return { error: `"${port}" is not a port.` };
  }
  const isV6 = host.includes(':') && /^[0-9a-f:.]+$/i.test(host) && (host.match(/:/g) || []).length >= 2;
  const looksV4 = /^[\d.]+$/.test(host);
  if (isV6 || (looksV4 && V4.test(host)) || (!looksV4 && NAME.test(host))) {
    return { host: host.toLowerCase(), port };
  }
  return { error: `"${s}" is not an IP address or a hostname.` };
}

/* The same address, the way a tunnel's config spells it. */
const spell = ({ host, port }) => {
  const h = host.includes(':') ? `[${host}]` : host;
  return port ? `${h}:${port}` : host.includes(':') ? host : h;
};

/* The Iran address to switch the tunnel to. The tunnel keeps its own port, so a
 * port typed here would be silently dropped — better to say so than to let
 * someone think they moved it. current is the tunnel's present "host:port". */
export function newIranAddress(text, current) {
  const a = parseAddress(text);
  if (a.error) return a;
  if (a.port) return { error: `Type only the address. The tunnel keeps its port (${a.port} here is not used); the port is changed under Edit.` };
  const now = parseAddress(String(current || '').replace(/^\[?([^\]]*)\]?(:\d+)?$/, (m, h) => h));
  if (!now.error && now.host === a.host) return { error: 'The tunnel already uses this address.' };
  return { host: a.host };
}

/* A backup address to add to a tunnel's list. main is the tunnel's present
 * "host:port"; have is its backup addresses, an array. Returns the one to add,
 * spelled as the config takes it — with a port only if one was typed — and
 * the new whole list as a comma-separated string. */
export function addBackupAddress(text, main, have) {
  const a = parseAddress(text);
  if (a.error) return a;
  const same = (x, y) => x.host === y.host && (!x.port || !y.port || x.port === y.port);
  const known = [main, ...(have || [])].map(parseAddress).filter(x => !x.error);
  if (known.some(k => same(k, a))) return { error: 'The tunnel already has this address.' };
  const value = spell(a);
  return { value, list: [...(have || []), value].join(', ') };
}
