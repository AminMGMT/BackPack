import test from 'node:test';
import assert from 'node:assert/strict';
import { groupRow, historySummary } from '../panel/js/lib/testhistory.js';

test('a gaming preset is told apart from the plain one', () => {
  assert.deepEqual([groupRow({ preset: 'turbo' }).preset, groupRow({ preset: 'turbo' }).gaming], ['turbo', false]);
  assert.deepEqual([groupRow({ preset: 'turbo+gaming' }).preset, groupRow({ preset: 'turbo+gaming' }).gaming], ['turbo', true]);
  assert.equal(groupRow({ preset: '' }).preset, 'unknown');
});

test('a group row shows only what was measured', () => {
  const full = groupRow({ name: 'TCP', kind: 'reverse', family: 'IPv4', host: '192.0.2.1', preset: 'balance',
    runs: 4, steady: 3, sent: 240, received: 238, loss_pct: 0.8333, rtt_echoes: 238, rtt_ms: 41.6,
    speed_samples: 3, median_download_mbps: 88.44, median_upload_mbps: 40 });
  assert.equal(full.steady, '3/4 runs');
  assert.equal(full.loss, '0.83% lost');
  assert.equal(full.rtt, '42 ms');
  assert.equal(full.speed, '88.4 ↓ / 40.0 ↑ Mb/s');
  assert.equal(full.kind, 'Reverse');
  assert.equal(full.where, 'IPv4 · 192.0.2.1');

  const game = groupRow({ name: 'KCP', kind: 'direct', preset: 'turbo+gaming', runs: 2, steady: 2, sent: 600,
    received: 600, loss_pct: 0, rtt_echoes: 600, rtt_ms: 18, speed_samples: 0 });
  assert.equal(game.gaming, true);
  assert.equal(game.preset, 'turbo');
  assert.equal(game.speed, '');
  assert.equal(game.loss, '0.00% lost');

  const bare = groupRow({ transport: 'ws', runs: 1, steady: 0 });
  assert.equal(bare.name, 'ws');
  assert.equal(bare.loss, '');
  assert.equal(bare.rtt, '');
});

test('the summary says what is saved and what was left out', () => {
  assert.match(historySummary({ runs: [] }), /Nothing saved/);
  assert.match(historySummary(null), /Nothing saved/);
  assert.equal(historySummary({ runs: [{ complete: true }] }), '1 saved test');
  assert.equal(historySummary({ runs: [{ complete: true }, { complete: false }] }),
    '2 saved tests, 1 stopped early and left out of the comparison');
});
