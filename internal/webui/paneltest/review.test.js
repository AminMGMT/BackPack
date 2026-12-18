import test from 'node:test';
import assert from 'node:assert/strict';
import { changeLine, isNoChange } from '../panel/js/lib/review.js';

test('a change reads as the setting, what it was and what it becomes', () => {
  assert.deepEqual(changeLine({ field: 'client.transport', before: 'tcp', after: 'wsmux' }),
    { icon: 'logs', text: 'client.transport: tcp → wsmux' });
  assert.equal(changeLine({ field: 'server.token', before: '(hidden)', after: '(hidden)' }).text,
    'server.token: (hidden) → (hidden)');
});

test('an edit that changes nothing is told apart from a failure', () => {
  assert.equal(isNoChange(null, []), true);
  assert.equal(isNoChange(new Error('nothing to change'), undefined), true);
  assert.equal(isNoChange(new Error('invalid server address or port'), undefined), false);
  assert.equal(isNoChange(null, [{ field: 'a' }]), false);
});
