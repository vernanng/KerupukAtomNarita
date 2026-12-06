document.addEventListener('click', event => {
  const control = event.target.closest('[data-step], [data-remove]');
  if (!control || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
  const form = control.closest('[data-basket]');
  if (!form) return;
  const row = control.closest('[data-item]');
  const stepper = control.closest('[data-quantity-stepper]') || row.querySelector('[data-quantity-stepper]');
  const input = stepper.querySelector('input');
  const max = 4294967295;
  const kg = control.hasAttribute('data-remove') ? 0 : Math.max(0, Math.min(max, Number(input.value) + Number(control.dataset.step)));
  event.preventDefault();
  input.value = kg;
  stepper.querySelector('output').textContent = kg + ' kg';
  stepper.querySelector('[data-step="-1"]').setAttribute('aria-disabled', String(kg === 0));

  const query = new URLSearchParams();
  let weight = 0;
  for (const [key,value] of new FormData(form)) {
    if (Number(value)) query.set(key, value);
    weight += Number(value);
  }
  function cartURL(path, params) {
    return params.size ? path + '?' + params : path;
  }
  const path = form.dataset.basket === 'cart' ? '/pesan/keranjang' : '/pesan';
  if (row && !weight) {
    location.replace(path);
    return;
  }
  const money = value => 'Rp ' + new Intl.NumberFormat('id-ID').format(value);
  form.querySelector('[data-weight]').textContent = weight + ' kg';
  form.querySelector('[data-subtotal]').textContent = money(weight * Number(form.dataset.price));
  if (row && kg) row.querySelector('[data-line-total]').textContent = money(kg * Number(form.dataset.price));
  if (row && !kg) {
    const next = row.nextElementSibling || row.parentNode.querySelector('.checkout-actions');
    row.remove();
    next.querySelector('a').focus();
  }
  history.replaceState(history.state, '', cartURL(path, query));
  document.querySelectorAll('[data-cart-path]').forEach(link => {
    link.href = cartURL(link.dataset.cartPath, query);
  });
  for (const link of form.querySelectorAll('[data-step], [data-remove]')) {
    const field = link.closest('[data-quantity-stepper], [data-item]').querySelector('input');
    const next = link.hasAttribute('data-remove') ? 0 : Math.max(0, Math.min(max, Number(field.value) + Number(link.dataset.step)));
    const params = new URLSearchParams(query);
    if (next) params.set(field.name, next); else params.delete(field.name);
    link.href = cartURL(path, params) + '#product-' + field.name;
  }
});
