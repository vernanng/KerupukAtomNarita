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
const adsPurchase = 'AW-18162754374/TESTPURCHASE';

function run(page, {consent = true, purchaseData = null} = {}) {
  const origin = 'https://shop.example.com';
  const landing = origin + page + '?gclid=fixture_click&email=person@example.com&utm_source=dispatch&phone=123&utm_term=person@example.com';
  const variant = {dataset: {storeVariant: '51578262388793', variantName: 'Bulat 1 kg', price: '120000'}};
  const shopListeners = {};
  const linkListeners = [];
  const makeCard = (key, itemID, name, initialQty = 0) => {
    const qty500gInput = {tagName: 'INPUT', dataset: {variant: key + '-500g', variantName: name + ' 500 g', price: '60000'}, value: '0'};
    const qtyInput = {tagName: 'INPUT', dataset: {variant: itemID, variantName: name + ' 1 kg', price: '120000'}, value: String(initialQty)};
    return {
      qty500gInput,
      qtyInput,
      querySelectorAll(selector) {
        assert.equal(selector, '[data-variant]');
        return [qty500gInput, qtyInput];
      },
      querySelector(selector) {
        if (selector === '[data-variant]') return qtyInput;
        if (selector === 'input[type="number"]') return qtyInput;
        assert.equal(selector, 'strong');
        return {textContent: ' ' + name + ' '};
      },
    };
  };
  const cards = [
    makeCard('bulat', '51578262388793', 'Bulat', 0),
    makeCard('panjang', '51578262454329', 'Panjang', 0),
  ];
  const shop = {
    dataset: {price: '120000', price500g: '60000'},
    querySelectorAll(selector) {
      assert.equal(selector, '.choice');
      return cards;
    },
    addEventListener(event, fn) {
      shopListeners[event] = fn;
    },
  };
  const ctaLink = {
    addEventListener(event, fn) {
      if (event === 'click') linkListeners.push(fn);
    },
  };
  const parentPage = {
    URL: landing,
    title: 'Narita',
    referrer: 'https://example.com/private?phone=123',
    defaultView: {performance: {getEntriesByType: () => [{name: landing}]}},
    querySelector(selector) {
      if (selector === '.warisan-order') return page === '/' ? shop : null;
      if (selector === '.grosir-inquiry') return page === '/grosir' ? {} : null;
      if (selector === '[data-store-variant]') return page.startsWith('/produk/') ? variant : null;
      if (selector === '[data-google-purchase]') return purchaseData;
      return null;
    },
    querySelectorAll(selector) {
      if (selector === 'a[href^="/?"]' && page.startsWith('/produk/')) return [ctaLink];
      return [];
    },
  };
  const window = {parent: {document: parentPage}};
  const loads = [];
  const cookies = [];
  const document = {
    documentElement: {dataset: {stream, merchant, ads, adsViewItem, adsPurchase}},
    get cookie() { return consent ? 'narita_statistik=auto' : 'narita_statistik=no'; },
    set cookie(value) { cookies.push(value); },
    createElement: () => ({}),
    head: {append: element => loads.push(element.src)},
  };
  runInNewContext(script, {window, document, URL});
  const queue = Array.from(window.dataLayer || [], call => Array.from(call));
  const entries = () => JSON.parse(JSON.stringify(Array.from(window.dataLayer || [], call => Array.from(call))));
  return {
    queue,
    entries: entries(),
    liveEntries: entries,
    loads,
    cookies,
    cards,
    triggerShopChange: () => shopListeners.change?.(),
    triggerVariantCTA: () => linkListeners.forEach(fn => fn()),
    revoke: () => {consent = false;},
  };
}

