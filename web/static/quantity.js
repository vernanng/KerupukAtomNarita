// Keep rapid quantity taps in order across HTMX swaps, including the first guest cookie.
(() => {
  let active;
  const pending = [];
  const status = document.querySelector('.navigation-status');

  function actionButton(form, value) {
    return Array.from(form.elements).find(el => el.name === 'action' && el.value === value);
  }

  document.addEventListener('submit', event => {
    if (!window.htmx || event.target.id !== 'edit-cart') return;
    const value = event.submitter?.value;
    if (!value?.includes(':')) return;
    if (active) {
      event.preventDefault();
      event.stopImmediatePropagation();
      pending.push(value);
    } else {
      active = { value, restoreFocus: document.activeElement === event.submitter };
    }
  }, true);

  document.addEventListener('htmx:finally:request', event => {
    const { ctx } = event.detail;
    if (!active || ctx.request.form?.id !== 'edit-cart') return;
    const { value, restoreFocus } = active;
    const key = value.split(':')[0];
    active = null;
    if (ctx.response?.status !== 200) {
      pending.length = 0;
      return;
    }
    const form = document.getElementById('edit-cart');
    const button = restoreFocus && form && actionButton(form, value);
    const item = document.getElementById('product-' + key);
    if (button && !button.disabled) button.focus({ preventScroll: true });
    if (item) {
      if (!button || button.disabled) {
        item.tabIndex = -1;
        item.focus({ preventScroll: true });
      }
      const row = item.closest('.checkout-product, .checkout-item');
      const quantity = row?.querySelector('output')?.textContent;
      const subtotal = document.querySelector('[data-subtotal]')?.textContent;
      if (quantity && subtotal) {
        status.dataset.cartUpdate = '';
        status.textContent = row.querySelector('h2, h3').textContent + ' · ' + quantity + '. Subtotal ' + subtotal + '.';
      }
    }
    while (form && pending.length) {
      const action = pending.shift();
      const button = actionButton(form, action);
      if (button && !button.disabled) {
        setTimeout(() => form.requestSubmit(button), 0);
        break;
      }
    }
  });
})();

document.addEventListener('change', event => {
  if (!event.target.matches('.checkout-delivery input[name="method"]')) return;
  const total = document.querySelector('[data-review-total]');
  if (!total) return;
  const fee = Number(event.target.dataset.fee);
  const rupiah = n => 'Rp ' + n.toLocaleString('id-ID');
  document.querySelector('[data-review-fee]').textContent = rupiah(fee);
  total.textContent = rupiah(Number(total.dataset.subtotalValue) + fee);
});
