/* Assistant — connect an AI to this server, and to the other one.
 *
 * `backpack --mcp` answers an assistant over standard input and output, the
 * Model Context Protocol. The assistant starts it itself, over ssh for a server
 * that is not the machine it runs on, so there is nothing new to expose: no
 * port, no token. Add one entry per server and it reads both sides of a tunnel
 * at once. Every tool only reads. See internal/webui/mcptools.go.
 *
 * Every app spells the same ssh command its own way, so the page asks which one
 * is used and writes it in that spelling. A chat that cannot run local servers
 * is given the report as text to paste instead.
 *
 * Laid out like Path analysis: what to choose on the left, what to do with it
 * on the right.
 */

import { $, $$, esc, copyText, flashCopied } from '../lib/dom.js';
import * as api from '../api.js';
import * as store from '../store.js';
import { oops } from '../ui/toast.js';

const BIN = '/usr/local/bin/backpack';

/* BatchMode: a password prompt nobody can see would hang the app; with a key it
   connects, without one it fails and says why. */
const sshArgs = (s, o) => ['-o', 'BatchMode=yes', ...(o.port === '22' ? [] : ['-p', o.port]),
  `root@${s.host}`, BIN, '--mcp', ...(o.open ? ['--mcp-unmasked'] : [])];

const mcpServers = (servers, o) => JSON.stringify({ mcpServers: Object.fromEntries(servers.map(s =>
  [`backpack-${s.side}`, { command: 'ssh', args: sshArgs(s, o) }])) }, null, 2);

const perServer = line => (servers, o) => servers.map(s => line(`backpack-${s.side}`, sshArgs(s, o))).join('\n');

/* id, name, where the text goes, the text. */
const APPS = [
  ['claude-code', 'Claude Code', 'Run in a terminal', perServer((n, a) => `claude mcp add --scope user ${n} -- ssh ${a.join(' ')}`)],
  ['claude', 'Claude Desktop', 'Settings → Developer → Edit Config, then restart', mcpServers],
  ['codex', 'ChatGPT · Codex', 'Run in a terminal. The ChatGPT desktop app shares it', perServer((n, a) => `codex mcp add ${n} -- ssh ${a.join(' ')}`)],
  ['gemini', 'Gemini CLI', 'Add to ~/.gemini/settings.json', mcpServers],
  ['cursor', 'Cursor', 'Add to ~/.cursor/mcp.json', mcpServers],
  ['vscode', 'VS Code', 'Run in a terminal', perServer((n, a) => `code --add-mcp '${JSON.stringify({ name: n, type: 'stdio', command: 'ssh', args: a })}'`)],
  ['other', 'Other app', 'Most MCP apps take this', mcpServers],
  ['chat', 'Web chat', '', null],
];

const ASKS = [
  'Why does this tunnel drop in the evening?',
  'Check both servers and write a report.',
  'What did the firewall change do?',
];

/* Kept for the visit, so leaving the page does not lose what was typed. */
const form = { app: 'claude-code', iran: '', kharej: '', port: '22', open: false };

const hostOf = v => v.replace(/[^A-Za-z0-9.:_-]/g, '');

/* Both ends as the tunnels know them, for the fields nobody has typed in. */
function known() {
  const list = store.get().tunnels || [];
  /* One tunnel that knows both ends, so the pair belongs together. */
  const both = list.find(t => t.iranIP && t.kharejIP);
  if (both) return { iran: both.iranIP, kharej: both.kharejIP };
  return { iran: list.find(t => t.iranIP)?.iranIP || '', kharej: list.find(t => t.kharejIP)?.kharejIP || '' };
}

