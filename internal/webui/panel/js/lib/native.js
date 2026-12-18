/* AmneziaWG and kernel tunnels, made from the panel.
 *
 * Two questions, as the menu asks them: which kind, then that kind's own fields.
 * What differs between kinds is only which fields exist — AmneziaWG waits for
 * the kharej to dial in, so it has no kharej address; a kernel tunnel needs both
 * servers' addresses; the ones that carry IPv6 inside have no forwarded ports —
 * so that is all this decides. The values a blank form starts with come from the
 * server, which picks a free subnet and a free name. */

import { esc } from './dom.js';

const isAWG = kind => kind === 'awg';

/* The fields of the second question, filled from the server's defaults. m is
 * the method's own entry from the server's list. */
export function nativeFields(kind, m, d = {}) {
  const f = [
    { key: 'name', label: 'Tunnel name', value: d.name || '' },
    { key: 'localHost', label: 'This server\'s public IP (Iran)', value: d.localHost || '', placeholder: '203.0.113.5',
      hint: 'The literal address the kharej reaches this server on.' },
  ];
  if (!isAWG(kind)) {
    f.push({ key: 'remoteHost', label: 'Kharej server IPv4', placeholder: '198.51.100.7',
             hint: 'Both ends are named: a kernel tunnel has no handshake to learn it from.' });
  }
  if (isAWG(kind) || (m && m.udpPort)) {
    f.push({ key: 'port', label: 'UDP port', type: 'number', value: d.port || '',
             hint: isAWG(kind) ? 'Open this UDP port to the kharej.' : 'Blank takes 5555.' });
  }
  f.push({ key: 'localIp', label: 'This end\'s tunnel address', value: d.localIp || '' },
         { key: 'peerIp', label: 'Kharej tunnel address', value: d.peerIp || '' });
  if (!isAWG(kind)) f.push({ key: 'mtu', label: 'MTU', type: 'number', value: d.mtu || '' });
  if (kind === 'xgre') {
    f.push({ key: 'greKey', label: 'GRE key', type: 'number', value: '0', hint: '0 derives one from the tunnel, so both ends agree.' });
  }
  if (!(m && m.innerV6Only)) {
    f.push({ key: 'ports', label: 'Forwarded ports (optional)', placeholder: '443, 8080=80',
             hint: 'Users connect to these on this server; they reach the kharej\'s tunnel address.' },
           { key: 'acceptUdp', label: 'Carry UDP on those ports too', type: 'check', value: false });
  }
  return f;
}

/* What is cheap to refuse before the server is asked. Returns the sentence, or
 * '' when the answers can go. */
export function nativeProblem(kind, v) {
  if (!/^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$/.test(v.name || '')) return 'The name may use letters, digits, dots and dashes (up to 40).';
  if (!(v.localHost || '').trim()) return 'Type this server\'s public IP.';
  if (!isAWG(kind) && !(v.remoteHost || '').trim()) return 'Type the kharej server\'s IPv4 address.';
  const port = v.port === undefined || v.port === '' ? 0 : Number(v.port);
  if (!Number.isInteger(port) || port < 0 || port > 65535) return 'The UDP port must be 1 to 65535.';
  return '';
}

/* The request the server takes, from the answers. */
export function nativePayload(kind, v) {
  const num = x => (x === undefined || x === '' ? 0 : Number(x));
  return {
    kind,
    name: (v.name || '').trim(),
    localHost: (v.localHost || '').trim(),
    remoteHost: (v.remoteHost || '').trim(),
    port: num(v.port),
    localIp: (v.localIp || '').trim(),
    peerIp: (v.peerIp || '').trim(),
    mtu: num(v.mtu),
    ports: (v.ports || '').trim(),
    acceptUdp: !!v.acceptUdp,
    greKey: num(v.greKey),
  };
}

/* The fields as rows of the Add form's Direct step. They carry data-nf, not a
 * name: the form's own collector reads names, and these are posted to their own
 * endpoint by readNative below. */
export function nativeRows(fields) {
  return fields.map(f => {
    if (f.type === 'check') {
      return `<div class="tg3 full"><div class="tx"><b>${esc(f.label)}</b></div>
        <label class="nfchk"><input type="checkbox" data-nf="${esc(f.key)}"${f.value ? ' checked' : ''}></label></div>`;
    }
    return `<div class="f3 full"><label>${esc(f.label)}</label>
      <input data-nf="${esc(f.key)}" type="${f.type === 'number' ? 'number' : 'text'}"
        value="${esc(String(f.value ?? ''))}" placeholder="${esc(f.placeholder || '')}">
      ${f.hint ? `<div class="hint">${esc(f.hint)}</div>` : ''}</div>`;
  }).join('');
}

/* The answers on screen, as nativeProblem and nativePayload take them. */
export function readNative(box) {
  const v = {};
  box.querySelectorAll('[data-nf]').forEach(n => {
    v[n.dataset.nf] = n.type === 'checkbox' ? n.checked : n.value;
  });
  return v;
}
