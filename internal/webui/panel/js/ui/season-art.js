/* What hangs at the top of the page for each holiday, and on the mark. */
import { fa, tahvil } from '../lib/season.js';

const svg = (w, h, body, cls = '') =>
  `<svg class="${cls}" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" aria-hidden="true">${body}</svg>`;
const hat = svg(30, 24, `<path fill="#d6353b" d="M3 19C6 6 17 0 25 6c2 2 3 6 3 9l-5-4-1 8z"/>
  <rect x="1" y="17" width="23" height="6" rx="3" fill="#f7f7f5"/><circle cx="27" cy="15" r="3.200" fill="#f7f7f5"/>`, 'sn-hat');
const web = svg(120, 120, `<g fill="none" stroke="#cfc9dd" stroke-opacity=".45" stroke-width="1">
  <path d="M0 0 118 16M0 0 100 58M0 0 68 96M0 0 26 116M0 0 0 120"/>
  <path d="M40 5Q32 12 34 20 27 22 23 33 15 30 9 39 4 36 0 40M76 10Q62 22 64 37 51 40 44 63 29 57 18 75 9 68 0 76M112 15Q92 33 94 55 76 61 65 92 45 84 26 111 12 101 0 114"/></g>`, 'sn-web');
const spider = `<div class="sn-spider"><i></i>${svg(26, 22, `<g stroke="#b7b0c8" stroke-width="1.300" fill="none"><path d="M10 9 3 4 1 9M10 12l-8 1-1 5M16 9l7-5 2 5M16 12l8 1 1 5M11 14l-5 6M15 14l5 6"/></g><ellipse cx="13" cy="12" rx="5" ry="6" fill="#4a3f61"/><circle cx="11.300" cy="14" r="1" fill="#ff7a1a"/><circle cx="14.700" cy="14" r="1" fill="#ff7a1a"/>`)}</div>`;
const ghost = svg(40, 46, `<path fill="#e9e6f2" fill-opacity=".85" d="M4 44V19C4 9 11 2 20 2s16 7 16 17v25l-5.300-4-5.300 4-5.400-4-5.400 4-5.300-4z"/><g fill="#2b2436"><ellipse cx="14.500" cy="19" rx="2.600" ry="3.600"/><ellipse cx="25.500" cy="19" rx="2.600" ry="3.600"/><ellipse cx="20" cy="29" rx="3" ry="4"/></g>`, 'sn-ghost');
const lantern = svg(46, 84, `<path stroke="#d9a62e" stroke-width="1.500" d="M23 0v12"/><rect x="14" y="11" width="18" height="6" rx="1.500" fill="#d9a62e"/>
  <ellipse cx="23" cy="36" rx="21" ry="20" fill="#d6252f"/><g fill="none" stroke="#f0b93a" stroke-opacity=".7" stroke-width="1.200"><ellipse cx="23" cy="36" rx="12" ry="20"/><path d="M23 16v40"/></g>
  <rect x="14" y="54" width="18" height="6" rx="1.500" fill="#d9a62e"/><path stroke="#d6252f" stroke-width="1.600" d="M19 60v16M23 60v22M27 60v16"/>`, 'sn-lant');
const moon = (size, fill = '#f7e8b0') => svg(size, size, `<g transform="scale(${size / 60})"><circle cx="30" cy="30" r="26" fill="${fill}"/>
  <g fill="#0000" stroke="#c9b977" stroke-opacity=".55" stroke-width="1.5"><circle cx="21" cy="22" r="5"/><circle cx="38" cy="38" r="7"/><circle cx="39" cy="18" r="3"/><circle cx="20" cy="40" r="2.5"/></g></g>`);
const deer = x => `<g transform="translate(${x} 0)"><path fill="#b98a5a" d="M4 32c2-7 8-10 16-10l6-9h7l3 5-6 2-3 10c-1 4-4 6-8 6H10z"/>
  <path stroke="#b98a5a" stroke-width="2.6" stroke-linecap="round" fill="none" d="M11 34l-7 10M17 35l-2 11M24 35l6 9M28 32l9 6"/>
  <path stroke="#e3c49a" stroke-width="1.8" fill="none" stroke-linecap="round" d="M28 13l-3-9m1 4-5-2m10 6 2-10m-1 4 6-3"/><circle cx="37" cy="17.500" r="2" fill="#e5484d"/></g>`;
