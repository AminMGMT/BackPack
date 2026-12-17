import test from 'node:test';
import assert from 'node:assert/strict';
import { pingLine, pingSummary } from '../panel/js/lib/pingall.js';

test('each state of a path has its own line', () => {
  assert.deepEqual(pingLine({ name: 'a', result: 'good', ms: 42, loss: 0 }), { icon: 'check', text: 'a — 42 ms · loss 0%' });
  assert.equal(pingLine({ name: 'a', result: 'lossy', ms: 90, loss: 12.6 }).text, 'a — 90 ms · loss 13%');
  assert.equal(pingLine({ name: 'a', result: 'lossy', ms: 90, loss: 12.6 }).icon, 'warn');
  assert.equal(pingLine({ name: 'a', result: 'silent', target: '1.2.3.4:443' }).text, 'a — no reply (1.2.3.4:443)');
  assert.equal(pingLine({ name: 'a', result: 'none' }).text, 'a — not connected');
});

test('the summary counts what is wrong and says what was left out', () => {
  assert.equal(pingSummary({ rows: [] }), 'No tunnels configured.');
  assert.equal(pingSummary({ rows: [{ result: 'good' }] }), '1 tunnel measured.');
  assert.equal(pingSummary({ rows: [{ result: 'good' }, { result: 'silent' }, { result: 'lossy' }], more: 4 }),
    '3 tunnels measured · 1 not answering · 1 losing packets · 4 more not listed.');
});
