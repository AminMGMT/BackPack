/* The only place the panel talks to the server.
 *
 * Every function here is one route the Go server already serves, named after
 * it. Nothing else in the panel calls fetch(), so a route that changes shape
 * breaks in one file instead of ten.
 *
 * There is one code path and it is the real one. The panel used to carry a
 * second — a directory of fixtures, chosen by a flag — which was how the screens
 * were drawn before the server existed. It outlived its purpose twice over: the
 * fixtures were never shipped inside the binary, so forcing that mode on a real
 * panel fetched files that are not there and drew an empty server over a busy
 * one; and having somewhere for made-up numbers to come from is what let so
 * many of them survive on screens that were supposed to have been wired up.
 */

/* Where this panel is served from.
 *
 * The whole panel lives under one unguessable path segment, so every address
 * it asks for has to carry it. It is read from the document rather than
 * assumed, because the server is what decides it — and it is applied here,
 * once, because this is the only file that talks to the server. A view that
 * built its own URL would be the one that breaks. */
const BASE = document.documentElement.dataset.base || '';

/* at() turns a route into an address on this panel. Every path in this file is
   written as the route the Go server registers, and this is what puts it where
   the panel actually answers. */
const at = path => BASE + path;

/* A refusal that has one specific remedy says so in a header, and it is carried
   on the error rather than read back out of the sentence. The words are for a
   person; rewording them must not quietly take the button away. */
async function refusal(r) {
  const e = new Error(await r.text() || r.statusText);
  e.fix = r.headers.get('X-Backpack-Fix') || '';
  e.status = r.status;
  return e;
}

/* Reads still on their way, so a screen can wait for them before it shows
   itself, and for what those lead to. The two polled reads are not counted:
   they are always somewhere in flight on a slow link, and what they hold is
   already on the page. */
const reading = new Set();
function track(p) {
  reading.add(p);
  const done = () => reading.delete(p);
  p.then(done, done);
  return p;
}
export async function reads() {
  await Promise.allSettled([...reading]);
  await Promise.allSettled([...reading]);
}

const get = path => track(read(path));

async function read(path) {
  const r = await fetch(at(path), { cache: 'no-store' });
  if (!r.ok) throw await refusal(r);
  return r.json();
}

async function post(path, body) {
  const opts = { method: 'POST' };
  if (body instanceof FormData || body instanceof URLSearchParams) opts.body = body;
  else if (body !== undefined) {
    opts.headers = { 'Content-Type': 'application/json' };
    opts.body = JSON.stringify(body);
  }
  const r = await fetch(at(path), opts);
  if (!r.ok) throw await refusal(r);
  const text = await r.text();
  return text ? JSON.parse(text) : {};
}

/* ---- CLI: Manage → Status ------------------------------------------------ */
export const stats   = () => read('/api/stats');
export const tunnels = () => read('/api/tunnels');

/* ---- CLI: Manage → Manage Tunnels ---------------------------------------- */
export const tunnelAction = (name, action, extra = {}) =>
  post('/api/tunnel/action', new URLSearchParams({ name, action, ...extra }));

/* Linking a tunnel that already exists to the server holding its other end.
   The GET lists what that server has, with the ones that could be this
   tunnel's other half marked; the POST records the operator's choice. */
export const adoptCandidates = (name, node) =>
  get('/api/tunnel/adopt?name=' + encodeURIComponent(name) + '&node=' + encodeURIComponent(node));
export const adoptTunnel = (name, node, peerName) =>
  post('/api/tunnel/adopt', new URLSearchParams({ name, node, peerName }));
export const unlinkTunnel = async name => {
  const r = await fetch(at('/api/tunnel/adopt?name=' + encodeURIComponent(name)), { method: 'DELETE' });
  if (!r.ok) throw new Error(await r.text() || r.statusText);
  return r.json();
};
export const restartAll = () =>
  post('/api/tunnel/action', new URLSearchParams({ action: 'restartall' }));
export const tunnelSettings = name =>
  get('/api/tunnel/settings?name=' + encodeURIComponent(name));
export const tunnelEdit  = payload => post('/api/tunnel/edit', payload);
export const tunnelOptions = () => get('/api/tunnel/options');

