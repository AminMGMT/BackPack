import test from 'node:test';
import assert from 'node:assert/strict';
import { newIranAddress, addBackupAddress } from '../panel/js/lib/addresses.js';

test('a new Iran address is an IP or a hostname, host only', () => {
  assert.deepEqual(newIranAddress('203.0.113.9', '198.51.100.4:4443'), { host: '203.0.113.9' });
  assert.deepEqual(newIranAddress('  Iran.Example.com ', '198.51.100.4:4443'), { host: 'iran.example.com' });
  assert.deepEqual(newIranAddress('2001:db8::5', '198.51.100.4:4443'), { host: '2001:db8::5' });
  assert.deepEqual(newIranAddress('[2001:db8::5]', '198.51.100.4:4443'), { host: '2001:db8::5' });
});

test('what is not an address is refused with a reason', () => {
  for (const bad of ['', '   ', 'http://1.2.3.4', '1.2.3.4/24', '999.1.1.1', 'a b', '-bad.example', 'x..y', '[::1', 'host:99999']) {
    assert.ok(newIranAddress(bad, '1.1.1.1:443').error, `"${bad}" was accepted`);
  }
});

test('a port typed with the new address is refused, since the tunnel keeps its own', () => {
  const r = newIranAddress('203.0.113.9:8443', '198.51.100.4:4443');
  assert.match(r.error, /only the address/);
  assert.match(r.error, /under Edit/);
});

test('the address the tunnel already uses is not a change', () => {
  assert.match(newIranAddress('198.51.100.4', '198.51.100.4:4443').error, /already uses/);
  assert.match(newIranAddress('iran.example.com', 'iran.example.com:4443').error, /already uses/);
  assert.match(newIranAddress('2001:db8::5', '[2001:db8::5]:4443').error, /already uses/);
});

test('a backup address joins the list, spelled as the config takes it', () => {
  assert.deepEqual(addBackupAddress('203.0.113.9', '198.51.100.4:4443', []),
    { value: '203.0.113.9', list: '203.0.113.9' });
  assert.deepEqual(addBackupAddress('203.0.113.9:5555', '198.51.100.4:4443', ['192.0.2.7']),
    { value: '203.0.113.9:5555', list: '192.0.2.7, 203.0.113.9:5555' });
  assert.deepEqual(addBackupAddress('[2001:db8::5]:5555', '198.51.100.4:4443', []),
    { value: '[2001:db8::5]:5555', list: '[2001:db8::5]:5555' });
  assert.equal(addBackupAddress('2001:db8::5', '198.51.100.4:4443', []).value, '2001:db8::5');
});

test('a backup address the tunnel already has is refused, however it is written', () => {
  assert.match(addBackupAddress('198.51.100.4', '198.51.100.4:4443', []).error, /already has/);
  assert.match(addBackupAddress('198.51.100.4:4443', '198.51.100.4:4443', []).error, /already has/);
  assert.match(addBackupAddress('192.0.2.7:1', '198.51.100.4:4443', ['192.0.2.7']).error, /already has/);
  // The same host on a different port is a different server.
  assert.ok(addBackupAddress('198.51.100.4:5555', '198.51.100.4:4443', []).value);
});

test('what is not an address is refused as a backup too', () => {
  assert.ok(addBackupAddress('nope!', '1.1.1.1:443', []).error);
  assert.ok(addBackupAddress('', '1.1.1.1:443', []).error);
});
