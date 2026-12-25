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
    <p class="tl-sub">Your AI reads both servers and writes a report. Read-only.</p>

    <section class="tl-card as-step">
      <b>1 · Add both servers</b>
      <p class="tl-sub">Two entries. Each runs <code>backpack --mcp</code> over ssh.</p>
      <label class="as-open"><input type="checkbox" id="asOpen"> Show real names and addresses</label>
      <p class="as-warn" id="asWarn" hidden>Goes to your AI provider. Names and addresses are hidden by default.</p>
      <div class="as-fields">
        <label>Iran server<input id="asIran" type="text" placeholder="IRAN_SERVER_IP" autocomplete="off"></label>
        <label>Kharej server<input id="asKharej" type="text" placeholder="KHAREJ_SERVER_IP" autocomplete="off"></label>
      </div>
      <div class="as-rh"><b>For Claude Desktop — claude_desktop_config.json</b><button class="tl-btn" id="asCopyJson">Copy</button></div>
      <pre id="asJson"></pre>
      <div class="as-rh"><b>Claude Code</b><button class="tl-btn" id="asCopyCli">Copy</button></div>
      <pre id="asCli"></pre>
    </section>

    <section class="tl-card as-step">
      <b>Iran unreachable? Use a tunnel</b>
      <p class="tl-sub">Add only the kharej above; Iran connects <em>through one of your tunnels</em>. Ask with <code>server: iran</code>. On the Iran server:</p>
      <pre>sudo backpack assistant enable --tunnel TUNNEL_NAME</pre>
      <p class="tl-sub">It prints one line for the kharej:</p>
      <pre>sudo backpack assistant join 'bpa1.…'</pre>
      <p class="tl-sub">Ready in a minute. Check: <code>backpack assistant status</code>. Remove: <code>backpack assistant disable</code> on both.</p>
    </section>

    <section class="tl-card as-step">
      <b>2 · Ask</b>
      <p class="tl-sub">For example: <em>“Why does this tunnel drop in the evening?”</em> or <em>“What did the firewall change do?”</em></p>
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
      `<div title="${esc(t.description)}"><code>${esc(t.name)}</code></div>`).join('');
  }).catch(() => { $('#asTools', view).innerHTML = '<span class="tl-sub">Could not read the list.</span>'; });
}
