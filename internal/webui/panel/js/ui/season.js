/* Dresses the panel, and the sign-in page before it, for a holiday: its
 * colours, a greeting, a few drawings and something in the air.
 * lib/season.js decides which, from the date; nothing here needs changing from
 * one year to the next.
 */
import { seasonOn, greeting } from '../lib/season.js';
import { DRESS, SHADES } from './season-art.js';
import { startSky } from './season-sky.js';

let sky = null, timers = [];

function undress() {
  sky?.stop();
  sky = null;
  timers.forEach(clearInterval);
  timers = [];
  document.querySelectorAll('[data-season-part]').forEach(n => n.remove());
  delete document.body.dataset.season;
  wear(null);
}

function part(cls, html, tag = 'div') {
  const n = document.createElement(tag);
  n.className = cls;
  n.dataset.seasonPart = '1';
  if (html) n.innerHTML = html;
  return n;
}

/* Puts one of the season's colours on the page; with none, its own. */
function wear(shade) {
  const body = document.body;
  if (!shade) {
    delete body.dataset.shade;
    body.style.removeProperty('--shade-d');
    body.style.removeProperty('--shade-l');
    return;
  }
  body.style.setProperty('--shade-d', shade[1]);
  body.style.setProperty('--shade-l', shade[2]);
  body.dataset.shade = '1';
}

/* The season's colours, standing where the ordinary dots stand. Each season
   remembers its own pick, apart from the one for every other day. */
function shades(id) {
  const list = SHADES[id], key = `bp_shade_${id}`;
  let at = 0;
  try { at = +localStorage.getItem(key) || 0; } catch (e) {}
  if (!list[at]) at = 0;
  wear(at ? list[at] : null);

  const row = document.querySelector('#ap-accent');
  if (!row) return;                    /* the sign-in page has no dots */
  const dots = list.map(([name, colour], i) => {
    const b = part(i === at ? 'on' : '', '', 'button');
    b.style.setProperty('--c', colour);
    b.title = name;
    b.setAttribute('aria-label', `${name} accent`);
    b.addEventListener('click', () => {
      wear(i ? list[i] : null);
      dots.forEach(d => d.classList.toggle('on', d === b));
      try { localStorage.setItem(key, i); } catch (e) {}
    });
    return b;
  });
  row.append(...dots);
}

function dress() {
  undress();
  const s = seasonOn(new Date());
  const d = s && DRESS[s.id];
  if (!d) return;
  document.body.dataset.season = s.id;
  shades(s.id);
  const door = document.querySelector('main.card');   /* the sign-in page */

  const top = part('sn-top', d.top?.() || '');
  top.setAttribute('aria-hidden', 'true');
  document.body.append(top);

  const logo = door ? door.querySelector('.mk') : document.querySelector('.HH .mk');
  if (logo && d.mark) logo.append(part('sn-mark', d.mark));
  const head = door || document.querySelector('.HH');
  if (head && d.snowcap) head.append(part('sn-cap'));

  const hello = part('sn-hello', '', 'span');
  hello.textContent = greeting(s);
  hello.dir = 'auto';
  if (door) door.querySelector('#sub')?.after(hello);
  else document.querySelector('#appearance-btn')?.before(hello);

  /* Countdowns, where a season has one. */
  if (d.chip) {
    const tick = () => {
      const now = new Date();
      hello.textContent = d.chip(s, now) || greeting(s);
      const final = top.querySelector('[data-final]');
      if (final) final.textContent = d.final(s, now);
    };
    tick();
    timers.push(setInterval(tick, 1000));
  }

  if (!window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    const canvas = part('sn-sky', '', 'canvas');
    canvas.setAttribute('aria-hidden', 'true');
    document.body.append(canvas);
    sky = startSky(canvas, s.id);
  }
}

export function startSeason() {
  dress();
  /* A panel left open over midnight changes with the day. A phone or a laptop
     brings a sleeping page back before its timers have run, so coming back to
     it is looked at too. */
  let day = new Date().toDateString();
  const turn = () => {
    const now = new Date().toDateString();
    if (now !== day) { day = now; dress(); }
  };
  setInterval(turn, 30000);
  document.addEventListener('visibilitychange', turn);
  window.addEventListener('pageshow', turn);
}

/* The sign-in page has no main.js to call in: it is dressed on loading. */
if (document.querySelector('main.card')) startSeason();
