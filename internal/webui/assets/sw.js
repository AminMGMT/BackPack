// Service worker for the installed panel.
//
// It caches nothing, on purpose. This is a live monitoring dashboard behind a
// login: a cached /api/stats is a lie about a server, and a cached "/" is an
// authenticated page that would keep rendering after the session ended or for
// whoever picks the phone up next. Neither is worth an offline mode nobody
// asked for.
//
// What it is for is installability. A browser will not offer "install" for a
// site without a service worker that handles fetch, so this one handles fetch
// by getting out of the way — every request goes to the network exactly as it
// would without it — and answers a failed *navigation* with a small offline
// card, so a phone out of signal shows something explanatory instead of the
// browser's dinosaur.

const OFFLINE = `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<title>Backpack · Offline</title>
<style>
  :root{color-scheme:dark light;--bg:#141415;--s1:#19191b;--ln:rgba(255,255,255,.1);
    --tx:#fafafa;--dim:#8e8e8e}
  @media (prefers-color-scheme:light){:root{--bg:#fafafa;--s1:#ffffff;--ln:rgba(0,0,0,.1);
    --tx:#0a0a0a;--dim:#6b6b6b}}
  body{margin:0;min-height:100vh;display:grid;place-items:center;
    padding:max(24px,env(safe-area-inset-top)) 16px max(24px,env(safe-area-inset-bottom));
    background:var(--bg);color:var(--tx);-webkit-font-smoothing:antialiased;
    font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","Segoe UI",Inter,system-ui,sans-serif}
  .card{width:min(340px,100%);padding:30px 24px 24px;text-align:center;background:var(--s1);
    border:1px solid var(--ln);border-radius:16px}
  .mark{width:46px;height:46px;margin:0 auto 14px;border-radius:14px;display:grid;place-items:center;
    background:var(--tx);color:var(--bg)}
  svg{width:23px;height:23px;fill:none;stroke:currentColor;stroke-width:2.1;stroke-linecap:round;stroke-linejoin:round}
  .mark svg{width:30px;height:30px}
  h1{font-size:20px;font-weight:500;margin:0 0 6px}
  p{font-size:12.5px;line-height:1.6;color:var(--dim);margin:0 0 20px}
  button{width:100%;height:44px;border:0;border-radius:10px;cursor:pointer;
    font:inherit;font-size:13.5px;font-weight:500;color:var(--bg);background:var(--tx)}
</style></head>
<body><div class="card">
  <div class="mark"><svg viewBox="0 0 24 24"><g transform="scale(.2857) translate(-8 -4)"><path fill="none" stroke="currentColor" stroke-width="6" stroke-linecap="round" d="M38 22v-5c0-10 24-10 24 0v5"/><path fill="currentColor" stroke="none" fill-rule="evenodd" d="M38 21h24a19 19 0 0 1 19 19v27a19 19 0 0 1-19 19H38a19 19 0 0 1-19-19V40a19 19 0 0 1 19-19zM36.5 40.2l12 11a3.75 3.75 0 0 1 0 5.6l-12 11a3.75 3.75 0 0 1-5-5.6l9-8.2-9-8.2a3.75 3.75 0 0 1 5-5.6zM52 64.25h15a3.75 3.75 0 0 1 0 7.5H52a3.75 3.75 0 0 1 0-7.5z"/></g></svg></div>
  <h1>No connection</h1>
  <p>The panel could not be reached. It runs on your server, so this usually
     means this device is offline &mdash; or the server is.</p>
  <button onclick="location.reload()">Try again</button>
</div></body></html>`;

// Take over immediately: an updated worker should not wait for every tab to
// close first, and there is no cached state for a new one to be inconsistent
// with.
self.addEventListener('install', e => e.waitUntil(self.skipWaiting()));
self.addEventListener('activate', e => e.waitUntil(self.clients.claim()));

self.addEventListener('fetch', event => {
  const req = event.request;
  // Everything but a page load is passed through untouched — including the
  // failure, so the dashboard's own fetch handlers see the real error and can
  // say so in place rather than being handed a page they cannot parse.
  if (req.mode !== 'navigate') return;

  event.respondWith(
    fetch(req).catch(() =>
      new Response(OFFLINE, {
        status: 503,
        headers: {'Content-Type': 'text/html; charset=utf-8'},
      })
    )
  );
});
