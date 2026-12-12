function enableLocationCopy() {
  const copyCode = document.querySelector('.copy-code[hidden]');
  if (!copyCode) return;
  copyCode.hidden = false;
  const code = copyCode.firstElementChild;
  const status = document.querySelector('.copy-status');
  let reset;
  copyCode.addEventListener('click', async () => {
    clearTimeout(reset);
    try {
      await navigator.clipboard.writeText(code.textContent);
      status.textContent = copyCode.dataset.copied;
      copyCode.classList.add('copied');
    } catch {
      const range = document.createRange();
      range.selectNodeContents(code);
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      status.textContent = copyCode.dataset.copyFallback;
    }
    reset = setTimeout(() => {
      status.textContent = '';
      copyCode.classList.remove('copied');
    }, 2400);
  });
  copyCode.addEventListener('animationend', () => copyCode.classList.remove('copied'));
}

enableLocationCopy();
document.addEventListener('htmx:after:swap', enableLocationCopy);

function setupStoreStatistics() {
  const control = document.querySelector('[data-store-statistics]');
  if (!control || control.dataset.ready) return;
  control.dataset.ready = 'true';
  const input = control.querySelector('input');
  input.checked = document.cookie.split('; ').includes('narita_statistik=yes');
  function updateFrame() {
    control.querySelector('iframe')?.remove();
    if (!input.checked) return;
    const frame = document.createElement('iframe');
    frame.hidden = true;
    frame.title = 'Statistik toko';
    frame.referrerPolicy = 'no-referrer';
    frame.src = '/statistik/toko';
    control.append(frame);
  }
  input.addEventListener('change', () => {
    document.cookie = 'narita_statistik=' + (input.checked ? 'yes' : 'no') + '; Path=/; Max-Age=15552000; SameSite=Lax; Secure';
    if (!input.checked) {
      for (const cookie of ['narita_ga_client', 'narita_ga_session']) {
        document.cookie = cookie + '=; Path=/; Max-Age=0; SameSite=Lax; Secure';
      }
    }
    updateFrame();
  });
  control.hidden = false;
  updateFrame();
}
setupStoreStatistics();
document.addEventListener('htmx:after:swap', () => {
  // HTMX updates the public URL and title after dispatching the swap event.
  queueMicrotask(setupStoreStatistics);
});

function setupMetaMeasurement() {
  const granted = () => document.cookie.split('; ').includes('narita_meta_consent=yes');
  const measurement = (parent, params) => {
    const frame = document.createElement('iframe');
    frame.hidden = true;
    frame.title = 'Statistik Meta';
    frame.src = '/statistik/meta?' + new URLSearchParams(params);
    parent.append(frame);
  };
  const checkout = document.querySelector('[data-meta-checkout]');
  if (checkout && granted() && !checkout.dataset.metaMeasured) {
    checkout.dataset.metaMeasured = 'true';
    measurement(checkout, { checkout: checkout.dataset.metaCheckout });
  }
  const control = document.querySelector('[data-meta-statistics]');
  if (!control || control.dataset.ready) return;
  control.dataset.ready = 'true';
  const input = control.querySelector('input');
  input.checked = granted();
  const page = location.pathname;
  const click = new URLSearchParams(location.search).get('fbclid');
  function measurePage() {
    control.querySelector('iframe')?.remove();
    if (input.checked) measurement(control, click ? {page, click} : {page});
  }
  input.addEventListener('change', () => {
    document.cookie = 'narita_meta_consent=' + (input.checked ? 'yes' : 'no') +
      '; Path=/; Max-Age=7776000; SameSite=Lax; Secure';
    if (!input.checked) {
      for (const cookie of ['narita_meta_fbp', 'narita_meta_fbc']) {
        document.cookie = cookie + '=; Path=/; Max-Age=0; SameSite=Lax; Secure';
      }
      document.querySelectorAll('iframe[title="Statistik Meta"]').forEach(frame => frame.remove());
    }
    measurePage();
  });
  control.hidden = false;
  measurePage();
}

setupMetaMeasurement();
document.addEventListener('htmx:after:swap', () => queueMicrotask(setupMetaMeasurement));

