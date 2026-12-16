const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {join} = require('node:path');
const {runInNewContext} = require('node:vm');
const source = readFileSync(join(__dirname, '../web/static/home.js'), 'utf8');
const setup = source.slice(source.indexOf('function measurementEnabled('), source.indexOf('function setupPackSwipe('));

function visit(cookies, blocked = false, privacy = false) {
  const frames = [];
  const beacons = [];
  const host = () => ({dataset: {}, append: frame => frames.push(frame.src)});
  const preference = () => ({dataset: {}, closest: () => ({}), addEventListener(_, fn) { this.change = fn; }});
  const nodes = {'[data-meta-statistics]': host()};
  if (privacy) {
    nodes['[data-google-preference]'] = preference();
    nodes['[data-meta-preference]'] = preference();
  } else {
    nodes['[data-store-statistics]'] = host();
  }
  const document = {
    get cookie() {return [...cookies].map(pair => pair.join('=')).join('; ');},
    set cookie(value) {
      if (blocked) return;
      const [key, v] = value.split(';')[0].split('=');
      if (v) cookies.set(key, v);
      else cookies.delete(key);
    },
    querySelector: key => nodes[key],
    querySelectorAll: () => [],
    createElement: () => ({}),
    addEventListener(_, fn) {this.swap = fn;},
  };
  runInNewContext(setup, {document, location: {pathname: '/', search: ''}, URLSearchParams,
    crypto: require('node:crypto').webcrypto, navigator: {sendBeacon: url => beacons.push(url)},
    queueMicrotask: fn => fn()});
  document.swap();
  return {frames, nodes, beacons};
}

const jar = new Map();
assert.deepEqual(visit(jar, true).frames, []);
const both = ['/statistik/toko', '/statistik/meta?page=%2F'];
assert.deepEqual(visit(jar).frames, both);
assert.equal(jar.get('narita_statistik'), 'auto');
assert.equal(jar.get('narita_meta_consent'), 'auto');
const {nodes, beacons} = visit(jar, false, true);
const google = nodes['[data-google-preference]'];
const meta = nodes['[data-meta-preference]'];
assert.ok(google.checked && meta.checked);
google.checked = false;
google.change();
assert.deepEqual(visit(jar).frames, both.slice(1));
meta.checked = false;
meta.change();
assert.deepEqual(beacons, ['/statistik/meta/revoke']);
assert.ok(!jar.has('narita_meta_fbp'));
assert.deepEqual(visit(jar).frames, []);
google.checked = meta.checked = true;
google.change();
meta.change();
assert.deepEqual(visit(jar).frames, both);