for (const [path, events] of [
  ['/', ['page_view', 'conversion', 'view_item_list']],
  ['/grosir', ['page_view', 'conversion']],
  ['/produk/bulat', ['page_view', 'conversion', 'view_item', 'conversion']],
  ['/pesan', ['page_view']],
  ['/blog', ['page_view']],
  ['/policies/shipping-policy', ['page_view']],
]) {
  const {queue, entries, liveEntries, loads, cookies, cards, triggerShopChange, triggerVariantCTA, revoke} = run(path);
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
  assert.doesNotMatch(JSON.stringify(emitted), /person@example|phone=|\/private/);
  if (path === '/') {
    assert.equal(emitted[1][2].send_to, ads);
    assert.equal(emitted[2][2].item_list_name, 'Varian Narita');
    assert.deepEqual(emitted[2][2].items.map(item => item.item_name), ['Bulat 500 g', 'Bulat 1 kg', 'Panjang 500 g', 'Panjang 1 kg']);
    // Increase Bulat 1 kg to 2 -> emits add_to_cart with delta 2 (240000).
    cards[0].qtyInput.value = '2';
    triggerShopChange();
    // Increase Bulat 500 g to 1 -> emits add_to_cart with delta 1 (60000).
    cards[0].qty500gInput.value = '1';
    triggerShopChange();
    // Decrease Bulat 1 kg to 1 -> must NOT emit add_to_cart.
    cards[0].qtyInput.value = '1';
    triggerShopChange();
    const afterChange = liveEntries().filter(([cmd, name]) => cmd === 'event' && name === 'add_to_cart');
    assert.equal(afterChange.length, 2);
    assert.equal(afterChange[0][2].value, 240000);
    assert.equal(afterChange[0][2].currency, 'IDR');
    assert.deepEqual(afterChange[0][2].items, [{item_id: '51578262388793', item_name: 'Bulat 1 kg', price: 120000, quantity: 2}]);
    assert.equal(afterChange[1][2].value, 60000);
    assert.deepEqual(afterChange[1][2].items, [{item_id: 'bulat-500g', item_name: 'Bulat 500 g', price: 60000, quantity: 1}]);
  } else if (path === '/grosir') {
    assert.equal(emitted[1][2].send_to, ads);
  } else if (path.startsWith('/produk/')) {
    assert.equal(emitted[1][2].send_to, ads);
    assert.deepEqual(emitted[2][2].send_to, [stream, merchant]);
    assert.equal(emitted[3][2].send_to, adsViewItem);
    assert.equal(emitted[3][2].currency, 'IDR');
    assert.equal(emitted[3][2].value, 120000);
    assert.deepEqual(emitted[2][2].items, [{item_id: '51578262388793', item_name: 'Bulat 1 kg', price: 120000, quantity: 1}]);
    triggerVariantCTA();
    const afterCTA = liveEntries().filter(([cmd, name]) => cmd === 'event' && name === 'add_to_cart');
    assert.equal(afterCTA.length, 1);
    assert.equal(afterCTA[0][2].value, 120000);
  }
  queue.find(([command, , field]) => command === 'get' && field === 'client_id')[3]('123.456');
  revoke();
  // Subsequent changes after revoking consent must emit nothing.
  if (path === '/') {
    cards[1].qtyInput.value = '3';
    triggerShopChange();
    assert.equal(liveEntries().filter(([cmd, name]) => cmd === 'event' && name === 'add_to_cart').length, 2);
  } else if (path.startsWith('/produk/')) {
    triggerVariantCTA();
    assert.equal(liveEntries().filter(([cmd, name]) => cmd === 'event' && name === 'add_to_cart').length, 1);
  }
  queue.find(([command, , field]) => command === 'get' && field === 'session_id')[3]('1734000000');
  assert.equal(cookies.length, 1);
  assert.match(cookies[0], /^narita_ga_client=123\.456;/);
}

for (const path of ['/pesan/cepat/fixture', '/orders/123']) {
  const {entries, loads} = run(path);
  assert.deepEqual(entries, []);
  assert.deepEqual(loads, []);
}

const purchaseResult = run('/orders/42', {
  consent: true,
  purchaseData: {dataset: {googlePurchase: 'NARITA-42', googleValue: '360000'}},
});
assert.deepEqual(purchaseResult.loads, ['https://www.googletagmanager.com/gtag/js?id=AW-18162754374']);
const purchaseEvents = purchaseResult.entries.filter(([cmd]) => cmd === 'event');
assert.equal(purchaseEvents.length, 1);
assert.equal(purchaseEvents[0][1], 'conversion');
assert.deepEqual(purchaseEvents[0][2], {
  send_to: adsPurchase,
  value: 360000,
  currency: 'IDR',
  transaction_id: 'NARITA-42',
});
assert.equal(purchaseResult.entries.find(([cmd]) => cmd === 'config')[2].page_location, 'https://shop.example.com/orders/confirmed');
assert.doesNotMatch(JSON.stringify(purchaseResult.entries), /orders\/42|person@example|gclid/);

const denied = run('/', {consent: false});
assert.deepEqual(denied.entries, []);
assert.deepEqual(denied.loads, []);

// Verify home.js dispatches bubbling 'change' events when [data-by] or [data-quick-buy] changes quantities.
const homeScript = readFileSync(join(__dirname, '../web/static/home.js'), 'utf8');
assert.match(homeScript, /input\.dispatchEvent\(new Event\('change', \{bubbles: true\}\)\)/);
console.log('Google queue verified for storefront, add_to_cart, purchase, variant, and private routes');