function setupStorePicker() {
  const form = document.querySelector('.warisan-order');
  if (!form || form.dataset.ready) return;
  form.dataset.ready = 'true';
  const inputs = Array.from(form.querySelectorAll('.choice input[type="number"]'));
  const currency = new Intl.NumberFormat('id-ID');
  const money = amount => 'Rp ' + currency.format(amount);
  const action = form.querySelector('[data-quick-action]');
  const method = form.elements.method;
  const payment = form.elements.payment_method;
  const address = form.querySelector('[data-address]');
  const shipNote = form.querySelector('[data-ship-note]');
  const checkoutKey = form.elements.key;
  const totalInput = form.elements.total;
  const totalOutput = form.querySelector('[data-order-total]');
  const shippingOutput = form.querySelector('[data-order-shipping]');
  const weightOutput = form.querySelector('[data-order-weight]');
  const subtotalOutput = form.querySelector('[data-order-subtotal]');
  const submitError = form.querySelector('[data-submit-error]');
  let submitting = false;
  let pickupBody;
  let lockedControls = [];

  const shortcut = form.closest('#narita-page').querySelector('[data-quick-buy]');
  const accountLink = document.querySelector('#site-menu a[href^="/masuk"]');
  const editReturn = accountLink && new URL(accountLink.href).searchParams.get('next');
  const shopLink = document.querySelector('#site-menu a[href="/pesan"]');
  const pickedLines = form.querySelector('[data-picked-lines]');
  function update() {
    const selected = [];
    let kg = 0;
    for (const input of inputs) {
      const amount = Math.max(0, input.valueAsNumber || 0);
      kg += amount;
      const card = input.closest('.choice');
      if (amount > 0) selected.push(card.querySelector('strong').textContent.trim() + ' × ' + amount + ' kg');
      card.classList.toggle('picked', amount > 0);
      input.previousElementSibling.disabled = amount === 0;
      input.nextElementSibling.disabled = amount >= Number(input.max);
      const stock = card.querySelector('[data-stock-label]');
      if (stock.dataset.available !== undefined) {
        const available = Number(stock.dataset.available);
        const short = amount > available;
        stock.classList.toggle('quick-stock-warning', short);
        stock.textContent = short ? 'Tersedia ' + available + ' kg' : 'Stok online ' + available + ' kg';
      }
    }
    // Only quantities travel in navigation URLs. Contact details stay in the form.
    const quantities = new URLSearchParams();
    for (const input of inputs) {
      const amount = input.valueAsNumber;
      if (Number.isInteger(amount) && amount > 0 && amount <= Number(input.max)) {
        quantities.set(input.name, String(amount));
      }
    }
    if (shopLink) shopLink.href = quantities.size ? '/pesan?' + quantities : '/pesan';
    if (accountLink && !editReturn?.startsWith('/pesan/cepat/')) {
      const anchor = document.querySelector('#blog:target, #blog .blog-article:target');
      const next = quantities.size ? '/?lanjut=1&' + quantities + '#quick-order' : anchor && '/#' + anchor.id;
      accountLink.href = next ? '/masuk?' + new URLSearchParams({ next }) : '/masuk';
    }
    pickedLines.hidden = !selected.length;
    pickedLines.textContent = selected.join(' · ');
    inputs[0].setCustomValidity(kg > 0 ? '' : 'Pilih minimal 1 kg untuk memesan.');
    const shipping = method.value !== 'pickup';
    if (payment instanceof HTMLSelectElement) {
      payment.options[0].disabled = shipping;
      if (shipping) payment.value = 'online';
    }
    if (address) {
      const wording = address.querySelector('[data-address-label]');
      const field = address.querySelector('textarea');
      address.hidden = !['batam', 'karimun'].includes(method.value);
      field.disabled = address.hidden;
      field.required = !address.hidden;
      wording.textContent = method.value === 'karimun' ? 'Nama pelabuhan tujuan' : 'Alamat pengiriman di Batam';
      address.querySelector('small').hidden = true;
    }
    const validBlock = !shipping || (kg > 0 && kg % 20 === 0);
    if (shipNote) {
      shipNote.hidden = !shipping;
      shipNote.textContent = method.value === 'karimun'
        ? 'Khusus pelabuhan Karimun di luar Moro dan Tanjung Batu. Pilih kelipatan 20 kg.'
        : 'Pengiriman memerlukan kelipatan 20 kg dan pembayaran online.';
      method.setCustomValidity(validBlock ? '' : 'Untuk pengiriman, pilih total 20 kg, 40 kg, dan seterusnya.');
    }
    const rate = Number(method.selectedOptions?.[0]?.dataset.rate || 0);
    const fee = shipping && validBlock ? kg / 20 * rate : 0;
    const subtotal = kg * Number(form.dataset.price);
    const total = subtotal + fee;
    if (shortcut) {
      shortcut.firstElementChild.textContent = kg ? 'Lanjutkan pesanan' : 'Pesan 1 kg Bulat';
      shortcut.lastElementChild.textContent = money(kg ? subtotal : Number(form.dataset.price));
    }
    weightOutput.textContent = kg + ' kg';
    subtotalOutput.textContent = money(subtotal);
    shippingOutput.textContent = validBlock ? money(fee) : 'Perlu kelipatan 20 kg';
    totalOutput.textContent = validBlock ? money(total) : '—';
    totalInput.value = String(total);
    totalInput.disabled = !checkoutKey.value;
    action.value = checkoutKey.value ? 'place' : 'order';
    action.textContent = checkoutKey.value ? (payment.value === 'online' ? 'Bayar online' : 'Buat pesanan') : 'Tinjau pesanan';
    form.dataset.inlinePickup = String(Boolean(checkoutKey.value) && payment.value === 'at_pickup');
    if (checkoutKey.value && payment.value === 'online') action.formTarget = '_top';
    else action.removeAttribute('formtarget');
  }

  async function prepareOrder() {
    try {
      const response = await fetch('/pesan/cepat/start', { headers: { Accept: 'application/json' } });
      if (!response.ok || !form.isConnected) return;
      const {key, contact_phone: contact, stock} = await response.json();
      if (typeof key === 'string') checkoutKey.value = key;
      if (!form.elements.contact_phone.value && typeof contact === 'string') form.elements.contact_phone.value = contact;
      for (const input of inputs) {
        const available = stock?.[input.name];
        if (Number.isSafeInteger(available) && available >= 0) {
          input.closest('.choice').querySelector('[data-stock-label]').dataset.available = String(available);
        }
      }
      update();
    } catch {
      // The native form retains its review action when preparation is unavailable.
    }
  }

  form.addEventListener('submit', async event => {
    if (submitting || form.dataset.orderReceived) {
      event.preventDefault();
      return;
    }
    if (event.defaultPrevented || event.submitter !== action || form.dataset.inlinePickup !== 'true') return;

    event.preventDefault();
    if (!pickupBody) {
      pickupBody = new URLSearchParams(new FormData(form, action));
      lockedControls = Array.from(form.querySelectorAll('input:enabled, button:enabled, select:enabled, textarea:enabled'))
        .filter(control => control !== action);
      for (const control of lockedControls) control.disabled = true;
    }
    submitting = true;
    action.disabled = true;
    submitError.hidden = true;
    form.setAttribute('aria-busy', 'true');
    const uncertain = 'Status pesanan belum dapat dipastikan. Pilih Buat pesanan lagi untuk memeriksa.';
    function explain(message) {
      submitError.textContent = message;
      submitError.hidden = false;
      submitError.focus();
    }

    try {
      const response = await fetch(form.action, {
        method: 'POST',
        headers: { Accept: 'text/html; profile="narita-pickup-receipt"' },
        body: pickupBody,
        redirect: 'error',
        signal: window.AbortSignal?.timeout?.(15000)
      });
      const result = new DOMParser().parseFromString(await response.text(), 'text/html');
      const receipt = result.querySelector('.quick-receipt');
      if (response.ok && receipt) {
        for (const input of inputs) {
          input.closest('.kg').hidden = true;
          input.disabled = true;
        }
        form.dataset.orderReceived = 'true';
        shortcut?.remove();
        if (shopLink) shopLink.href = '/pesan';
        const order = receipt.querySelector('a[href^="/orders/"]');
        if (accountLink && order) accountLink.href = '/masuk?' + new URLSearchParams({ next: order.pathname });
        form.closest('#narita-page')?.setAttribute('data-private-navigation', '');
        form.querySelector('#quick-order').replaceWith(receipt);
        setupMetaMeasurement();
        form.querySelectorAll('input[type="hidden"]').forEach(input => input.remove());
        const previousError = form.parentElement.querySelector('#quick-order-error');
        if (previousError) previousError.hidden = true;
        receipt.querySelector('h3').focus({preventScroll: true});
        receipt.scrollIntoView({block: 'start'});
        return;
      }

      const rejected = result.querySelector('#quick-order-error');
      if (response.status >= 400 && response.status < 500 && rejected) {
        pickupBody = undefined;
        for (const control of lockedControls) control.disabled = false;
        if (response.status === 409) {
          checkoutKey.value = '';
          update();
          await prepareOrder();
        }
        explain(rejected.textContent);
      } else {
        explain(uncertain);
      }
    } catch {
      // Keep the key so an ambiguous request can recover the original receipt.
      explain(uncertain);
    } finally {
      submitting = false;
      action.disabled = false;
      form.removeAttribute('aria-busy');
    }
  });

  for (const button of form.querySelectorAll('[data-by]')) {
    button.hidden = false;
    button.addEventListener('click', () => {
      const input = button.parentElement.querySelector('input');
      if (button.dataset.by === '1') input.stepUp(); else input.stepDown();
      update();
    });
  }
  shortcut?.addEventListener('click', event => {
    if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey || form.dataset.orderReceived) return;
    const input = inputs.find(field => field.name === shortcut.dataset.quickBuy);
    if (!input) return;
    event.preventDefault();
    if (submitting || pickupBody) return;
    if (!input.disabled && !inputs.some(field => field.valueAsNumber > 0)) input.value = '1';
    update();
    const panel = form.querySelector('#quick-order');
    panel.scrollIntoView({block: 'start'});
    (form.elements.guest_name || form.elements.contact_phone).focus({preventScroll: true});
  });
  form.addEventListener('input', update);
  form.addEventListener('change', update);
  update();

  // Ask for fresh stock and a request key when the picker approaches the viewport.
  if ('IntersectionObserver' in window) {
    let prepared = false;
    const start = () => {
      if (prepared) return;
      prepared = true;
      observer.disconnect();
      prepareOrder();
    };
    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) start();
    }, { rootMargin: '240px' });
    observer.observe(form);
    form.addEventListener('focusin', start, { once: true });
  } else {
    prepareOrder();
  }
}
setupStorePicker();
document.addEventListener('htmx:after:swap', setupStorePicker);
