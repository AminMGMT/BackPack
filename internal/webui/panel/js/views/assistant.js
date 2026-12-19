/* Assistant — connect an AI assistant to this server, and to the other one.
 *
 * `backpack --mcp` answers an assistant over standard input and output. The
 * assistant starts it itself, over ssh for a server that is not the machine it
 * runs on, so there is nothing new to expose: no port, no token. Add one entry
 * per server — the Iran one and the kharej one — and the assistant reads both
 * sides of the same tunnel at once, which is what a report about a path needs.
 * Every tool only reads. See internal/webui/mcptools.go.
 */

import { $, esc, copyText, flashCopied } from '../lib/dom.js';
import * as api from '../api.js';

const entry = (name, host, open) => `    "${name}": {
      "command": "ssh",
      "args": ["root@${host}", "backpack", "--mcp"${open ? ', "--mcp-unmasked"' : ''}]
    }`;

export function assistantView(ctx) {
  const view = $('#view');
  view.innerHTML = `<div class="tl-page as">
    <div class="sech2 tl-head"><h2>Assistant</h2><span class="sp"></span></div>
    <p class="tl-sub">Let an AI assistant read both ends of your tunnels and write the technical report: where a route is failing, what a firewall change did, what kind of filtering the measurements resemble. It can only read. It cannot change a setting, restart a tunnel or run a command.</p>

    <section class="tl-card as-step">
      <b>1 · Add each server to your assistant</b>
      <p class="tl-sub">Put the Iran server and the kharej server in as two entries. The assistant starts <code>backpack --mcp</code> on each over ssh, so it needs the same ssh access you have and nothing else.</p>
      <label class="as-open"><input type="checkbox" id="asOpen"> Show it real tunnel names and full addresses</label>
      <p class="as-warn" id="asWarn" hidden>What the assistant reads goes to whoever runs it. By default tunnel names are shown as tunnel-1, tunnel-2 and the host part of every address is hidden; the provider's network stays visible, which is what a report about filtering needs.</p>
      <div class="as-fields">
        <label>Iran server<input id="asIran" type="text" placeholder="IRAN_SERVER_IP" autocomplete="off"></label>
        <label>Kharej server<input id="asKharej" type="text" placeholder="KHAREJ_SERVER_IP" autocomplete="off"></label>
      </div>
      <div class="as-rh"><b>For Claude Desktop — claude_desktop_config.json</b><button class="tl-btn" id="asCopyJson">Copy</button></div>
      <pre id="asJson"></pre>
      <div class="as-rh"><b>For Claude Code — two commands</b><button class="tl-btn" id="asCopyCli">Copy</button></div>
      <pre id="asCli"></pre>
    </section>

    <section class="tl-card as-step">
      <b>If the Iran server cannot be reached from outside — use a tunnel</b>
      <p class="tl-sub">Add only the kharej server above. The Iran server's monitor then connects to it <em>through one of your tunnels</em> and the assistant asks it the same questions, by adding <code>server: iran</code>. Nothing new is opened to the internet: the link is a loopback port on each side, and the two prove a shared secret to each other. On the Iran server:</p>
      <pre>sudo backpack assistant enable --tunnel TUNNEL_NAME</pre>
      <p class="tl-sub">It adds that forwarded port to the tunnel (the tunnel restarts once) and prints one line to run on the kharej server:</p>
      <pre>sudo backpack assistant join 'bpa1.…'</pre>
      <p class="tl-sub">The link comes up within a minute of the assistant starting; the <code>iran_link</code> tool says whether it has. <code>backpack assistant status</code> shows each end, and <code>backpack assistant disable</code> on both removes it.</p>
    </section>

    <section class="tl-card as-step">
      <b>2 · Ask</b>
      <p class="tl-sub">For example: <em>“Look at both servers and tell me why the tunnel between them drops in the evening, and what kind of filtering this looks like.”</em> or <em>“The firewall changed an hour ago — what did it do to my tunnels?”</em></p>
    </section>

    <section class="tl-card as-step"><b>What it can read</b><div id="asTools" class="as-tools"><span class="tl-sub">Reading…</span></div></section>
  </div>`;

  const iran = $('#asIran', view), kharej = $('#asKharej', view), open = $('#asOpen', view);
  const json = () => `{\n  "mcpServers": {\n${[
    entry('backpack-iran', iran.value.trim() || 'IRAN_SERVER_IP', open.checked),
    entry('backpack-kharej', kharej.value.trim() || 'KHAREJ_SERVER_IP', open.checked),
  ].join(',\n')}\n  }\n}`;
  const cli = () => ['iran', 'kharej'].map(side => {
    const host = (side === 'iran' ? iran : kharej).value.trim() || `${side.toUpperCase()}_SERVER_IP`;
    return `claude mcp add backpack-${side} -- ssh root@${host} backpack --mcp${open.checked ? ' --mcp-unmasked' : ''}`;
  }).join('\n');
  const paint = () => {
    $('#asJson', view).textContent = json();
    $('#asCli', view).textContent = cli();
    $('#asWarn', view).hidden = !open.checked;
  };
  [iran, kharej, open].forEach(n => n.addEventListener('input', paint));
  paint();
  $('#asCopyJson', view).addEventListener('click', e => { copyText(json()); flashCopied(e.currentTarget); });
  $('#asCopyCli', view).addEventListener('click', e => { copyText(cli()); flashCopied(e.currentTarget); });

  api.assistant().then(d => {
    $('#asTools', view).innerHTML = (d.tools || []).map(t =>
      `<div><code>${esc(t.name)}</code><span>${esc(t.description)}</span></div>`).join('');
  }).catch(() => { $('#asTools', view).innerHTML = '<span class="tl-sub">The list could not be read.</span>'; });
}
