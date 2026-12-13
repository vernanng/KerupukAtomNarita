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
  const purchase = document.querySelector('[data-google-purchase]');
  if (purchase && document.cookie.split('; ').includes('narita_statistik=yes') && !purchase.dataset.googleMeasured) {
    purchase.dataset.googleMeasured = 'true';
    const frame = document.createElement('iframe');
    frame.hidden = true;
    frame.title = 'Statistik toko';
    frame.referrerPolicy = 'no-referrer';
    frame.src = '/statistik/toko';
    purchase.append(frame);
  }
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
  const pending = () => document.cookie.split('; ').map(cookie => cookie.split('=')[0])
    .filter(name => name.startsWith('narita_meta_pending_'));
  if (granted() && pending().length) measurement(document.body, { pending: 1 });
  const purchase = document.querySelector('[data-meta-purchase]');
  if (purchase && granted() && !purchase.dataset.metaMeasured) {
    purchase.dataset.metaMeasured = 'true';
    measurement(purchase, { purchase: purchase.dataset.metaPurchase });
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
    // Give concurrent page and checkout requests the same first browser ID.
    if (input.checked && !document.cookie.split('; ').some(c => c.startsWith('narita_meta_fbp='))) {
      const random = crypto.getRandomValues(new Uint32Array(1))[0];
      document.cookie = 'narita_meta_fbp=fb.1.' + Date.now() + '.' + random +
        '; Path=/; Max-Age=7776000; SameSite=Lax; Secure';
    }
    document.cookie = 'narita_meta_consent=' + (input.checked ? 'yes' : 'no') +
      '; Path=/; Max-Age=7776000; SameSite=Lax; Secure';
    if (!input.checked) {
      const fbp = document.cookie.split('; ').find(cookie => cookie.startsWith('narita_meta_fbp='));
      for (const cookie of ['narita_meta_fbp', 'narita_meta_fbc', ...pending()]) {
        document.cookie = cookie + '=; Path=/; Max-Age=0; SameSite=Lax; Secure';
      }
      document.querySelectorAll('iframe[title="Statistik Meta"]').forEach(frame => frame.remove());
      navigator.sendBeacon('/statistik/meta/revoke', new URLSearchParams({fbp: fbp?.split('=')[1] || ''}));
    }
    measurePage();
  });
  control.hidden = false;
  measurePage();
}

setupMetaMeasurement();
document.addEventListener('htmx:after:swap', () => queueMicrotask(setupMetaMeasurement));

function setupPackSwipe(stage, step) {
  let drag;
  stage.classList.add('is-swipeable');

  function settle() {
    document.removeEventListener('pointerdown', settle, true);
    const {pack} = drag;
    drag = undefined;
    pack.classList.remove('is-dragging');
    pack.style.removeProperty('translate');
  }

  stage.addEventListener('pointerdown', event => {
    if (event.pointerType !== 'touch' || !event.isPrimary) return;
    const pack = event.target.closest('[data-pack]');
    if (!pack) return;
    // A second finger may land outside the package when starting a pinch.
    document.addEventListener('pointerdown', settle, true);
    drag = {id: event.pointerId, x: event.clientX, y: event.clientY, time: event.timeStamp, pack};
  });

  stage.addEventListener('pointermove', event => {
    if (event.pointerId !== drag?.id) return;
    const x = event.clientX - drag.x;
    const y = event.clientY - drag.y;
    if (drag.offset === undefined) {
      if (Math.max(Math.abs(x), Math.abs(y)) < 8) return;
      if (Math.abs(y) >= Math.abs(x)) {
        settle();
        return;
      }
      drag.offset = parseFloat(getComputedStyle(drag.pack).translate) || 0;
      drag.pack.classList.add('is-dragging');
      stage.setPointerCapture(event.pointerId);
    }
    drag.pack.style.translate = (drag.offset + x) + 'px';
  });

  stage.addEventListener('pointerup', event => {
    if (event.pointerId !== drag?.id) return;
    const distance = event.clientX - drag.x;
    const elapsed = event.timeStamp - drag.time;
    const swipe = drag.offset !== undefined &&
      (Math.abs(distance) >= 48 || (Math.abs(distance) >= 24 && Math.abs(distance) > elapsed * 0.45));
    settle();
    if (swipe) step(distance < 0 ? 1 : -1);
  });

  for (const type of ['pointercancel', 'lostpointercapture']) {
    stage.addEventListener(type, event => {
      if (event.pointerId === drag?.id) settle();
    });
  }
}

