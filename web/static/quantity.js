// Keep rapid quantity taps in order across HTMX swaps, including the first guest cookie.
(() => {
  let active;
  const pending = [];
  const status = document.querySelector('.navigation-status');

  function actionButton(form, value) {
    return Array.from(form.elements).find(el => el.name === 'action' && el.value === value);
  }

  document.addEventListener('input', event => {
    const basket = event.target.closest('[data-basket]');
    if (!basket) return;
    const price = Number(basket.dataset.price);
    const amount = kg => 'Rp ' + (kg * price).toLocaleString('id-ID');
    let weight = 0;
    for (const group of basket.querySelectorAll('.quantity-edit')) {
      const field = group.querySelector('input');
      const kg = field.validity.valid ? field.valueAsNumber : 0;
      weight += kg;
      const line = group.closest('[data-item]')?.querySelector('[data-line-total]');
      if (line) line.textContent = amount(kg);
      for (const button of group.querySelectorAll('button')) {
        const step = Number(button.value.split(':')[1]);
        button.disabled = step < 0 ? !kg : kg + step > Math.min(group.dataset.stock, field.max);
      }
    }
    basket.querySelector('[data-weight]').textContent = weight + ' kg';
    basket.querySelector('[data-subtotal]').textContent = amount(weight);
  });

  document.addEventListener('htmx:before:request', event => {
    const { request } = event.detail.ctx;
    if (event.defaultPrevented || request.form?.id !== 'edit-cart') return;
    for (const field of document.querySelectorAll('.quantity-edit input')) {
      if (request.submitter?.value === 'update' && field === document.activeElement) {
        event.detail.ctx.focusField = field.name;
      }
      field.readOnly = true;
    }
  });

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
    if (ctx.request.form?.id !== 'edit-cart') return;
    for (const field of document.querySelectorAll('.quantity-edit input')) field.readOnly = false;
    const name = ctx.focusField;
    if (name && ctx.response?.status === 200) {
      document.getElementById('edit-cart')?.elements.namedItem(name)?.focus();
      status.textContent = 'Jumlah diperbarui.';
    }
    if (!active) return;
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
      const field = row?.querySelector('.quantity-edit input');
      const quantity = field && field.value + ' kg';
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
