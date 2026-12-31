import test from 'node:test';
import assert from 'node:assert/strict';
import { nativeFields, nativeProblem, nativePayload, nativeRows } from '../panel/js/lib/native.js';

const keys = (kind, m) => nativeFields(kind, m, {}).map(f => f.key);

test('AmneziaWG has no kharej address, a kernel tunnel must have one', () => {
  assert.ok(!keys('awg', null).includes('remoteHost'));
  assert.ok(keys('fou-gre', { udpPort: true }).includes('remoteHost'));
});

test('only the methods with a UDP port ask for one, and only xgre asks for a key', () => {
  assert.ok(keys('awg', null).includes('port'));
  assert.ok(keys('gue-ipip', { udpPort: true }).includes('port'));
  assert.ok(!keys('ipip', {}).includes('port'));
  assert.ok(keys('xgre', {}).includes('greKey'));
  assert.ok(!keys('fou-gre', { udpPort: true }).includes('greKey'));
});

test('a method that carries IPv6 inside has no forwarded ports to ask for', () => {
  assert.ok(!keys('sit', { innerV6Only: true }).includes('ports'));
  assert.ok(!keys('sit', { innerV6Only: true }).includes('proxyProtocol'));
  assert.ok(keys('ipip', {}).includes('ports'));
  assert.ok(keys('ipip', {}).includes('proxyProtocol'));
  assert.ok(keys('fou-gre', { udpPort: true }).includes('proxyProtocol'));
  assert.ok(!keys('awg', null).includes('proxyProtocol'));
});

test('the server\'s defaults fill the fields', () => {
  const f = nativeFields('awg', null, { name: 'awg-iran-25999', localHost: '203.0.113.5', port: 25999, localIp: '10.254.248.1/32' });
  assert.equal(f.find(x => x.key === 'name').value, 'awg-iran-25999');
  assert.equal(f.find(x => x.key === 'port').value, 25999);
});

test('what cannot work is refused before the server is asked', () => {
  const ok = { name: 'k1', localHost: '203.0.113.5', remoteHost: '198.51.100.7' };
  assert.equal(nativeProblem('fou-gre', ok), '');
  assert.match(nativeProblem('fou-gre', { ...ok, name: 'bad name' }), /name/);
  assert.match(nativeProblem('fou-gre', { ...ok, remoteHost: '' }), /kharej/);
  assert.equal(nativeProblem('awg', { ...ok, remoteHost: '' }), '');
  assert.match(nativeProblem('awg', { ...ok, localHost: '' }), /public IP/);
  assert.match(nativeProblem('awg', { ...ok, port: '70000' }), /port/);
});

test('the request has numbers as numbers and blanks as zero', () => {
  const p = nativePayload('xgre', { name: ' x1 ', localHost: '1.1.1.1', remoteHost: '2.2.2.2', greKey: '77', mtu: '', acceptUdp: true, proxyProtocol: true });
  assert.equal(p.name, 'x1');
  assert.equal(p.greKey, 77);
  assert.equal(p.mtu, 0);
  assert.equal(p.port, 0);
  assert.equal(p.acceptUdp, true);
  assert.equal(p.proxyProtocol, true);
  assert.equal(p.kind, 'xgre');
  assert.equal(nativePayload('awg', { name: 'a1', proxyProtocol: true }).proxyProtocol, false);
});

test('the rows are escaped and carry data-nf, not a name the form would post', () => {
  const html = nativeRows([{ key: 'name', label: 'Name <b>', value: 'a"b' }, { key: 'acceptUdp', label: 'UDP', type: 'check', value: true }]);
  assert.ok(html.includes('data-nf="name"') && html.includes('data-nf="acceptUdp"'));
  assert.ok(!html.includes(' name='));
  assert.ok(!html.includes('Name <b>') && html.includes('Name &lt;b&gt;'));
  assert.ok(html.includes('checked'));
});