function setupStorePicker() {
  const form = document.querySelector('.warisan-order');
  if (!form || form.dataset.ready) return;
  form.dataset.ready = 'true';
  if (location.pathname === '/' && new URLSearchParams(location.search).get('belanja') === 'baru') {
    history.replaceState(history.state, '', '/' + location.hash);
  }
  const inputs = Array.from(form.querySelectorAll('.choice input[type="number"]'));
  const currency = new Intl.NumberFormat('id-ID');
  const money = amount => 'Rp ' + currency.format(amount);
  const action = form.querySelector('[data-quick-action]');
  const method = form.elements.method;
  const kantorPosWraps = Array.from(form.querySelectorAll('[data-kantor-pos-field]'));
  const provinceSelect = form.elements.province;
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
  const unlockButton = document.createElement('button');
  unlockButton.type = 'button';
  unlockButton.className = 'quick-unlock-edit';
  unlockButton.textContent = 'Ubah pesanan';
  unlockButton.hidden = true;
  submitError.after(unlockButton);
  let submitting = false;
  let pickupBody;
  let lockedControls = [];

  const shortcut = form.closest('#narita-page').querySelector('[data-quick-buy]');
  const gallery = form.closest('#narita-page').querySelector('.pack-picker');
  const jump = form.querySelector('.order-jump');
  let featured = 0;
  let browsed = false;
  const showPack = index => {
    const packs = gallery.parentElement.querySelectorAll('[data-pack]');
    featured = (index + inputs.length) % inputs.length;
    for (const pack of packs) pack.hidden = pack.dataset.pack !== inputs[featured].name;
    gallery.querySelector('span').textContent = inputs[featured].closest('.choice').querySelector('strong').textContent;
  };
  if (gallery && shortcut) {
    gallery.hidden = false;
    showPack(0);
    const step = direction => {
      if (form.dataset.orderReceived || submitting || pickupBody) return;
      browsed = true;
      showPack(featured + direction);
      update();
    };
    gallery.addEventListener('click', event => {
      if (event.target.matches('button')) step(event.target === gallery.firstElementChild ? -1 : 1);
    });
    setupPackSwipe(gallery.parentElement, step);
  }
  const isGrosir = form.dataset.grosir === 'true';
  const atPickupOption = payment?.tagName === 'SELECT' ? payment.querySelector('option[value="at_pickup"]') : null;
  let pickupPayment = method.value === 'pickup' && payment?.value === 'online' ? 'online' : 'at_pickup';
  const accountLink = document.querySelector('#brand-navigation a[href^="/masuk"]');
  const editReturn = accountLink && new URL(accountLink.href).searchParams.get('next');
  const shopLink = document.querySelector('#brand-navigation a[href="/pesan"]');
  const grosirLink = document.querySelector('#brand-navigation a[href="/grosir"]');
  const pickedLines = form.querySelector('[data-picked-lines]');
  const addressDrafts = new Map();
  // Keep lookup text separate from the required street, including after validation errors.
  const area = document.createElement('small');
  const locality = form.elements.locality;
  if (provinceSelect && address) {
    const street = form.elements.address;
    address.prepend(area);
    if (method.value === 'kantor_pos' && locality.hasAttribute('data-lookup')) {
      const saved = street.value.match(/\n(Desa\/Kel\. .+, Kec\. .+)$/);
      if (saved && street.value.slice(0, saved.index).trim().length >= 5) {
        locality.value = saved[1];
        street.value = street.value.slice(0, saved.index);
      }
    }
    form.addEventListener('postal-selection', event => {
      const place = event.detail;
      locality.value = 'Desa/Kel. ' + place.Village + ', Kec. ' + place.District;
      update();
    });
    form.addEventListener('input', event => {
      if (event.target.matches('#shipping-province, #shipping-city, #shipping-postal-code')) {
        locality.value = '';
      }
    });
  }
  let lastAddressMethod = ['batam', 'karimun', 'kantor_pos'].includes(method.value) ? method.value : '';
  function update() {
    const selected = [];
    let kg = 0;
    for (const input of inputs) {
      const amount = Math.max(0, input.valueAsNumber || 0);
      kg += amount;
      const card = input.closest('.choice');
      const name = card.querySelector('strong').textContent.trim();
      if (amount > 0) selected.push(name + ' × ' + amount + ' kg');
      card.classList.toggle('picked', amount > 0);
      const stock = card.querySelector('[data-stock-label]');
      let stockMessage = '';
      if (stock.dataset.available !== undefined) {
        const available = Number(stock.dataset.available);
        input.max = String(available);
        const short = amount > available;
        stock.classList.toggle('quick-stock-warning', short);
        if (available === 0) {
          stock.textContent = 'Stok online habis';
        } else {
          stock.textContent = short ? 'Tersedia ' + available + ' kg' : 'Stok online ' + available + ' kg';
        }
        if (short) {
          stockMessage = available === 0
            ? 'Stok ' + name + ' sedang habis.'
            : 'Stok ' + name + ' tersedia ' + available + ' kg.';
        }
      }
      input.setCustomValidity(stockMessage);
      input.previousElementSibling.disabled = amount === 0;
      input.nextElementSibling.disabled = amount >= Number(input.max);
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
    if (grosirLink) grosirLink.href = quantities.size ? '/grosir?' + quantities : '/grosir';
    if (accountLink && !editReturn?.startsWith('/pesan/cepat/')) {
      const next = isGrosir ? '/grosir' + (quantities.size ? '?' + quantities : '')
        : quantities.size ? '/?lanjut=1&' + quantities + '#quick-order' : '';
      accountLink.href = next ? '/masuk?' + new URLSearchParams({ next }) : '/masuk';
    }
    pickedLines.hidden = !selected.length;
    pickedLines.textContent = selected.join(' · ');
    if (kg === 0) {
      inputs[0].setCustomValidity('Pilih minimal 1 kg untuk memesan.');
    }
    const shipping = method.value !== 'pickup';
    const isKantorPos = method.value === 'kantor_pos';
    if (locality) {
      locality.disabled = !isKantorPos;
      area.textContent = locality.value;
    }
    const search = form.querySelector('.postal-search');
    if (search) search.hidden = !isKantorPos;
    for (const wrap of kantorPosWraps) {
      wrap.hidden = !isKantorPos;
      for (const control of wrap.querySelectorAll('select, input')) {
        control.disabled = !isKantorPos;
        control.required = isKantorPos;
        if (control.name === 'postal_code') {
          if (isKantorPos) control.pattern = '[1-9][0-9]{4}';
          else control.removeAttribute('pattern');
        }
        if (!isKantorPos) control.setCustomValidity('');
      }
    }
    if (address) {
      const wording = address.querySelector('[data-address-label]');
      const field = address.querySelector('textarea');
      const needsAddress = ['batam', 'karimun', 'kantor_pos'].includes(method.value);
      if (needsAddress) {
        if (lastAddressMethod && lastAddressMethod !== method.value) {
          addressDrafts.set(lastAddressMethod, field.value);
          field.value = addressDrafts.get(method.value) || '';
        }
        lastAddressMethod = method.value;
      }
      address.hidden = !needsAddress;
      field.disabled = !needsAddress;
      field.required = needsAddress;
      if (!needsAddress) field.setCustomValidity('');
      if (method.value === 'karimun') {
        wording.textContent = 'Nama pelabuhan tujuan';
      } else if (isKantorPos) {
        wording.textContent = area.textContent ? 'Alamat jalan, nomor rumah, RT/RW' : 'Alamat jalan, nomor rumah, RT/RW, kelurahan/kecamatan';
      } else {
        wording.textContent = 'Alamat pengiriman di Batam';
      }
      address.querySelector('small:last-child').hidden = true;
      area.hidden = !isKantorPos || !area.textContent;
    }
    let validShipping = true;
    let fee = 0;
    const subtotal = kg * Number(form.dataset.price);
    if (isKantorPos) {
      const selectedProvince = provinceSelect?.selectedOptions?.[0];
      const perKgRate = Number(selectedProvince?.dataset.rate || 0);
      const etaDays = selectedProvince?.dataset.eta || '';
      const validWeight = kg >= 1 && kg <= 50;
      const hasProvince = Boolean(provinceSelect?.value) && perKgRate > 0;
      validShipping = validWeight && hasProvince;
      if (shipNote) {
        shipNote.hidden = false;
        if (!validWeight && kg > 50) {
          shipNote.textContent = 'Pengiriman Kantor Pos (Pos Reguler) tersedia untuk berat 1–50 kg.';
        } else if (hasProvince) {
          shipNote.textContent = 'Pos Reguler dari Kantor Pos Moro (29663) · ' + money(perKgRate) + '/kg · estimasi ' + etaDays + ' hari · pembayaran online.';
        } else {
          shipNote.textContent = 'Pos Reguler dari Kantor Pos Moro (29663) · 1–50 kg ke seluruh Indonesia · pilih provinsi untuk melihat ongkir.';
        }
      }
      method.setCustomValidity(kg > 50 ? 'Pengiriman Kantor Pos (Pos Reguler) tersedia untuk berat 1–50 kg.' : '');
      provinceSelect?.setCustomValidity(hasProvince ? '' : 'Pilih provinsi tujuan untuk pengiriman Kantor Pos.');
      fee = validShipping ? kg * perKgRate : 0;
    } else {
      const validBlock = !shipping || (kg > 0 && kg % 20 === 0);
      validShipping = validBlock;
      method.setCustomValidity(validBlock ? '' : 'Untuk pengiriman, pilih total 20 kg, 40 kg, dan seterusnya.');
      if (shipNote) {
        shipNote.hidden = false;
        if (!shipping) {
          shipNote.textContent = 'Ambil di toko Narita, Moro · gratis. Untuk pengiriman Batam/Karimun (kelipatan 20 kg), pilih Kirim via Grosir.';
        } else {
          shipNote.textContent = method.value === 'karimun'
            ? 'Khusus pelabuhan Karimun di luar Moro dan Tanjung Batu. Pilih kelipatan 20 kg.'
            : 'Pengiriman memerlukan kelipatan 20 kg dan pembayaran online.';
        }
      }
      const rate = Number(method.selectedOptions?.[0]?.dataset.rate || 0);
      fee = shipping && validBlock ? kg / 20 * rate : 0;
    }
    if (atPickupOption) {
      if (shipping) {
        atPickupOption.disabled = true;
        payment.value = 'online';
      } else if (atPickupOption.disabled) {
        atPickupOption.disabled = false;
        payment.value = pickupPayment;
      }
    }
    const total = subtotal + fee;
    if (shortcut) {
      if (kg > 0) {
        const pickedInput = inputs.find(field => field.valueAsNumber > 0) || inputs[0];
        shortcut.dataset.quickBuy = pickedInput.name;
        shortcut.setAttribute('href', '#quick-order');
        shortcut.firstElementChild.textContent = 'Lanjutkan pesanan';
        shortcut.lastElementChild.hidden = false;
        shortcut.lastElementChild.textContent = validShipping ? money(total) : 'Cek ongkir';
      } else {
        const variant = inputs[featured];
        const available = Number(variant.max) > 0;
        const name = variant.closest('.choice').querySelector('strong').textContent.trim();
        shortcut.dataset.quickBuy = available ? variant.name : '';
        shortcut.setAttribute('href', available ? '/?' + variant.name + '=1#quick-order' : '#produk');
        shortcut.firstElementChild.textContent = available ? 'Pesan 1 kg ' + name : 'Lihat varian tersedia';
        shortcut.lastElementChild.hidden = !available;
        const rate = isKantorPos ? Number(provinceSelect.selectedOptions[0]?.dataset.rate) : 0;
        shortcut.lastElementChild.textContent = isKantorPos && !rate ? 'Cek ongkir' : money(Number(form.dataset.price) + rate);
      }
    }
    jump.hidden = !kg;
    jump.firstElementChild.textContent = kg + ' kg · ' + (validShipping ? money(total) : 'Cek ongkir');
    weightOutput.textContent = kg + ' kg';
    subtotalOutput.textContent = money(subtotal);
    if (isKantorPos) {
      if (kg > 50) {
        shippingOutput.textContent = 'Maksimal 50 kg';
      } else if (!provinceSelect?.value) {
        shippingOutput.textContent = 'Pilih provinsi';
      } else {
        shippingOutput.textContent = money(fee);
      }
      totalOutput.textContent = validShipping ? money(total) : '—';
    } else {
      shippingOutput.textContent = validShipping ? money(fee) : 'Perlu kelipatan 20 kg';
      totalOutput.textContent = validShipping ? money(total) : '—';
    }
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
      const { res: response, text } = await window.naritaRequest('/pesan/cepat/start', { headers: { Accept: 'application/json' } });
      if (!response.ok || !form.isConnected) return;
      const {key, contact_phone: contact, guest_name: recipientName, stock} = JSON.parse(text);
      if (typeof key === 'string') checkoutKey.value = key;
      if (!form.elements.contact_phone.value && typeof contact === 'string') form.elements.contact_phone.value = contact;
      if (form.elements.guest_name && !form.elements.guest_name.value && typeof recipientName === 'string') {
        form.elements.guest_name.value = recipientName;
      }
      for (const input of inputs) {
        const available = stock?.[input.name];
        if (Number.isSafeInteger(available) && available >= 0) {
          input.closest('.choice').querySelector('[data-stock-label]').dataset.available = String(available);
        }
      }
      if (gallery && shortcut && !browsed && stock?.[inputs[0].name] === 0) {
        const firstAvailable = inputs.findIndex(input => stock[input.name] > 0);
        if (firstAvailable > 0) showPack(firstAvailable);
      }
      update();
    } catch {
      // The native form retains its review action when preparation is unavailable.
    }
  }

  unlockButton.addEventListener('click', async () => {
    if (submitting) return;
    pickupBody = undefined;
    for (const control of lockedControls) control.disabled = false;
    lockedControls = [];
    unlockButton.hidden = true;
    submitError.hidden = true;
    checkoutKey.value = '';
    update();
    const recipient = form.elements.guest_name;
    (recipient && !recipient.disabled ? recipient : form.elements.contact_phone).focus();
    await prepareOrder();
  });

  form.addEventListener('submit', async event => {
    if (submitting || form.dataset.orderReceived) {
      event.preventDefault();
      return;
    }
    if (event.defaultPrevented || event.submitter?.formTarget || !window.htmx) return;
    if (event.submitter !== action || form.dataset.inlinePickup !== 'true') {
      event.preventDefault();
      window.htmx.ajax('POST', form.action, { source: form, event, push: 'true' });
      return;
    }

    event.preventDefault();
    const previousError = form.parentElement.querySelector('#quick-order-error');
    if (previousError) previousError.hidden = true;
    if (!pickupBody) {
      pickupBody = new URLSearchParams(new FormData(form, action));
      lockedControls = Array.from(form.querySelectorAll('input:enabled, button:enabled, select:enabled, textarea:enabled'))
        .filter(control => control !== action && control !== unlockButton);
      for (const control of lockedControls) control.disabled = true;
    }
    submitting = true;
    action.disabled = true;
    unlockButton.hidden = true;
    submitError.hidden = true;
    form.setAttribute('aria-busy', 'true');
    const uncertain = 'Status pesanan belum dapat dipastikan. Pilih Buat pesanan lagi untuk memeriksa, atau Ubah pesanan untuk memulai ulang.';
    function explain(message, focusTarget) {
      submitError.textContent = message;
      submitError.hidden = false;
      if (focusTarget && !focusTarget.disabled) {
        focusTarget.focus();
      } else {
        submitError.focus();
      }
    }

    try {
      const { res: response, text } = await window.naritaRequest(form.action, {
        headers: { Accept: 'text/html; profile="narita-pickup-receipt"' },
        body: pickupBody,
        redirect: 'error',
        timeout: 15000
      });
      const result = new DOMParser().parseFromString(text, 'text/html');
      const receipt = result.querySelector('.quick-receipt');
      if (response.ok && receipt) {
        for (const input of inputs) {
          const ordered = Math.max(0, Number(pickupBody?.get(input.name) || 0));
          const card = input.closest('.choice');
          card.classList.remove('picked');
          const stock = card.querySelector('[data-stock-label]');
          if (stock?.dataset.available !== undefined && ordered > 0) {
            const remaining = Math.max(0, Number(stock.dataset.available) - ordered);
            stock.dataset.available = String(remaining);
            stock.classList.remove('quick-stock-warning');
            stock.textContent = remaining === 0 ? 'Stok online habis' : 'Stok online ' + remaining + ' kg';
          }
          input.closest('.kg').hidden = true;
          input.disabled = true;
        }
        form.dataset.orderReceived = 'true';
        shortcut?.remove();
        gallery?.remove();
        jump.remove();
        if (shopLink) shopLink.href = '/pesan';
        if (grosirLink) grosirLink.href = '/grosir';
        const order = receipt.querySelector('a[href^="/orders/"]');
        if (accountLink && order) accountLink.href = '/masuk?' + new URLSearchParams({ next: order.pathname });
        form.closest('#narita-page')?.setAttribute('data-private-navigation', '');
        form.querySelector('#quick-order').replaceWith(receipt);
        window.htmx.process(receipt);
        setupMetaMeasurement();
        form.querySelectorAll('input[type="hidden"]').forEach(input => input.remove());
        receipt.querySelector('h3').focus({preventScroll: true});
        receipt.scrollIntoView({block: 'start'});
        return;
      }

      const rejected = result.querySelector('#quick-order-error');
      if (response.status >= 400 && response.status < 500 && rejected) {
        pickupBody = undefined;
        for (const control of lockedControls) control.disabled = false;
        lockedControls = [];
        form.querySelectorAll('[aria-invalid="true"]').forEach(el => el.removeAttribute('aria-invalid'));
        if (response.status === 409) {
          checkoutKey.value = '';
          update();
          await prepareOrder();
        } else {
          update();
        }
        const invalidInResult = result.querySelector('[aria-invalid="true"]');
        let focusTarget;
        if (invalidInResult?.id) {
          focusTarget = form.querySelector('#' + CSS.escape(invalidInResult.id));
          focusTarget?.setAttribute('aria-invalid', 'true');
        }
        explain(rejected.textContent, focusTarget);
      } else {
        unlockButton.hidden = false;
        explain(uncertain);
      }
    } catch {
      // Keep the key so an ambiguous request can recover the original receipt.
      unlockButton.hidden = false;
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
      const before = input.value;
      if (button.dataset.by === '1') input.stepUp(); else input.stepDown();
      if (input.value !== before) {
        input.dispatchEvent(new Event('change', {bubbles: true}));
      } else {
        update();
      }
    });
  }
  shortcut?.addEventListener('click', event => {
    if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey || form.dataset.orderReceived) return;
    if (shortcut.getAttribute('href') === '#produk') return;
    const input = inputs.find(field => field.name === shortcut.dataset.quickBuy);
    if (!input) return;
    event.preventDefault();
    if (submitting || pickupBody) return;
    if (!input.disabled && Number(input.max) >= 1 && !inputs.some(field => field.valueAsNumber > 0)) {
      input.value = '1';
      input.dispatchEvent(new Event('change', {bubbles: true}));
    } else {
      update();
    }
    const panel = form.querySelector('#quick-order');
    panel.scrollIntoView({block: 'start'});
    const recipient = form.elements.guest_name;
    (recipient && !recipient.disabled ? recipient : form.elements.contact_phone).focus({preventScroll: true});
  });
  payment?.addEventListener('change', () => {
    if (method.value === 'pickup') pickupPayment = payment.value;
  });
  form.addEventListener('input', event => {
    if (event.target.getAttribute?.('aria-invalid') === 'true') event.target.removeAttribute('aria-invalid');
    update();
  });
  form.addEventListener('change', event => {
    if (event.target.getAttribute?.('aria-invalid') === 'true') event.target.removeAttribute('aria-invalid');
    update();
  });
  update();
  prepareOrder();
}
setupStorePicker();
document.addEventListener('htmx:after:swap', setupStorePicker);