const sleigh = svg(210, 62, `<path fill="#c92f37" d="M6 20c8 0 8 12 18 12h24l5-13h8l-6 24c-1 4-4 6-8 6H22C12 49 6 40 6 30z"/>
  <path fill="none" stroke="#e8b93e" stroke-width="2.5" stroke-linecap="round" d="M14 56h42c7 0 10-3 10-9M24 49v7M46 49v7"/>
  <circle cx="34" cy="17" r="8" fill="#d6353b"/><circle cx="36" cy="9" r="5" fill="#f0c3a0"/><path fill="#f7f7f5" d="M31 11c1 7 9 8 11 1z"/><path fill="#d6353b" d="M31 7c1-7 9-7 12-1l4 5-8-3z"/><circle cx="47" cy="12" r="2.5" fill="#f7f7f5"/>
  <path fill="#7a5230" d="M14 20c0-9 12-11 14-2z"/>
  <path stroke="#e8b93e" stroke-width="1" fill="none" d="M52 30 96 26M96 28l58-2"/>${deer(86)}${deer(152)}`);
const witch = svg(96, 66, `<g fill="#6b579c" stroke="#b7a6dd" stroke-width="1"><path d="M6 46l66-9 3 3-65 11z"/><path d="M70 34l24-4-6 8 7 4-9 1 5 8-22-9z"/>
  <path d="M34 45c0-13 8-22 18-20l8 16-10 3 6 10-9 1-6-10z"/><circle cx="50" cy="20" r="7"/><path d="M36 16l29-1-9-4L50 1l-4 11z"/><path d="M46 27 24 31l13 5-15 7 20-2z"/></g>`);
const eyes = () => [[3, 38], [95, 55], [2, 74], [96, 84]].map(([l, t], i) =>
  `<span class="sn-peek" style="left:${l}%;top:${t}%;animation-delay:${i * 1.7}s"><i></i><i></i></span>`).join('');
const dragon = `<div class="sn-dragon">${Array.from({ length: 16 }, (_, i) =>
  `<i style="animation-delay:${-i * .11}s;--s:${15 + i}px"></i>`).join('')}${svg(56, 48, `<path fill="#d6252f" stroke="#f0b93a" stroke-width="2" d="M6 24C6 10 20 6 32 10l20 6-12 5 14 6-20 4c-4 9-22 10-28-7z"/>
  <path stroke="#f0b93a" stroke-width="2.5" fill="none" stroke-linecap="round" d="M16 11 8 2M26 9l0-8M40 30c6 4 9 9 8 14M44 14c4-4 8-4 11-2"/><circle cx="22" cy="19" r="4.5" fill="#fff"/><circle cx="21" cy="19" r="2.2" fill="#111"/>`, 'sn-head')}</div>`;
const pom = size => `<svg viewBox="0 0 48 52" width="${size}" height="${size * 52 / 48}" aria-hidden="true"><path fill="#b5213a" d="M24 9c14 0 21 9 21 21S35 50 24 50 3 42 3 30 10 9 24 9z"/>
  <path fill="#b5213a" d="M17 11l-1-9 4 4 4-5 4 5 4-4-1 9z"/><path stroke="#fff4" stroke-width="3" fill="none" stroke-linecap="round" d="M11 24c2-5 6-8 10-9"/></svg>`;
const sun = `<div class="sn-sun">${svg(96, 96, `<g class="sn-rays" stroke="#f0b93a" stroke-width="3" stroke-linecap="round">${Array.from({ length: 16 }, (_, i) =>
  `<path transform="rotate(${i * 22.5} 48 48)" d="M48 ${i % 2 ? 12 : 4}v${i % 2 ? 10 : 18}"/>`).join('')}</g><circle cx="48" cy="48" r="22" fill="#f5a623"/><circle cx="48" cy="48" r="15" fill="#ffcc4d"/>`)}</div>`;
const partyHat = svg(26, 28, `<path fill="#4d9cf0" d="M13 2 24 24H2z"/><path stroke="#f4c542" stroke-width="3" d="m9 11 9 4M6 18l13 5"/><circle cx="13" cy="3" r="3" fill="#e5484d"/>`, 'sn-hat');
const lights = () => `<div class="sn-lights">${Array.from({ length: 48 }, (_, i) =>
  `<i style="--c:${['#e5484d', '#3fbf6f', '#f4c542', '#4d9cf0'][i % 4]};animation-delay:${(i % 5) * .35}s"></i>`).join('')}</div>`;

/* "2 days 03:04:05", or the Persian of it. */
function left(ms, persian) {
  const s = Math.max(0, Math.floor(ms / 1000)), d = Math.floor(s / 86400);
  const clock = [s / 3600 % 24, s / 60 % 60, s % 60].map(n => String(Math.floor(n)).padStart(2, '0')).join(':');
  return persian ? `${d ? fa(d) + ' روز و ' : ''}${fa(clock)}` : `${d ? d + (d > 1 ? ' days ' : ' day ') : ''}${clock}`;
}

