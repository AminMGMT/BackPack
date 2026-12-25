/* What stands wherever the panel is still reading: the mark, packing. Nothing
 * half filled in is shown under it; the page arrives when it has its answers.
 */
import { reads } from '../api.js';

const MARK = `
  <svg class="pk" viewBox="12 -18 76 108" aria-hidden="true">
    <rect class="pk-drop" x="44" y="-12" width="12" height="12" rx="3.5"/><rect class="pk-drop" x="44" y="-12" width="12" height="12" rx="3.5"/><rect class="pk-drop" x="44" y="-12" width="12" height="12" rx="3.5"/>
    <g class="pk-bag">
      <path class="pk-handle" d="M38 22v-5c0-10 24-10 24 0v5"/>
      <path fill-rule="evenodd" d="M38 21h24a19 19 0 0 1 19 19v27a19 19 0 0 1-19 19H38a19 19 0 0 1-19-19V40a19 19 0 0 1 19-19zM36.5 40.2l12 11a3.75 3.75 0 0 1 0 5.6l-12 11a3.75 3.75 0 0 1-5-5.6l9-8.2-9-8.2a3.75 3.75 0 0 1 5-5.6zM52 64.25h15a3.75 3.75 0 0 1 0 7.5H52a3.75 3.75 0 0 1 0-7.5z"/>
      <rect class="pk-cur" x="47.5" y="63.5" width="24" height="9" rx="4.5"/>
    </g>
  </svg>`;

/* Longest a screen is held back for a server that is slow to answer. */
const CAP = 6000;
const wait = ms => new Promise(done => setTimeout(done, ms));

export function packing() {
  const n = document.createElement('div');
  n.className = 'packing';
  n.setAttribute('role', 'status');
  n.innerHTML = `<div class="pk-card">${MARK}<span>Loading…</span></div>`;
  return n;
}

/* Everything asked for so far has answered, or has had long enough. */
export const answered = () => Promise.race([reads(), wait(CAP)]);

/* Holds a page back until it is drawn and its reads are in; `drawn` is the
   promise of a page whose code is still on its way. An answer within a moment
   shows nothing at all, and a loader once shown stays long enough to be seen. */
let drop = () => {};
export function holdPage(view, drawn) {
  drop();
  let box = null, since = 0, over = false;
  const late = setTimeout(() => {
    box = packing();
    box.classList.add('over-page');
    document.body.append(box);
    /* Seen through the veil, but not to be pressed or tabbed into yet. */
    view.inert = true;
    since = Date.now();
  }, 150);
  const gone = fade => {
    clearTimeout(late);
    view.inert = false;
    const old = box;
    box = null;
    if (!old) return;
    if (!fade) return old.remove();
    old.classList.add('out');
    setTimeout(() => old.remove(), 240);
  };
  drop = () => { over = true; gone(false); };
  Promise.race([Promise.resolve(drawn).then(answered), wait(CAP)]).then(async () => {
    if (over) return;
    if (box) await wait(Math.max(0, 450 - (Date.now() - since)));
    if (!over) gone(true);
  });
}
