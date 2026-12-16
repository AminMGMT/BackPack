/* Adding forwarded ports: what is kept, what is refused. Run with
 * node --test internal/webui/paneltest/ */

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { addPorts } from '../panel/js/lib/ports.js';

test('a new port is appended and the rest of the list is kept', () => {
  const r = addPorts('8443', '80,443=127.0.0.1:8080');
  assert.equal(r.error, undefined);
  assert.equal(r.list, '80,443=127.0.0.1:8080,8443');
  assert.deepEqual(r.added, ['8443']);
});

test('several ports can be typed at once', () => {
  assert.equal(addPorts('8001, 8002\n8003=10.0.0.5:80', '').list, '8001,8002,8003=10.0.0.5:80');
});

test('a tunnel with no ports yet takes the first one', () => {
  assert.equal(addPorts('2222', undefined).list, '2222');
});

test('a port already forwarded is refused, however it was written', () => {
  assert.match(addPorts('443', '80,443=127.0.0.1:8080').error, /443 is already forwarded/);
  assert.match(addPorts('80=1.1.1.1:9', '80').error, /80 is already forwarded/);
});

test('the same port twice in one entry is refused', () => {
  assert.match(addPorts('9000 9000', '80').error, /9000 is already forwarded/);
});

test('nothing typed is refused', () => {
  assert.match(addPorts('  ,  ', '80').error, /Type the port/);
  assert.match(addPorts('', '80').error, /Type the port/);
});