export const DRESS = {
  christmas: { top: () => `${lights()}<div class="sn-fly sn-sleigh">${sleigh}</div>`, mark: hat, snowcap: true },
  halloween: {
    top: () => `${web}<div class="sn-web-r">${web}</div>${spider}${ghost}<div class="sn-moon">${moon(74, '#f3d98b')}</div>
      <div class="sn-fly sn-witch">${witch}</div>${eyes()}<div class="sn-fog"><i></i><i></i><i></i></div>`,
  },
  nowruz: {
    chip: (s, now) => { const ms = tahvil(s.year + 621) - now; return ms > 0 ? `تا تحویل سال: ${left(ms, true)}` : ''; },
  },
  lunar: {
    top: () => `<div class="sn-hang l">${lantern}${lantern}</div><div class="sn-hang r">${lantern}${lantern}</div><div class="sn-fly">${dragon}</div>`,
  },
  yalda: { top: () => `<div class="sn-moon">${moon(84)}</div><div class="sn-corner r">${pom(40)}</div>` },
  newyear: {
    top: () => `<div class="sn-count" data-final aria-hidden="true"></div>`,
    chip: (s, now) => { const ms = new Date(s.year, 0, 1) - now; return ms > 0 ? `Midnight in ${left(ms)}` : ''; },
    final: (s, now) => { const sec = Math.ceil((new Date(s.year, 0, 1) - now) / 1000); return sec > 0 && sec <= 10 ? String(sec) : ''; },
  },
  birthday: { mark: partyHat },
  freedom: {},
  suri: {},
  mehregan: { top: () => sun },
  programmer: {},
};

/* What the Appearance dots become while a season is on. The first is the
 * season's own colour, as season.css has it; the others give the name, then the
 * value on the dark ground and on the light one. */
export const SHADES = {
  christmas: [['Berry', '#d6353b'], ['Pine', '#2f9e62', '#1f7a48'], ['Gold', '#e5b84b', '#8a6508'], ['Snow', '#dfe8ef', '#4b6478']],
  halloween: [['Pumpkin', '#f57c1f'], ['Witch', '#9b6bff', '#6d3fd4'], ['Slime', '#9be23a', '#4d7c0f'], ['Bone', '#e9e6f2', '#5b556b']],
  nowruz: [['سبزه', '#4fbf6b'], ['ماهی', '#ff7a2f', '#c2500a'], ['فیروزه', '#2bb8b0', '#0f766e'], ['سنبل', '#8f7cf2', '#5b46c9']],
  lunar: [['Lantern', '#d6252f'], ['Gold', '#f0b93a', '#8a6508'], ['Jade', '#2fb889', '#0f766e'], ['Blossom', '#ff7fa5', '#bd2b5e']],
  yalda: [['انار', '#c8324a'], ['هندوانه', '#4cbb6a', '#1f7a48'], ['مهتاب', '#f2d780', '#8a6508'], ['شب', '#7d8cf5', '#3f4fbf']],
  newyear: [['Gold', '#e8b93e'], ['Sky', '#5aa9ff', '#1d64c8'], ['Confetti', '#ff4fa3', '#bd1a73'], ['Silver', '#d9dde6', '#545b6b']],
  birthday: [['Party', '#8b5cf6'], ['Frosting', '#ff6fae', '#bd1a73'], ['Candle', '#f2a93b', '#94600a'], ['Mint', '#3fd0a0', '#0f7a5a']],
  freedom: [['Open sky', '#2bb3d6'], ['Green light', '#3fc97a', '#1f7a48'], ['Beacon', '#e9a93a', '#8a5a08'], ['Violet', '#9b6bff', '#6d3fd4']],
  suri: [['آتش', '#f2651f'], ['شعله', '#ffb02e', '#94600a'], ['اخگر', '#ff4d3d', '#b8261a'], ['دود', '#b7a8a0', '#5f524c']],
  mehregan: [['زعفران', '#e59a2f'], ['انار', '#d6455a', '#a81f36'], ['زیتون', '#9aab3f', '#5c6b12'], ['خرمالو', '#e8702a', '#a84a0c']],
  programmer: [['Terminal', '#39d353'], ['Cyan', '#38d9e8', '#0e7490'], ['Amber', '#ffb000', '#8a5a00'], ['Paper', '#e6e6e6', '#4b4b4b']],
};
