const assert = require('node:assert/strict');
const vm = require('node:vm');
const script = require('node:fs').readFileSync('web/static/webmcp.js', 'utf8');
vm.runInNewContext(script, { document: {} });

const stock = {};
const card = { querySelector: () => ({ dataset: stock, textContent: 'Bulat' }) };
const fields = ['bulat', 'small'].map(name => ({
  name, value: 0, validity: {}, get valueAsNumber() { return this.value === '' ? NaN : Number(this.value); },
  dataset: name === 'small' ? { packGrams: '500', price: '40000' } : {},
  closest: () => card, removeAttribute() {},
}));
let updates = 0;
const form = {
  elements: { method: { value: 'pickup' } },
  isConnected: true, dataset: { price: '80000' }, querySelectorAll: () => fields,
  dispatchEvent(event) { assert.equal(event.type, 'input'); updates++; },
};
let active = form, swap;
const tools = new Map();
const document = {
  querySelector: () => active,
  addEventListener(event, listener) {
    assert.equal(event, 'htmx:after:swap');
    swap = listener;
  },
  modelContext: { registerTool(tool, { signal }) {
    assert(!tools.has(tool.name));
    tools.set(tool.name, tool.execute);
    signal.addEventListener('abort', () => tools.delete(tool.name));
  } },
};
vm.runInNewContext(script, { document, Event, AbortController });
swap();
const list = tools.get('list_narita_products');
const stage = tools.get('stage_narita_quantities');
assert.equal(list({})[0].inStock, null);
assert(stage({ bulat: 1 }).error);
stock.available = '2';
assert.deepEqual({ ...list({})[0] }, {
  id: 'bulat', name: 'Bulat', quantity: 0, priceIDR: 80000, grams: 1000, inStock: true,
});
assert.equal(stage({ bulat: 1, small: 2 })[1].priceIDR, 40000);
for (const input of [null, {}, [], { contact_phone: 1 }, { bulat: -1 }, { bulat: '1' },
  { bulat: 0.5 }, { bulat: 2, small: 1 }]) assert(stage(input).error);
assert.equal(updates, 1);
assert.equal(list({})[0].quantity, 1);
assert.equal(stage({ bulat: 0 })[1].quantity, 2);
fields[0].value = '';
assert.equal(stage({ small: 1 })[0].quantity, 0);
assert.equal(fields[0].value, '');
fields[0].validity.badInput = true;
assert(stage({ small: 2 }).error);
fields[0].validity.badInput = false;
stock.available = '60';
form.elements.method.value = 'kantor_pos';
assert(stage({ bulat: 50 }).error);
assert.equal(fields[0].value, '');
assert.equal(stage({ bulat: 50, small: 0 })[0].quantity, 50);
fields[0].disabled = true;
assert(stage({ bulat: 1 }).error);
active = null;
swap();
assert.equal(tools.size, 0);
assert(list({}).error);
active = form;
swap();
assert.equal(tools.size, 2);
