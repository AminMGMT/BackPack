/* The dial the Connection Test and Path analysis draw: sixty ticks and an arc. */
export function clockSVG() {
  const ticks = Array.from({ length: 60 }, (_, i) => {
    const a = (i / 60) * Math.PI * 2 - Math.PI / 2;
    const r1 = i % 5 ? 86 : 82, r2 = 93;
    const p = n => (100 + Math.cos(a) * n).toFixed(1) + ' ' + (100 + Math.sin(a) * n).toFixed(1);
    const [x1, y1] = p(r1).split(' '), [x2, y2] = p(r2).split(' ');
    return `<line data-i="${i}" x1="${x1}" y1="${y1}" x2="${x2}" y2="${y2}"/>`;
  }).join('');
  return `<svg class="ck-svg" viewBox="0 0 200 200" aria-hidden="true">
    <g class="ck-ticks">${ticks}</g>
    <circle class="ck-trk" cx="100" cy="100" r="72"/>
    <circle class="ck-arc" cx="100" cy="100" r="72" pathLength="1000"/>
  </svg>`;
}