/* ---- Handing a tunnel's paired settings to the other server --------------- */
/* One string carrying everything the two ends must agree on. The mirroring —
   which side becomes which, which addresses swap — is the server's, so the
   panel never holds a second idea of what "the other side" means. */
/* The setup link is gone. It existed so a second panel on the other server
   could be filled in from this one; the panel writes that end itself now. The
   mirroring it fed still happens, on the server side, in pushPeerEnd. */
/* Managed servers. The four actions share one endpoint because they are one
   thing — the fleet — and each returns the state that follows, so the screen
   never has to guess what changed. */
export const nodes = () => get('/api/nodes');

/* What the fleet is supposed to be running, against what it is.
 *
 * Every fleet operation used to be imperative: the panel told a server to
 * create a tunnel and nothing remembered the instruction, so nothing could
 * notice it had stopped being true. This is the other half — it changes
 * nothing, it only reports. */
export const fleetDrift = () => get('/api/fleet/drift');
/* The same fleet, answered from what the panel already knows and contacting no
   server. The fleet page draws this first — otherwise the page stands empty
   until the slowest machine in the fleet has answered — and then replaces it
   with the live listing above. */
export const nodesCached = () => get('/api/nodes?cached=1');
const nodePost = form => post('/api/nodes', new URLSearchParams(form));
export const nodeRemove = name => nodePost({ action: 'remove', name });
/* Adding reaches the server while the operator waits, and installs Backpack on
   it if it has none, so this is the one node call that can take minutes. */
export const nodeAdd = fields => nodePost({ action: 'add', ...fields });
export const nodeCredentials = fields => nodePost({ action: 'credentials', ...fields });
export const nodeUpgrade = name => nodePost({ action: 'upgrade', name });
/* Ask one server again now, rather than waiting for its answer to go stale. */
export const nodeRefresh = name => nodePost({ action: 'refresh', name });
/* What an upgrade-all would do, without doing it. A rollout whose shape can
   only be discovered by starting it is the thing staging exists to fix, so the
   plan is its own call and the button reads it out first. */
export const nodeRolloutPlan = () => nodePost({ action: 'rolloutplan' });
/* Staged: one canary, soaked and checked, then waves, halting on a failure.
   It answers immediately and runs for minutes — poll nodeRolloutStatus. */
export const nodeUpgradeAll = () => nodePost({ action: 'upgradeall' });
export const nodeRolloutStatus = () => nodePost({ action: 'rolloutstatus' });
export const nodeRolloutCancel = () => nodePost({ action: 'rolloutcancel' });
/* Hold one server back from rollouts, with the reason recorded beside it. */
export const nodePin = (name, reason) => nodePost({ action: 'pin', name, reason });
export const nodeUnpin = name => nodePost({ action: 'unpin', name });

/* What a preset actually produces, for the drawer that calls itself "preset
   defaults": the three arguments decide the answer, and asking without them
   describes some other tunnel. */
export const tunnelDefaults = ({ preset = '', role = '', transport = '' } = {}) =>
  get(`/api/tunnel/defaults?preset=${encodeURIComponent(preset)}`
    + `&role=${encodeURIComponent(role)}&transport=${encodeURIComponent(transport)}`);
/* what=port, because the endpoint answers two questions and refuses one that
   names neither: without it every Random port button got a 400. */
/* A fresh token for the side of a tunnel that makes it; the setup link carries
   it to the other end. */
export const tunnelToken = () => get('/api/tunnel/suggest?what=token');
export const tunnelSuggest = () => get('/api/tunnel/suggest?what=port');

/* ---- CLI: 1 Setup Iran / 2 Setup Kharej ---------------------------------- */
export const tunnelCreate = payload => post('/api/tunnel/create', payload);
export const linkApply = (link, name = '') => post('/api/tunnel/link/apply', { link, name });
export const directOptions  = () => get('/api/direct/options');
/* What a direct tunnel on this side should start out as: a subnet nothing here
   is using, an interface name that is free, and a preset. The endpoint and its
   handler were both registered and this wrapper was never written, so nothing
   in the panel ever asked — and the subnet fields, which are the two an
   operator is least able to guess, opened empty on a form that refuses to
   create without them. */
export const directDefaults = side =>
  get('/api/direct/defaults?side=' + encodeURIComponent(side || ''));
