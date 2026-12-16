// A native lazy iframe stays at about:blank and breaks WebMCP discovery in Codex Browser.
let mapObserver;
function setupLocation() {
  mapObserver?.disconnect();
  const map = document.querySelector('.map-slot template');
  if (map) {
    const show = () => map.replaceWith(map.content);
    if ('IntersectionObserver' in window) {
      mapObserver = new IntersectionObserver(([entry], observer) => {
        if (!entry.isIntersecting) return;
        observer.disconnect();
        show();
      }, {rootMargin: '400px'});
      mapObserver.observe(map.parentElement);
    } else {
      show();
    }
  }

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

// HTMX parses noscript contents as live nodes. Keep the fallback out of the swap.
document.addEventListener('htmx:before:swap', ({detail: {tasks}}) => {
  for (const {fragment} of tasks) fragment.querySelector('.map-slot noscript')?.remove();
});
setupLocation();
document.addEventListener('htmx:after:swap', setupLocation);

// Keep the automatic default distinct from an explicit choice on Privasi.
function measurementEnabled(name, age, host, input, onChange) {
  const read = () => document.cookie.split('; ').find(c => c.startsWith(name + '='))?.slice(name.length + 1);
  const write = value => {
    document.cookie = name + '=' + value + '; Path=/; Max-Age=' + age + '; SameSite=Lax; Secure';
  };
  const enabled = () => ['auto', 'yes'].includes(read());
  if ((host || input) && read() === undefined) write('auto');
  if (input && !input.dataset.ready) {
    input.dataset.ready = 'true';
    input.checked = enabled();
    input.closest('p').hidden = false;
    input.addEventListener('change', () => {
      write(input.checked ? 'yes' : 'no');
      input.checked = enabled();
      onChange(input.checked);
    });
  }
  return enabled();
}

function setupStoreStatistics() {
  const host = document.querySelector('[data-store-statistics]');
  const input = document.querySelector('[data-google-preference]');
  const enabled = measurementEnabled('narita_statistik', 15552000, host, input, active => {
    if (active) {
      setupStoreStatistics();
      return;
    }
    for (const cookie of ['narita_ga_client', 'narita_ga_session']) {
      document.cookie = cookie + '=; Path=/; Max-Age=0; SameSite=Lax; Secure';
    }
    document.querySelectorAll('iframe[title="Statistik toko"]').forEach(frame => frame.remove());
    if (host) delete host.dataset.googleMeasured;
  });
  const parent = host || document.querySelector('[data-google-purchase]');
  if (!enabled || !parent || parent.dataset.googleMeasured) return;
  parent.dataset.googleMeasured = 'true';
  const frame = document.createElement('iframe');
  frame.hidden = true;
  frame.title = 'Statistik toko';
  frame.referrerPolicy = 'no-referrer';
  frame.src = '/statistik/toko';
  parent.append(frame);
}

function setupMetaMeasurement() {
  const host = document.querySelector('[data-meta-statistics]');
  const input = document.querySelector('[data-meta-preference]');
  const pending = () => document.cookie.split('; ').map(cookie => cookie.split('=')[0])
    .filter(name => name.startsWith('narita_meta_pending_'));
  const enabled = measurementEnabled('narita_meta_consent', 7776000, host, input, active => {
    if (active) {
      setupMetaMeasurement();
      return;
    }
    const fbp = document.cookie.split('; ').find(cookie => cookie.startsWith('narita_meta_fbp='));
    for (const cookie of ['narita_meta_fbp', 'narita_meta_fbc', ...pending()]) {
      document.cookie = cookie + '=; Path=/; Max-Age=0; SameSite=Lax; Secure';
    }
    document.querySelectorAll('iframe[title="Statistik Meta"]').forEach(frame => frame.remove());
    if (host) delete host.dataset.ready;
    navigator.sendBeacon('/statistik/meta/revoke', new URLSearchParams({fbp: fbp?.split('=')[1] || ''}));
  });
  if (!enabled) return;
  // Give concurrent page and checkout requests the same first browser ID.
  if (host && !document.cookie.split('; ').some(c => c.startsWith('narita_meta_fbp='))) {
    const random = crypto.getRandomValues(new Uint32Array(1))[0];
    document.cookie = 'narita_meta_fbp=fb.1.' + Date.now() + '.' + random +
      '; Path=/; Max-Age=7776000; SameSite=Lax; Secure';
  }
  const measurement = (parent, params) => {
    const frame = document.createElement('iframe');
    frame.hidden = true;
    frame.title = 'Statistik Meta';
    frame.src = '/statistik/meta?' + new URLSearchParams(params);
    parent.append(frame);
  };
  if (pending().length) measurement(document.body, { pending: 1 });
  const purchase = document.querySelector('[data-meta-purchase]');
  if (purchase && !purchase.dataset.metaMeasured) {
    purchase.dataset.metaMeasured = 'true';
    measurement(purchase, { purchase: purchase.dataset.metaPurchase });
  }
  if (!host || host.dataset.ready) return;
  host.dataset.ready = 'true';
  const page = location.pathname;
  const click = new URLSearchParams(location.search).get('fbclid');
  measurement(host, click ? {page, click} : {page});
}

function setupMeasurement() {
  setupStoreStatistics();
  setupMetaMeasurement();
}
setupMeasurement();
// HTMX updates the public URL and title after dispatching the swap event.
document.addEventListener('htmx:after:swap', () => queueMicrotask(setupMeasurement));

function setupPackSwipe(stage, step) {
  let drag;
  stage.classList.add('is-swipeable');

  function settle() {
    document.removeEventListener('pointerdown', settle, {capture: true});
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
    document.addEventListener('pointerdown', settle, {capture: true});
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
  if (!guestPage() || document.querySelector('.quick-receipt, [data-meta-purchase]') ||
      /^\/(?:orders|masuk|keluar|akun)(?:\/|$)/.test(location.pathname)) guestSelection = null;
  const form = document.querySelector('.warisan-order');
  if (!form || form.dataset.ready) return;
  form.dataset.ready = 'true';
  if (location.pathname === '/' && new URLSearchParams(location.search).get('belanja') === 'baru') {
    guestSelection = null;
    history.replaceState(history.state, '', '/' + location.hash);
  }
  const cards = Array.from(form.querySelectorAll('.choice'));
  const inputs = Array.from(form.querySelectorAll('.choice input[type="number"]'));
  const params = new URLSearchParams(location.search);
  if (guestSelection && !form.closest('[data-private-navigation]')) {
    const explicit = inputs.some(input => params.has(input.name) || input.valueAsNumber > 0);
    for (const [name, value] of guestSelection) {
      const field = form.elements.namedItem(name);
      if (!field || (field.type === 'hidden' && name !== 'locality') || (explicit && inputs.includes(field))) continue;
      if (field.tagName !== 'SELECT' || Array.from(field.options).some(option => option.value === value)) {
        field.value = value;
      }
    }
  }
  function edited() {
    if (!form.isConnected || !guestPage()) return;
    // Capture editable guest values only. Never reuse checkout keys or totals.
    const fields = ['guest_name', 'contact_phone', 'method', 'payment_method',
      'province', 'city', 'postal_code', 'address', 'locality'];
    guestSelection = new Map(inputs.map(input => [input.name, input.value]));
    for (const name of fields) {
      const field = form.elements.namedItem(name);
      if (field && (name === 'locality' || !['hidden', 'checkbox', 'radio'].includes(field.type))) guestSelection.set(name, field.value);
    }
  }
  form.addEventListener('input', edited);
  form.addEventListener('change', edited);
  form.addEventListener('reset', () => {
    guestSelection = null;
    queueMicrotask(update);
  });
  const currency = new Intl.NumberFormat('id-ID');
  const money = amount => 'Rp ' + currency.format(amount);
  const formatGramsID = grams => {
    if (grams <= 0) return '0 kg';
    if (grams < 1000) return grams + ' g';
    const whole = Math.floor(grams / 1000);
    const rem = grams % 1000;
    if (rem === 0) return whole + ' kg';
    if (rem === 500) return whole + ',5 kg';
    return whole + ',' + String(rem).padStart(3, '0') + ' kg';
  };
  const formatLineQty = (packGrams, qty) => (packGrams === 500 ? qty + ' × 500 g' : qty + ' kg');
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
    featured = (index + cards.length) % cards.length;
    const varietyKey = cards[featured].dataset.variety;
    for (const pack of packs) pack.hidden = pack.dataset.pack !== varietyKey;
    gallery.querySelector('span').textContent = cards[featured].querySelector('strong').textContent;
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
  const atPickupOption = payment?.tagName === 'SELECT' ? payment.querySelector('option[value="at_pickup"]') : null;
  let pickupPayment = method.value === 'pickup' && payment?.value === 'online' ? 'online' : 'at_pickup';
  const accountLink = document.querySelector('#brand-navigation a[href^="/masuk"]');
  const editReturn = accountLink && new URL(accountLink.href).searchParams.get('next');
  const shopLink = document.querySelector('#brand-navigation a[href="/pesan"]');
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
  let lastAddressMethod = method.value === 'kantor_pos' ? 'kantor_pos' : '';
  function cardAvailableGrams(card) {
    const stock = card.querySelector('[data-stock-label]');
    if (!stock) return undefined;
    if (stock.dataset.availableGrams !== undefined) return Number(stock.dataset.availableGrams);
    if (stock.dataset.available !== undefined) return Number(stock.dataset.available) * 1000;
    return undefined;
  }

  function update() {
    const selected = [];
    let totalGrams = 0;
    let subtotal = 0;
    for (const card of cards) {
      const name = card.querySelector('strong').textContent.trim();
      const stock = card.querySelector('[data-stock-label]');
      const availableGrams = cardAvailableGrams(card);
      const cardInputs = Array.from(card.querySelectorAll('input[type="number"]'));
      let cardGrams = 0;
      for (const input of cardInputs) {
        const qty = Math.max(0, Math.trunc(input.valueAsNumber || 0));
        const packGrams = Number(input.dataset.packGrams || 1000);
        const unitPrice = Number(input.dataset.price || form.dataset.price);
        cardGrams += qty * packGrams;
        subtotal += qty * unitPrice;
        if (qty > 0) selected.push(name + ' · ' + formatLineQty(packGrams, qty));
      }
      totalGrams += cardGrams;
      card.classList.toggle('picked', cardGrams > 0);
      const short = availableGrams !== undefined && cardGrams > availableGrams;
      if (stock && availableGrams !== undefined) {
        stock.classList.toggle('quick-stock-warning', short);
        if (availableGrams < 500) {
          stock.textContent = 'Stok habis';
          stock.hidden = false;
        } else if (short) {
          stock.textContent = 'Tersedia ' + formatGramsID(availableGrams);
          stock.hidden = false;
        } else {
          stock.textContent = '';
          stock.hidden = true;
        }
      }
      let stockMessage = '';
      if (short) {
        stockMessage = availableGrams < 500
          ? 'Stok ' + name + ' sedang habis.'
          : 'Stok ' + name + ' tersedia ' + formatGramsID(availableGrams) + '.';
      }
      for (const input of cardInputs) {
        const qty = Math.max(0, Math.trunc(input.valueAsNumber || 0));
        const packGrams = Number(input.dataset.packGrams || 1000);
        const otherGrams = cardGrams - qty * packGrams;
        const remainingGrams = availableGrams !== undefined ? Math.max(availableGrams - otherGrams, 0) : Infinity;
        const maxPacks = availableGrams !== undefined ? Math.floor(remainingGrams / packGrams) : 4294967295;
        input.max = String(maxPacks);
        input.setCustomValidity(short ? stockMessage : '');
        input.previousElementSibling.disabled = qty === 0;
        input.nextElementSibling.disabled = availableGrams !== undefined
          ? (remainingGrams - qty * packGrams < packGrams)
          : qty >= 4294967295;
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
      const next = quantities.size ? '/?lanjut=1&' + quantities + '#quick-order' : '';
      accountLink.href = next ? '/masuk?' + new URLSearchParams({ next }) : '/masuk';
    }
    pickedLines.hidden = !selected.length;
    pickedLines.textContent = selected.join(' · ');
    if (totalGrams === 0) {
      inputs[0].setCustomValidity('Pilih minimal 500 g untuk memesan.');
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
      if (isKantorPos) {
        if (lastAddressMethod && lastAddressMethod !== method.value) {
          addressDrafts.set(lastAddressMethod, field.value);
          field.value = addressDrafts.get(method.value) || '';
        }
        lastAddressMethod = method.value;
      }
      address.hidden = !isKantorPos;
      field.disabled = !isKantorPos;
      field.required = isKantorPos;
      if (!isKantorPos) field.setCustomValidity('');
      wording.textContent = area.textContent ? 'Alamat jalan, nomor rumah, RT/RW' : 'Alamat jalan, nomor rumah, RT/RW, kelurahan/kecamatan';
      address.querySelector('small:last-child').hidden = true;
      area.hidden = !isKantorPos || !area.textContent;
    }
    let validShipping = true;
    let fee = 0;
    const billableKg = Math.ceil(totalGrams / 1000);
    if (isKantorPos) {
      const selectedProvince = provinceSelect?.selectedOptions?.[0];
      const perKgRate = Number(selectedProvince?.dataset.rate || 0);
      const etaDays = selectedProvince?.dataset.eta || '';
      const validWeight = totalGrams >= 500 && totalGrams <= 50000;
      const hasProvince = Boolean(provinceSelect?.value) && perKgRate > 0;
      validShipping = validWeight && hasProvince;
      if (shipNote) {
        shipNote.hidden = false;
        if (totalGrams > 50000) {
          shipNote.textContent = 'Pengiriman Kantor Pos (Pos Reguler) tersedia untuk berat 500 g–50 kg.';
        } else if (hasProvince) {
          const ceilingInfo = totalGrams > 0 && totalGrams % 1000 !== 0 ? ' (dihitung ' + billableKg + ' kg)' : '';
          shipNote.textContent = 'Pos Reguler dari Kantor Pos Moro (29663) · ' + money(perKgRate) + '/kg' + ceilingInfo + ' · estimasi ' + etaDays + ' hari · pembayaran online.';
        } else {
          shipNote.textContent = 'Pos Reguler dari Kantor Pos Moro (29663) · 500 g–50 kg ke seluruh Indonesia · pilih provinsi untuk melihat ongkir.';
        }
      }
      method.setCustomValidity(totalGrams > 50000 ? 'Pengiriman Kantor Pos (Pos Reguler) tersedia untuk berat 500 g–50 kg.' : '');
      provinceSelect?.setCustomValidity(hasProvince ? '' : 'Pilih provinsi tujuan untuk pengiriman Kantor Pos.');
      fee = validShipping ? billableKg * perKgRate : 0;
    } else {
      validShipping = true;
      method.setCustomValidity('');
      if (shipNote) {
        shipNote.hidden = false;
        shipNote.textContent = 'Ambil di toko Narita, Moro · gratis. Untuk informasi grosir, buka halaman Grosir untuk menghubungi WhatsApp Narita.';
      }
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
      if (totalGrams > 0) {
        const pickedInput = inputs.find(field => field.valueAsNumber > 0) || inputs[0];
        shortcut.dataset.quickBuy = pickedInput.name;
        shortcut.setAttribute('href', '#quick-order');
        shortcut.firstElementChild.textContent = 'Lanjutkan pesanan';
        shortcut.lastElementChild.hidden = false;
        shortcut.lastElementChild.textContent = validShipping ? money(total) : 'Cek ongkir';
      } else {
        const card = cards[featured];
        const availableGrams = cardAvailableGrams(card);
        const input1kg = card.querySelector('input[data-pack-grams="1000"]');
        const input500g = card.querySelector('input[data-pack-grams="500"]');
        const chosen = (availableGrams === undefined || availableGrams >= 1000) ? input1kg
          : (availableGrams >= 500 ? input500g : null);
        const name = card.querySelector('strong').textContent.trim();
        shortcut.dataset.quickBuy = chosen ? chosen.name : '';
        shortcut.setAttribute('href', chosen ? '/?' + chosen.name + '=1#quick-order' : '#produk');
        const packLabel = chosen?.dataset.packGrams === '500' ? '500 g' : '1 kg';
        shortcut.firstElementChild.textContent = chosen ? ('Pesan ' + packLabel + ' ' + name) : 'Lihat varian tersedia';
        shortcut.lastElementChild.hidden = !chosen;
        const rate = isKantorPos ? Number(provinceSelect.selectedOptions[0]?.dataset.rate) : 0;
        const unitPrice = chosen ? Number(chosen.dataset.price || form.dataset.price) : Number(form.dataset.price);
        shortcut.lastElementChild.textContent = isKantorPos && !rate ? 'Cek ongkir' : money(unitPrice + rate);
      }
    }
    jump.hidden = !totalGrams;
    jump.firstElementChild.textContent = formatGramsID(totalGrams) + ' · ' + (validShipping ? money(total) : 'Cek ongkir');
    weightOutput.textContent = formatGramsID(totalGrams);
    subtotalOutput.textContent = money(subtotal);
    if (isKantorPos) {
      if (totalGrams > 50000) {
        shippingOutput.textContent = 'Maksimal 50 kg';
      } else if (!provinceSelect?.value) {
        shippingOutput.textContent = 'Pilih provinsi';
      } else {
        shippingOutput.textContent = money(fee);
      }
      totalOutput.textContent = validShipping ? money(total) : '—';
    } else {
      shippingOutput.textContent = money(fee);
      totalOutput.textContent = money(total);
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
      const {key, contact_phone: contact, guest_name: recipientName, stock, stock_grams: stockGrams} = JSON.parse(text);
      if (typeof key === 'string') checkoutKey.value = key;
      if (!form.elements.contact_phone.value && typeof contact === 'string') form.elements.contact_phone.value = contact;
      if (form.elements.guest_name && !form.elements.guest_name.value && typeof recipientName === 'string') {
        form.elements.guest_name.value = recipientName;
      }
      for (const card of cards) {
        const variety = card.dataset.variety;
        const grams = Number.isSafeInteger(stockGrams?.[variety]) ? stockGrams[variety]
          : (Number.isSafeInteger(stock?.[variety]) ? stock[variety] * 1000 : undefined);
        if (grams !== undefined && grams >= 0) {
          card.querySelector('[data-stock-label]').dataset.availableGrams = String(grams);
        }
      }
      const firstGrams = cardAvailableGrams(cards[0]);
      if (gallery && shortcut && !browsed && firstGrams !== undefined && firstGrams < 500) {
        const firstAvailable = cards.findIndex(card => (cardAvailableGrams(card) ?? 0) >= 500);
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
    if (event.submitter?.value === 'grosir_whatsapp') {
      if (pickupBody) event.preventDefault();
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
      // A possibly accepted pickup must only be retried with its original key.
      guestSelection = null;
      pickupBody = new URLSearchParams(new FormData(form, action));
      // Include the associated inquiry controls outside the form. Disabled
      // pack inputs would otherwise disappear from a concurrent draft.
      lockedControls = Array.from(form.elements)
        .filter(control => control !== action && control !== unlockButton &&
          control.matches('input:enabled, button:enabled, select:enabled, textarea:enabled'));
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
        for (const card of cards) {
          card.classList.remove('picked');
          const stock = card.querySelector('[data-stock-label]');
          let orderedGrams = 0;
          for (const input of card.querySelectorAll('input[type="number"]')) {
            const ordered = Math.max(0, Number(pickupBody?.get(input.name) || 0));
            const packGrams = Number(input.dataset.packGrams || 1000);
            orderedGrams += ordered * packGrams;
            input.closest('.kg').hidden = true;
            input.disabled = true;
          }
          if (stock?.dataset.availableGrams !== undefined && orderedGrams > 0) {
            const remaining = Math.max(0, Number(stock.dataset.availableGrams) - orderedGrams);
            stock.dataset.availableGrams = String(remaining);
            stock.classList.remove('quick-stock-warning');
            if (remaining < 500) {
              stock.textContent = 'Stok habis';
              stock.hidden = false;
            } else {
              stock.textContent = '';
              stock.hidden = true;
            }
          }
        }
        guestSelection = null;
        form.dataset.orderReceived = 'true';
        // The purchased packs are no longer an editable inquiry basket.
        const inquiry = document.createElement('a');
        inquiry.href = '/grosir?basket=1';
        inquiry.className = 'more';
        inquiry.textContent = 'Mulai pertanyaan grosir baru';
        document.querySelector('[data-inquiry-controls]')?.replaceWith(inquiry);
        shortcut?.remove();
        gallery?.remove();
        jump.remove();
        if (shopLink) shopLink.href = '/pesan';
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
        edited();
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
// This document is the lifetime of an unfinished guest selection. Browser
// storage and the server's explicitly saved cart remain independent.
let guestSelection;
function guestPage() {
  return Boolean(document.querySelector('.masthead [data-shopper-guest]'));
}
window.addEventListener('pagehide', () => { guestSelection = null; });
setupStorePicker();
document.addEventListener('htmx:after:swap', () => queueMicrotask(setupStorePicker));
