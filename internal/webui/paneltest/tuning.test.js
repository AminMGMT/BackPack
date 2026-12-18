import test from 'node:test';
import assert from 'node:assert/strict';
import { tuningBlock, highConcurrencyText } from '../panel/js/lib/tuning.js';

test('a card that cannot act says why, in the order a person would fix it', () => {
  assert.match(tuningBlock(null), /Reading/);
  assert.match(tuningBlock({ linux: false, root: true }), /only supported on Linux/);
  assert.match(tuningBlock({ linux: true, root: false }), /not running as root/);
  assert.equal(tuningBlock({ linux: true, root: true }), '');
});

test('the high-concurrency profile reads as on with its range, or off', () => {
  assert.equal(highConcurrencyText({ highConcurrency: true, highConcurrencyRange: '10240 65535' }),
    'On — source ports 10240 65535');
  assert.match(highConcurrencyText({ highConcurrency: false }), /^Off/);
});
