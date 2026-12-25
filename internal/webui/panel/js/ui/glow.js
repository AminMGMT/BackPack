/* Tells a card where the pointer is over it, for the light in fresh.css. One
   listener on the document, so cards drawn later need nothing. */
const CARDS = '.c7, .RZ .t4, .tl-card, .tk';

export function mountGlow() {
  if (!matchMedia('(hover: hover) and (pointer: fine)').matches) return;
  document.addEventListener('pointermove', e => {
    const card = e.target.closest?.(CARDS);
    if (!card) return;
    const r = card.getBoundingClientRect();
    card.style.setProperty('--mx', `${e.clientX - r.left}px`);
    card.style.setProperty('--my', `${e.clientY - r.top}px`);
  }, { passive: true });
}
