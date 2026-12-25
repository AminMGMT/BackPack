/* Which holiday the panel is dressed for. Worked out from the date alone, with
 * the calendars the browser already carries (persian and chinese through
 * Intl), so it keeps being right in later years without an update.
 */
const DAY = 86400000;
const after = (d, n) => new Date(d.getTime() + n * DAY);

function parts(calendar, date) {
  try {
    const f = new Intl.DateTimeFormat(`en-US-u-ca-${calendar}`, { year: 'numeric', month: 'numeric', day: 'numeric' });
    if (f.resolvedOptions().calendar !== calendar) return null;
    const out = {};
    for (const p of f.formatToParts(date)) out[p.type] = p.value;
    return out;
  } catch (e) {
    return null;
  }
}

function persian(d) {
  const p = parts('persian', d);
  return p ? { y: parseInt(p.year, 10), m: +p.month, d: +p.day } : null;
}

const on = (d, month, ...days) => d.getMonth() + 1 === month && days.includes(d.getDate());

/* 20 December to 2 January. */
function christmas(d) {
  const m = d.getMonth() + 1, day = d.getDate();
  return (m === 12 && day >= 20) || (m === 1 && day <= 2) ? {} : null;
}

/* The turn of the year, both sides of midnight. */
function newyear(d) {
  if (on(d, 12, 31)) return { year: d.getFullYear() + 1 };
  if (on(d, 1, 1)) return { year: d.getFullYear() };
  return null;
}

/* 24 October to 1 November. */
function halloween(d) {
  const m = d.getMonth() + 1, day = d.getDate();
  return (m === 10 && day >= 24) || (m === 11 && day === 1) ? {} : null;
}

/* From 24 Esfand to Sizdah Be-dar, 13 Farvardin. */
function nowruz(d) {
  const p = persian(d);
  if (!p) return null;
  if (p.m === 12 && p.d >= 24) return { year: p.y + 1 };
  if (p.m === 1 && p.d <= 13) return { year: p.y };
  return null;
}

/* The evening before the last Wednesday of the Persian year. */
function suri(d) {
  if (d.getDay() !== 2) return null;
  const wed = persian(after(d, 1)), next = persian(after(d, 8));
  return wed && next && wed.m === 12 && next.m === 1 ? {} : null;
}

/* The longest night: the last days of Azar. */
function yalda(d) {
  const p = persian(d);
  return p && p.m === 9 && p.d >= 29 ? {} : null;
}

/* 10 Mehr, and on to the 16th, the older reckoning of the same feast. */
function mehregan(d) {
  const p = persian(d);
  return p && p.m === 7 && p.d >= 10 && p.d <= 16 ? {} : null;
}

/* New Year's Eve to the Lantern Festival, the fifteenth of the first month. */
function lunar(d) {
  const p = parts('chinese', d);
  if (!p) return null;
  const year = y => parseInt(y.relatedYear || y.year, 10);
  if (p.month === '1' && +p.day <= 15) return { year: year(p) };
  const next = parts('chinese', after(d, 1));
  if (next && next.month === '1' && +next.day === 1) return { year: year(next) };
  return null;
}

/* The first commit was made on 12 July 2026. */
function birthday(d) {
  return on(d, 7, 12) && d.getFullYear() >= 2026 ? { age: d.getFullYear() - 2026 } : null;
}

/* World Day Against Cyber Censorship. */
function freedom(d) {
  return on(d, 3, 12) ? {} : null;
}

/* The 256th day of the year. */
function programmer(d) {
  const n = Math.round((Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) - Date.UTC(d.getFullYear(), 0, 0)) / DAY);
  return n === 256 ? {} : null;
}

/* The order is the precedence: a single night outranks the weeks around it. */
const SEASONS = { suri, yalda, newyear, birthday, freedom, programmer, mehregan, nowruz, christmas, halloween, lunar };

export function seasonOn(date) {
  for (const id of Object.keys(SEASONS)) {
    const found = SEASONS[id](date);
    if (found) return { id, ...found };
  }
  return null;
}

/* The twelve animals, counted from a year of the Rat such as 2020. */
const ANIMALS = ['Rat', 'Ox', 'Tiger', 'Rabbit', 'Dragon', 'Snake', 'Horse', 'Goat', 'Monkey', 'Rooster', 'Dog', 'Pig'];
export const fa = n => String(n).replace(/\d/g, x => '۰۱۲۳۴۵۶۷۸۹'[x]);

/* The instant the Persian year turns (the March equinox), from Meeus,
 * Astronomical Algorithms, chapter 27. Good to about a minute. */
const EQ = [[485, 324.96, 1934.136], [203, 337.23, 32964.467], [199, 342.08, 20.186], [182, 27.85, 445267.112],
  [156, 73.14, 45036.886], [136, 171.52, 22518.443], [77, 222.54, 65928.934], [74, 296.72, 3034.906],
  [70, 243.58, 9037.513], [58, 119.81, 33718.147], [52, 297.17, 150.678], [50, 21.02, 2281.226],
  [45, 247.54, 29929.562], [44, 325.15, 31555.956], [29, 60.93, 4443.417], [18, 155.12, 67555.328],
  [17, 288.79, 4562.452], [16, 198.04, 62894.029], [14, 199.76, 31436.921], [12, 95.39, 14577.848],
  [12, 287.11, 31931.756], [12, 320.81, 34777.259], [9, 227.73, 1222.114], [8, 15.45, 16859.074]];

export function tahvil(gregorianYear) {
  const Y = (gregorianYear - 2000) / 1000, rad = Math.PI / 180;
  const jd0 = 2451623.80984 + 365242.37404 * Y + .05169 * Y ** 2 - .00411 * Y ** 3 - .00057 * Y ** 4;
  const T = (jd0 - 2451545) / 36525, W = (35999.373 * T - 2.47) * rad;
  const S = EQ.reduce((sum, [A, B, C]) => sum + A * Math.cos((B + C * T) * rad), 0);
  const jde = jd0 + .00001 * S / (1 + .0334 * Math.cos(W) + .0007 * Math.cos(2 * W));
  return new Date((jde - 2440587.5) * DAY - 69000);
}

export function greeting(s) {
  switch (s.id) {
    case 'christmas': return 'Merry Christmas';
    case 'halloween': return 'Happy Halloween';
    case 'nowruz': return `نوروز ${fa(s.year || '')} مبارک`;
    case 'lunar': return `恭喜发财 · Year of the ${ANIMALS[(((s.year - 2020) % 12) + 12) % 12]}`;
    case 'suri': return 'چهارشنبه‌سوری مبارک';
    case 'yalda': return 'شب یلدا مبارک';
    case 'mehregan': return 'جشن مهرگان شاد';
    case 'newyear': return `Happy New Year ${s.year}`;
    case 'birthday': return s.age > 0 ? `BackPack turns ${s.age}` : 'BackPack is born';
    case 'freedom': return 'Internet is for everyone';
    case 'programmer': return 'Programmer’s Day · 0x100';
    default: return '';
  }
}
