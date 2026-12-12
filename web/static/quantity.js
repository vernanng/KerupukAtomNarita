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

function syncDeliveryForm(form) {
  if (!form) return;
  const selected = form.querySelector('input[name="method"]:checked');
  const method = selected?.value || '';
  const addressWrap = form.querySelector('[data-delivery-address]');
  if (addressWrap) {
    const needsAddress = method === 'batam' || method === 'karimun';
    const field = addressWrap.querySelector('#delivery-address');
    const label = addressWrap.querySelector('label[for="delivery-address"]');
    addressWrap.hidden = !needsAddress;
    if (field) {
      field.disabled = !needsAddress;
      field.required = needsAddress;
    }
    if (label) {
      label.textContent = method === 'karimun'
        ? 'Nama pelabuhan tujuan di Kabupaten Karimun'
        : 'Alamat lengkap pengantaran di Batam';
    }
  }
  const online = form.querySelector('input[name="payment_method"][value="online"]');
  const atPickup = form.querySelector('input[name="payment_method"][value="at_pickup"]');
  const shipping = Boolean(method) && method !== 'pickup';
  if (atPickup) {
    atPickup.disabled = shipping;
    if (shipping && online) {
      online.checked = true;
    }
  }
  const total = document.querySelector('[data-review-total]');
  const feeOutput = document.querySelector('[data-review-fee]');
  if (selected && total && feeOutput) {
    const fee = Number(selected.dataset.fee);
    const rupiah = n => 'Rp ' + n.toLocaleString('id-ID');
    feeOutput.textContent = rupiah(fee);
    total.textContent = rupiah(Number(total.dataset.subtotalValue) + fee);
  }
}

syncDeliveryForm(document.querySelector('.checkout-delivery'));
document.addEventListener('htmx:after:swap', () => {
  syncDeliveryForm(document.querySelector('.checkout-delivery'));
});
document.addEventListener('change', event => {
  if (!event.target.matches('.checkout-delivery input[name="method"]')) return;
  syncDeliveryForm(event.target.closest('.checkout-delivery'));
});
