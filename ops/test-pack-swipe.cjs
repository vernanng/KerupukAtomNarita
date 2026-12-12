const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {join} = require('node:path');
const {runInNewContext} = require('node:vm');

const source = readFileSync(join(__dirname, '../web/static/home.js'), 'utf8');
const setup = source.slice(source.indexOf('function setupPackSwipe('), source.indexOf('function setupStorePicker('));
const listeners = {};
const steps = [];
const document = new EventTarget();
const pack = {
  classList: new Set(),
  style: {removeProperty(name) { delete this[name]; }},
};
pack.classList.remove = pack.classList.delete;
const stage = {
  classList: new Set(),
  setPointerCapture() {},
  addEventListener(type, listener) { listeners[type] = listener; },
};
runInNewContext(setup + 'setupPackSwipe(stage, step)', {
  stage, document,
  step: direction => steps.push(direction),
  getComputedStyle: () => ({translate: '0px'}),
});
function send(type, clientX, clientY, timeStamp, options) {
  document.dispatchEvent(new Event(type));
  listeners[type]({
    pointerType: 'touch', pointerId: 1, isPrimary: true,
    target: {closest: () => pack}, clientX, clientY, timeStamp, ...options,
  });
}

send('pointerdown', 120, 50, 0);
send('pointermove', 70, 54, 100);
assert.equal(pack.style.translate, '-50px');
send('pointerup', 70, 54, 105);
assert.deepEqual(steps, [1]);
assert.equal(pack.style.translate, undefined);

send('pointerdown', 120, 50, 200);
send('pointermove', 150, 51, 225);
send('pointerup', 150, 51, 240);
assert.deepEqual(steps, [1, -1]);

for (const [x, y, end] of [
  [135, 51, 'pointerup'],
  [145, 155, 'pointerup'],
  [50, 51, 'pointercancel'],
  [50, 51, 'lostpointercapture'],
]) {
  send('pointerdown', 120, 50, 300);
  send('pointermove', x, y, 450);
  send(end, x, y, 460);
  assert.deepEqual(steps, [1, -1]);
  assert.equal(pack.style.translate, undefined);
}

send('pointerdown', 120, 50, 600);
send('pointermove', 50, 51, 630);
document.dispatchEvent(new Event('pointerdown')); // Second touch outside the gallery.
send('pointerup', 50, 51, 640);
assert.deepEqual(steps, [1, -1]);
assert.equal(pack.style.translate, undefined);
