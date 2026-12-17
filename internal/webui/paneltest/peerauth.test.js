import test from 'node:test';
import assert from 'node:assert/strict';
import { peerAuthPrompt } from '../panel/js/lib/peerauth.js';

test('turning it on warns about an older other end, turning it off about the token', () => {
  const on = peerAuthPrompt('t1', false);
  assert.match(on.title, /Turn on/);
  assert.match(on.body, /v2\.0\.0 or later/);
  assert.equal(on.go, 'Turn on');
  const off = peerAuthPrompt('t1', true);
  assert.match(off.title, /Turn off/);
  assert.match(off.body, /in the clear/);
  assert.equal(off.go, 'Turn off');
});
