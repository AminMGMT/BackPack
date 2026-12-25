import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { seasonOn, tahvil, greeting } from '../panel/js/lib/season.js';
import { DRESS } from '../panel/js/ui/season-art.js';

/* Noon, so no time zone moves the day. */
const on = (y, m, d) => seasonOn(new Date(y, m - 1, d, 12))?.id ?? null;

test('each holiday is found from the date alone, years ahead', () => {
  const days = {
    christmas: [[2027, 12, 24], [2031, 12, 25]],
    newyear: [[2027, 12, 31], [2030, 1, 1]],
    halloween: [[2027, 10, 31], [2032, 10, 31]],
    nowruz: [[2027, 3, 21], [2030, 3, 25]],
    suri: [[2027, 3, 16], [2028, 3, 14]],
    yalda: [[2027, 12, 21], [2028, 12, 20]],
    mehregan: [[2027, 10, 2], [2028, 10, 3]],
    lunar: [[2027, 2, 10], [2029, 2, 16]],
    birthday: [[2027, 7, 12], [2030, 7, 12]],
    freedom: [[2027, 3, 12], [2029, 3, 12]],
    programmer: [[2027, 9, 13], [2028, 9, 12]],
  };
  for (const [id, list] of Object.entries(days)) {
    for (const [y, m, d] of list) assert.equal(on(y, m, d), id, `${y}-${m}-${d}`);
  }
});

test('an ordinary day is left alone', () => {
  for (const [m, d] of [[1, 10], [4, 20], [6, 1], [8, 15], [11, 20]]) assert.equal(on(2027, m, d), null, `${m}-${d}`);
});

test('the turn of the Persian year lands on the equinox', () => {
  const at = tahvil(2027).getTime();
  assert.ok(Math.abs(at - Date.UTC(2027, 2, 20, 20, 24, 36)) < 120000, new Date(at).toISOString());
});

/* A drawing that names something removed only fails when its day comes, which
 * is months after the change that broke it. So every season is drawn here. */
test('every season can be drawn and greeted', () => {
  const s = { year: 2027, age: 1 };
  for (const [id, d] of Object.entries(DRESS)) {
    const season = { ...s, id, year: id === 'nowruz' ? 1406 : 2027 };
    const drawn = [d.top?.(), d.mark, d.chip?.(season, new Date()), d.final?.(season, new Date())].join('');
    assert.doesNotMatch(drawn, /undefined|NaN/, id);
    assert.ok(greeting(season), id);
  }
});

/* A holiday adds things to the page. The colours are the reader's: neither the
 * sheet nor the script may repaint the theme for a day. */
test('no season changes the colours of the panel', () => {
  const read = p => readFileSync(new URL(`../panel/${p}`, import.meta.url), 'utf8');
  assert.doesNotMatch(read('css/components/season.css'), /--(ac|ac-on|bg|s1|s2|s3|field|tx|ln)\s*:/);
  assert.doesNotMatch(read('js/ui/season.js'), /setProperty\(\s*['"]--(ac|bg|s\d)/);
});