export const directCreate   = payload => post('/api/direct/create', payload);
export const nativeOptions  = kind => get('/api/native/options' + (kind ? '?kind=' + encodeURIComponent(kind) : ''));
export const nativeCreate   = payload => post('/api/native/create', payload);

/* ---- CLI: Manage → Health Check / Link Test -------------------------------- */
export const health = () => get('/api/health');
export const linkTestStatus = () => get('/api/linktest');
export const linkTestRun = name =>
  post('/api/linktest?name=' + encodeURIComponent(name));

/* ---- CLI: Manage → Tunnel Metrics, and the long view --------------------- */
/* Plain text, not JSON — the handler writes journald's own output. */
/* Either end's journal, as text rather than JSON — a log is lines, and the
   panel renders them itself.

   end === 'peer' asks the managed server holding the other end. A tunnel is one
   thing in two places and its log is not: half of what went wrong is on the
   other machine, and reading it used to mean logging into it. */
export const logs = (name, end) => track(readLog(name, end));
const readLog = async (name, end) => {
  const url = '/api/logs?name=' + encodeURIComponent(name) + (end === 'peer' ? '&end=peer' : '');
  // at(), like every other call here. It read the route directly and so asked
  // the root of the origin, which is the one address the panel does not answer
  // — every Logs button opened on "404 page not found", both ends of every
  // tunnel, and the viewer sat on "Reading" for a request that had already
  // failed.
  const r = await fetch(at(url), { cache: 'no-store' });
  if (!r.ok) throw new Error(await r.text() || r.statusText);
  return r.text();
};
/* days is optional and the server clamps it to 30 — the store keeps a month of
   hourly buckets, and the endpoint answers a week unless asked for more. */
export const history = (name, days) =>
  get('/api/history?name=' + encodeURIComponent(name) + (days ? '&days=' + days : ''));

/* ---- CLI: per-tunnel → Undo a change ------------------------------------- */
export const confHistory = name =>
  get('/api/confhist?name=' + encodeURIComponent(name));
export const confRestore = (name, at) => post('/api/confhist/restore', { name, at });

/* ---- CLI: 9 Backup & Restore --------------------------------------------- */
/* A download is a navigation rather than a fetch, so it does not go through
   get/post — which is exactly how it came to be the one address in this file
   written without at(). Both Download buttons pointed at /api/backup/export on
   a panel that answers nothing outside its base path, so the backup an operator
   was told to take before an update was a 404. */
export const backupExportURL = () => at('/api/backup/export');
export const backupImport = file => {
  const fd = new FormData();
  fd.append('backup', file);
  return post('/api/backup/import', fd);
};
export const autoBackup    = () => get('/api/autobackup');
/* The overview's showcase box. The image is an address rather than a fetch: it
   goes into an <img>, and the ?v= is its hash, so a new image is a new URL. */
export const showcase      = () => get('/api/showcase');
export const showcaseImage = v => at('/api/showcase/image?v=' + encodeURIComponent(v));
/* enabled, not on — the same kind of miss as setChannel, and just as invisible
   while nothing called it. */
export const setAutoBackup = on =>
  post('/api/autobackup', new URLSearchParams({ enabled: on ? '1' : '0' }));

/* ---- CLI: 5 Web Panel ---------------------------------------------------- */
export const sessions   = () => get('/api/sessions');
/* Ending one device's session, and ending every other one. */
export const sessionRevoke = id =>
  post('/api/sessions', new URLSearchParams({ action: 'revoke', id }));
export const sessionRevokeOthers = () =>
  post('/api/sessions', new URLSearchParams({ action: 'others' }));
/* A form, like every other endpoint the handler reads with ParseForm. A plain
   object here went out as JSON, the handler found no password field in it, and
   every change was refused as the wrong length. */
export const setPassword = payload => post('/api/password', new URLSearchParams({ password: payload.password }));

/* Two-factor. The panel is root on this machine and a password is the
   credential most likely to be reused or phished, so the second factor is the
   one thing here that is about the panel itself rather than about a tunnel.

   Four calls because it is four separate decisions: look at the state, begin
   enrolling, prove the app holds the secret, and turn it off again — and the
   last two are the ones that must not be one call, because confirming needs a
   code and disabling needs the password. */