export function assistantView(ctx) {
  const view = $('#view');
  const k = known();
  view.innerHTML = `<div class="tl-page as">
    <div class="sech2 tl-head"><h2>Assistant</h2><span class="cnt ok">Read-only</span><span class="sp"></span></div>
    <div class="ct-duo">
      <section class="tl-card ct-l"><div class="ct-l-in">
        <span class="ct-kick">Your AI</span>
        <div class="pa-pick as-pick">${APPS.map(([id, name]) =>
          `<button type="button" data-app="${id}" class="${form.app === id ? 'on' : ''}" aria-pressed="${form.app === id}"><b>${name}</b></button>`).join('')}</div>
        <div id="asServers" class="as-servers">
          <span class="ct-kick">Servers</span>
          <div class="as-pair">
            <label class="tl-f ct-field"><span>Iran</span><input id="asIran" type="text" value="${esc(form.iran || k.iran)}" placeholder="IRAN_IP" autocomplete="off" spellcheck="false"></label>
            <label class="tl-f ct-field"><span>Kharej</span><input id="asKharej" type="text" value="${esc(form.kharej || k.kharej)}" placeholder="KHAREJ_IP" autocomplete="off" spellcheck="false"></label>
          </div>
          <label class="tl-f ct-field as-port"><span>SSH port</span><input id="asPort" type="text" inputmode="numeric" value="${esc(form.port)}" autocomplete="off"></label>
        </div>
        <label class="pa-mask"><input type="checkbox" id="asOpen" ${form.open ? 'checked' : ''}> Show real names and IPs</label>
        <div class="tl-note wr" id="asWarn" ${form.open ? '' : 'hidden'}>They go to your AI provider.</div>
      </div></section>
      <section class="tl-card ct-r">
        <div class="ct-rh"><div class="ct-rt"><b>Setup</b><small id="asName"></small></div></div>
        <div class="as-body" id="asBody"></div>
      </section>
    </div>
  </div>`;

  const body = $('#asBody', view);
  let report = '', reportErr = '', tools = null, alive = true;

  const opts = () => ({ port: /^\d{1,5}$/.test(form.port) ? form.port : '22', open: form.open });
  const servers = () => [['iran', 'asIran'], ['kharej', 'asKharej']].map(([side, id]) =>
    ({ side, host: hostOf($('#' + id, view).value) || `${side.toUpperCase()}_IP` }));

  /* A flag stays on one line: wrapped at its own hyphen, "-v" reads as two. */
  const code = text => `<div class="as-code"><pre>${esc(text).replace(/(^|\s)(-[\w-]{1,24})/g, '$1<span>$2</span>')}</pre>
    <button type="button" class="tl-btn sm" data-copy>Copy</button></div>`;
  const step = (n, title, inner) => `<div class="as-step"><span class="n">${n}</span>
    <div><b>${title}</b>${inner}</div></div>`;

  const mcpSteps = app => {
    const [, name, where, build] = app, o = opts(), list = servers();
    const p = o.port === '22' ? '' : `-p ${o.port} `;
    return step(1, 'SSH key', `<p>Once, on your computer. No key yet? Run <code>ssh-keygen</code> first.</p>
        ${code(list.map(s => `ssh-copy-id ${p}root@${s.host}\nssh ${p}root@${s.host} ${BIN} -v`).join('\n'))}
        <p>Each <code>ssh</code> line must print a version. Windows: add your key to <code>authorized_keys</code>.</p>`)
      + step(2, `Add to ${name}`, `<p>${where}.</p>${code(build(list, o))}`)
      + step(3, 'Ask', `<div class="as-asks">${ASKS.map(q => `<button type="button" data-ask>${q}</button>`).join('')}</div>`)
      + `<details class="as-more"><summary>Iran unreachable over SSH?</summary>
          <p>Add only the kharej. Then, on the Iran server:</p>
          ${code('sudo backpack assistant enable --tunnel TUNNEL_NAME')}
          <p>Run the line it prints on the kharej, and ask with <code>server: iran</code>.</p></details>
        <details class="as-more"><summary>What it can read</summary>
          <div class="as-tools">${tools === null ? 'Reading…' : tools.length
            ? tools.map(t => `<code title="${esc(t.description)}">${esc(t.name)}</code>`).join('')
            : 'Could not read the list.'}</div></details>`;
  };

  const chatSteps = () => step(1, 'Build the report', `<p>This server only. For both, build it on each.</p>
      <button type="button" class="tl-btn solid" data-build>${report ? 'Build again' : 'Build report'}</button>
      ${reportErr ? `<div class="tl-note wr">${esc(reportErr)}</div>` : ''}`)
    + step(2, 'Copy it', report ? code(report) : '<p>Nothing built yet.</p>')
    + step(3, 'Paste into any AI chat', `<div class="as-asks">${ASKS.slice(0, 2).map(q => `<button type="button" data-ask>${q}</button>`).join('')}</div>`);

  const paint = () => {
    const app = APPS.find(a => a[0] === form.app) || APPS[0];
    const open = $$('details', body).map(d => d.open);
    $('#asServers', view).hidden = app[0] === 'chat';
    $('#asName', view).textContent = app[1];
    $('#asWarn', view).hidden = !form.open;
    body.innerHTML = app[0] === 'chat' ? chatSteps() : mcpSteps(app);
    $$('details', body).forEach((d, i) => { d.open = !!open[i]; });
  };

  const build = async () => {
    reportErr = '';
    try { report = (await api.report(!form.open)).text; }
    catch (e) { report = ''; reportErr = `Could not build it: ${e.message || e}`; }
    if (alive) paint();
  };

  view.querySelector('.ct-l').addEventListener('click', e => {
    const b = e.target.closest('[data-app]');
    if (!b) return;
    form.app = b.dataset.app;
    $$('[data-app]', view).forEach(o => {
      o.classList.toggle('on', o === b);
      o.setAttribute('aria-pressed', String(o === b));
    });
    paint();
  });
  view.querySelector('.ct-l').addEventListener('input', e => {
    const key = { asIran: 'iran', asKharej: 'kharej', asPort: 'port' }[e.target.id];
    if (key) form[key] = e.target.value.trim();
    if (e.target.id === 'asOpen') { form.open = e.target.checked; report = ''; }
    paint();
  });
  body.addEventListener('click', e => {
    const b = e.target.closest('button');
    if (!b) return;
    if (b.matches('[data-build]')) { build(); return; }
    const text = b.matches('[data-copy]') ? b.parentElement.querySelector('pre').textContent
      : b.matches('[data-ask]') ? b.textContent : '';
    if (text) { copyText(text); flashCopied(b); }
  });

  paint();
  api.assistant().then(d => { tools = d.tools || []; if (alive) paint(); })
    .catch(e => { tools = []; if (alive) { paint(); oops(e); } });
  ctx.setTeardown?.(() => { alive = false; });
}
