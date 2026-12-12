// Exercise the shipped Google queue with a local DOM fixture and no tag requests.
const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {join} = require('node:path');
const {runInNewContext} = require('node:vm');

const script = readFileSync(join(__dirname, '../web/static/store-events.js'), 'utf8');
const stream = 'G-WFMQGQ7MTS';
const merchant = 'MC-EHZ6ZQGRFJ';
const ads = 'AW-18162754374/ZXQcCOCewskdEMbG1tRD';
const adsViewItem = 'AW-18162754374/u6KPCOOewskdEMbG1tRD';

function run(page, consent = true) {
  const origin = 'https://shop.example.com';
  const landing = origin + page + '?gclid=fixture_click&email=person@example.com&utm_source=dispatch&phone=123&utm_term=person@example.com';
  const variant = {dataset: {storeVariant: '51578262388793', variantName: 'Bulat', price: '80000'}};
  const makeCard = (itemID, name) => ({
    querySelector(selector) {
      if (selector === '[data-variant]') return {dataset: {variant: itemID}};
      assert.equal(selector, 'strong');
      return {textContent: ' ' + name + ' '};
    },
  });
  const shop = {
    dataset: {price: '80000'},
    querySelectorAll(selector) {
      assert.equal(selector, '.choice');
      return [makeCard('51578262388793', 'Bulat'), makeCard('51578262454329', 'Panjang')];
    },
  };
  const parentPage = {
    URL: landing,
    title: 'Narita',
    referrer: 'https://example.com/private?phone=123',
    defaultView: {performance: {getEntriesByType: () => [{name: landing}]}},
    querySelector(selector) {
      if (selector === '.warisan-order') return page.startsWith('/produk/') ? null : shop;
      if (selector === '[data-store-variant]') return page.startsWith('/produk/') ? variant : null;
      return null;
    },
  };
  const window = {parent: {document: parentPage}};
  const loads = [];
  const cookies = [];
  const document = {
    documentElement: {dataset: {stream, merchant, ads, adsViewItem}},
    get cookie() { return consent ? 'narita_statistik=yes' : 'narita_statistik=no'; },
    set cookie(value) { cookies.push(value); },
    createElement: () => ({}),
    head: {append: element => loads.push(element.src)},
  };
  runInNewContext(script, {window, document, URL});
  const queue = Array.from(window.dataLayer || [], call => Array.from(call));
  const entries = JSON.parse(JSON.stringify(queue));
  return {queue, entries, loads, cookies, revoke: () => {consent = false;}};
}

for (const [path, events] of [
  ['/', ['page_view', 'conversion', 'view_item_list']],
  ['/produk/bulat', ['page_view', 'conversion', 'view_item', 'conversion']],
]) {
  const {queue, entries, loads, cookies, revoke} = run(path);
  assert.deepEqual(loads, ['https://www.googletagmanager.com/gtag/js?id=' + stream]);
  assert.deepEqual(entries[0], ['consent', 'default', {
    analytics_storage: 'granted', ad_storage: 'denied', ad_user_data: 'denied', ad_personalization: 'denied',
  }]);
  const emitted = entries.filter(([command]) => command === 'event');
  assert.deepEqual(emitted.map(([, event]) => event), events);
  const pageView = emitted[0][2];
  assert.equal(pageView.page_location, 'https://shop.example.com' + path + '?gclid=fixture_click&utm_source=dispatch');
  assert.equal(pageView.page_referrer, 'https://example.com/');
  assert.deepEqual(pageView.send_to, [stream, merchant]);
  assert.equal(emitted[1][2].send_to, ads);
  assert.doesNotMatch(JSON.stringify(emitted), /person@example|phone=|\/private/);
  if (path === '/') {
    assert.deepEqual(emitted[2][2].items.map(item => item.item_name), ['Bulat', 'Panjang']);
  } else {
    assert.deepEqual(emitted[2][2].send_to, [stream, merchant]);
    assert.equal(emitted[3][2].send_to, adsViewItem);
    assert.equal(emitted[3][2].currency, 'IDR');
    assert.equal(emitted[3][2].value, 80000);
    assert.deepEqual(emitted[2][2].items, [{item_id: '51578262388793', item_name: 'Bulat', price: 80000, quantity: 1}]);
  }
  queue.find(([command, , field]) => command === 'get' && field === 'client_id')[3]('123.456');
  revoke();
  queue.find(([command, , field]) => command === 'get' && field === 'session_id')[3]('1734000000');
  assert.equal(cookies.length, 1);
  assert.match(cookies[0], /^narita_ga_client=123\.456;/);
}
for (const path of ['/pesan/cepat/fixture', '/orders/123']) {
  const {entries, loads} = run(path);
  assert.deepEqual(entries, []);
  assert.deepEqual(loads, []);
}
const denied = run('/', false);
assert.deepEqual(denied.entries, []);
assert.deepEqual(denied.loads, []);
console.log('Google queue verified for the storefront, variant and private routes');