export const totp         = () => get('/api/totp');
export const totpStart    = () => post('/api/totp', new URLSearchParams({ action: 'start' }));
export const totpConfirm  = code => post('/api/totp', new URLSearchParams({ action: 'confirm', code }));
export const totpDisable  = password => post('/api/totp', new URLSearchParams({ action: 'disable', password }));
export const totpRecovery = password => post('/api/totp', new URLSearchParams({ action: 'recovery', password }));
export const setPanelPort = port => post('/api/panelport', new URLSearchParams({ port }));
export const panelCertRead = () => get('/api/panelcert');
/* Form-encoded, because the handler reads r.FormValue. `mode` is not optional:
   without it the endpoint has nothing to apply and refuses the whole request. */
export const panelCert   = ({ mode, domain = '', email = '', certFile = '', keyFile = '' }) =>
  post('/api/panelcert', new URLSearchParams({ mode, domain, email, certFile, keyFile }));

/* ---- CLI: 6 Telegram Bot ------------------------------------------------- */
export const telegram     = () => get('/api/telegram');
/* Form-encoded, because the handler reads r.FormValue. It was posting JSON, so
   every key arrived empty and applyTelegramForm kept the values it already had
   — a save that reported success and changed nothing. */
export const telegramSave = fields =>
  post('/api/telegram', new URLSearchParams(
    Object.fromEntries(Object.entries(fields)
      .filter(([, v]) => v !== undefined && v !== null && v !== '')
      .map(([k, v]) => [k, typeof v === 'boolean' ? (v ? '1' : '0') : String(v)]))));
export const telegramTest = () => post('/api/telegram/test', undefined);
export const relays       = () => get('/api/relays');

/* ---- CLI: 8 Update ------------------------------------------------------- */
export const updateCheck  = () => get('/api/update');
export const updateStart  = () => post('/api/update', undefined);
export const updateStatus = () => get('/api/update/status');
export const restorePoints = () => get('/api/restorepoints');
export const channel      = () => get('/api/channel');
/* The handler takes the channel by name and answers with the name it set;
   this was sending beta=1, which it does not read, so the channel never moved.
   Nothing called it, so nothing noticed. */
export const setChannel   = beta =>
  post('/api/channel', new URLSearchParams({ channel: beta ? 'beta' : 'stable' }));

/* ---- CLI: 4 Connection Test --------------------------------------------- */
/* The Iran side of a test: start it, read how it is going, stop it. The kharej
   side is the one line the state carries in `command`. */
export const connTest = () => get('/api/conntest');
export const pingAll = () => get('/api/pingall');
export const pingAllStart = () => post('/api/pingall', new URLSearchParams({ action: 'start' }));
export const connTestHistory = () => get('/api/conntest/history');
export const connTestStart = ({ host = '', preset = '', path = 'manual', ipv4 = '', ipv6 = '', only = [], mode = 'full' } = {}) =>
  post('/api/conntest', new URLSearchParams({ action: 'start', host, preset, path, ipv4, ipv6, only: only.join(','), mode }));
export const connTestStop = () => post('/api/conntest', new URLSearchParams({ action: 'stop' }));

/* ---- CLI: 3 Manage → Auto Refresh, Proxy, File Locations ------- */
export const manageState = () => get('/api/manage');
export const setAutoRefresh = hours =>
  post('/api/manage/refresh', new URLSearchParams({ hours: String(hours) }));
export const tuneHost = action =>
  post('/api/manage/tune', new URLSearchParams({ action }));
export const proxyEnable = ({ type, port, username = '', password = '' }) =>
  post('/api/manage/proxy', new URLSearchParams({ action: 'enable', type, port: String(port), username, password }));
export const proxyDisable = () => post('/api/manage/proxy', new URLSearchParams({ action: 'disable' }));
export const proxyTest = () => post('/api/manage/proxy', new URLSearchParams({ action: 'test' }));

/* ---- CLI: Manage Tunnels → Setup Link ------------------------------------ */
/* The link that builds a tunnel's other end, and the commands that use it. */
export const tunnelLink = (name, host = '') =>
  get('/api/tunnel/link?name=' + encodeURIComponent(name) + (host ? '&host=' + encodeURIComponent(host) : ''));

/* ---- A tunnel's traffic limit: bytes in all, 0 for none ------------------ */
export const tunnelQuota = name => get('/api/tunnel/quota?name=' + encodeURIComponent(name));
export const setTunnelQuota = (name, limit) =>
  post('/api/tunnel/quota', new URLSearchParams({ name, limit: String(Math.max(0, Math.round(limit))) }));
/* Sets what the tunnel has used back to zero (#106). It restarts the tunnel. */
export const resetTunnelUsage = name => post('/api/tunnel/quota', new URLSearchParams({ name, reset: '1' }));

/* ---- CLI: 9 Backup & Restore — the archives kept on this server ---------- */
export const backups = () => get('/api/backups');
const backupPost = form => post('/api/backups', new URLSearchParams(form));
export const backupCreate = () => backupPost({ action: 'create' });
export const backupTest = name => backupPost({ action: 'test', name });
export const backupRestoreSaved = name => backupPost({ action: 'restore', name });
export const backupDelete = name => backupPost({ action: 'delete', name });
export const setOffsite = command => backupPost({ action: 'offsite', command });
export const sendOffsite = () => backupPost({ action: 'send' });
export const savedBackupURL = name => at('/api/backups/file?name=' + encodeURIComponent(name));

/* ---- CLI: 8 Update → Install From A File, Restore Points ----------------- */
export const localUpdate = () => get('/api/update/local');
export const uploadUpdate = (archive, sums) => {
  const fd = new FormData();
  fd.append('archive', archive);
  if (sums) fd.append('sums', sums);
  return post('/api/update/local', fd);
};
export const installLocalUpdate = () => post('/api/update/local?action=install');
export const rollback = stamp => post('/api/update/rollback', new URLSearchParams({ stamp }));

/* ---- CLI: 5 Web Panel → Panel Path, New Login Code, Restart Panel -------- */
export const panelSelf = () => get('/api/panel');
export const panelNewCode = () => post('/api/panel', new URLSearchParams({ action: 'code' }));
export const panelPath = (mode, path = '') =>
  post('/api/panel', new URLSearchParams({ action: 'path', mode, path }));
export const panelRestart = () => post('/api/panel', new URLSearchParams({ action: 'restart' }));

/* ---- the terminal -------------------------------------------------------- */
/* A WebSocket, not a fetch, so it is the one address here built by hand — on
   the same base, with ws: or wss: to match the page. */
export const terminalURL = (cols, rows) =>
  `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}${at('/api/terminal')}?cols=${cols}&rows=${rows}`;

/* ---- alerts -------------------------------------------------------------- */
export const alerts = () => get('/api/alerts');

/* A report to copy or save for whoever looks after the other end: see
   internal/webui/report.go. Addresses and names are hidden unless asked. */
export const report = (mask = true) => get('/api/report?mask=' + (mask ? '1' : '0'));

/* What an AI assistant can be given through `backpack --mcp`. */
export const assistant = () => get('/api/assistant');

/* The path analysis: measurements of the route to one far end. See
   internal/pathdiag. */
export const pathdiag = () => get('/api/pathdiag');
export const pathdiagStart = (host, port) => post('/api/pathdiag/start', { host, port });

/* What went wrong on this server, when, and why: see internal/diag. */
export const diagnosis = (limit = 100) => get('/api/diagnosis?limit=' + encodeURIComponent(limit));
export const diagnosisClear = () => post('/api/diagnosis/clear');

/* The panel's own base, for the few places that build an address outside the
   fetch helpers above — a link, a form action. */
export const base = () => BASE;

/* Access control.
 *
 * Tokens are for callers that are not browsers — a Prometheus scraper has no
 * cookie, and /metrics is an endpoint built for scrapers. The secret comes back
 * exactly once, in the response that creates it. */
export const tokens = () => get('/api/tokens');
export const tokenIssue = ({ name, scope, days }) =>
  post('/api/tokens', new URLSearchParams({ name, scope, days: String(days) }));
export const tokenRevoke = name =>
  post('/api/tokens', new URLSearchParams({ action: 'revoke', name }));
/* What has been done through this panel. Written by the authorisation guard,
   so an action cannot be permitted without being recorded. */
export const audit = (limit = 200) => get(`/api/audit?limit=${limit}`);
