// Keep rapid quantity taps in order across HTMX swaps, including the first guest cookie.
(() => {
  let active;
  const pending = [];
  let openInquiryAfterEdit = false;
  const status = document.querySelector('.navigation-status');

  function validWholesaleQuantity(field) {
    if (field.validity.badInput) return false;
    if (field.value === '') return true;
    const amount = field.valueAsNumber;
    if (!Number.isInteger(amount) || amount < 0 || amount > 4294967295) return false;
    // A number input may round a tiny fractional part away in valueAsNumber.
    // Count fractional places in its actual text before accepting the whole count.
    const [mantissa, exponent = '0'] = field.value.toLowerCase().split('e');
    const [integer, fraction = ''] = mantissa.replace(/^-/, '').split('.');
    const digits = integer + fraction;
    let end = digits.length;
    while (end > 0 && digits[end - 1] === '0') end--;
    if (end === 0) return true;
    const trailingZeros = digits.length - end;
    return Number(exponent) + trailingZeros >= fraction.length;
  }

  document.addEventListener('submit', event => {
    if (event.target.getAttribute('action') === '/grosir/whatsapp') event.target.target = '_blank';
    if (event.submitter?.value !== 'grosir_whatsapp') return;
    // Wholesale shares the pack inputs, but retail stock and delivery limits do not apply.
    for (const field of event.target.querySelectorAll('input[data-pack-grams]:enabled')) {
      if (validWholesaleQuantity(field)) continue;
      event.preventDefault();
      const previous = field.validity.customError ? field.validationMessage : '';
      field.setCustomValidity('Masukkan jumlah kemasan bulat antara 0 dan 4294967295.');
      field.reportValidity();
      field.setCustomValidity(previous);
      return;
    }
    event.submitter.formTarget = '_blank';
  });

  // FormData has captured the draft. Start the next inquiry with empty fields.
  document.addEventListener('formdata', event => {
    const form = event.target;
    const inquiry = form.getAttribute('action') === '/grosir/whatsapp' || event.formData.get('intent') === 'grosir_whatsapp';
    for (const name of ['delivery_city', 'inquiry_note']) {
      const field = form.elements.namedItem(name);
      if (!field?.closest('.grosir-city')) continue;
      if (inquiry) field.value = '';
      else event.formData.delete(name);
    }
  });
  window.addEventListener('pageshow', () => {
    for (const field of document.querySelectorAll('.grosir-city input')) field.value = '';
  });

  // Use current inputs even if every field was cleared. Review pages carry a read-only snapshot.
  function wholesaleHref() {
    const quick = document.querySelector('.warisan-order:not([data-order-received])');
    const fields = quick
      ? quick.querySelectorAll('input[type="number"][data-pack-grams]')
      : document.querySelectorAll('.quantity-edit input[form="edit-cart"]');
    const snapshot = document.querySelector('[data-wholesale-basket]');
    if (!quick && !snapshot) return '/grosir';
    const query = new URLSearchParams(fields.length ? '' : snapshot?.dataset.wholesaleBasket);
    query.set('basket', '1');
    for (const field of fields) {
      if (!validWholesaleQuantity(field)) query.set(field.name, 'invalid');
      else if (field.value !== '' && field.valueAsNumber !== 0) query.set(field.name, field.value);
    }
    return '/grosir?' + query;
  }

  function refreshWholesaleLinks() {
    const href = wholesaleHref();
    for (const link of document.querySelectorAll('[data-wholesale-link]')) {
      link.setAttribute('href', href);
    }
  }

  for (const type of ['input', 'change']) {
    document.addEventListener(type, event => {
      if (event.target.closest('.warisan-order, .quantity-edit')) refreshWholesaleLinks();
    });
  }
  window.addEventListener('pageshow', refreshWholesaleLinks);
  document.addEventListener('htmx:after:swap', refreshWholesaleLinks);
  document.addEventListener('click', event => {
    const link = event.target.closest('[data-wholesale-link]');
    if (!link) return;
    // A stepper or removal updates the visible inputs after its server response.
    if (active && !event.ctrlKey && !event.shiftKey && !event.altKey && !event.metaKey) {
      event.preventDefault();
      openInquiryAfterEdit = true;
      return;
    }
    link.setAttribute('href', wholesaleHref());
  }, true);

  function actionButton(form, value) {
    return Array.from(form.elements).find(el => el.name === 'action' && el.value === value);
  }

  function formatGramsID(grams) {
    if (grams <= 0) return '0 kg';
    if (grams < 1000) return grams + ' g';
    const whole = Math.floor(grams / 1000);
    const rem = grams % 1000;
    if (rem === 0) return whole + ' kg';
    if (rem === 500) return whole + ',5 kg';
    return whole + ',' + String(rem).padStart(3, '0') + ' kg';
  }

  document.addEventListener('input', event => {
    const basket = event.target.closest('[data-basket]');
    if (!basket) return;
    const defaultPrice = Number(basket.dataset.price);
    const rupiah = value => 'Rp ' + value.toLocaleString('id-ID');
    const groups = Array.from(basket.querySelectorAll('.quantity-edit'));
    const usedByVariety = new Map();
    let totalGrams = 0;
    let totalSubtotal = 0;
    for (const group of groups) {
      const field = group.querySelector('input');
      const qty = field.validity.valid ? field.valueAsNumber : 0;
      const packGrams = Number(group.dataset.packGrams || 1000);
      const unitPrice = Number(group.dataset.unitPrice || defaultPrice);
      const variety = group.dataset.variety || field.name;
      const grams = qty * packGrams;
      usedByVariety.set(variety, (usedByVariety.get(variety) || 0) + grams);
      totalGrams += grams;
      totalSubtotal += qty * unitPrice;
      const line = group.closest('[data-item]')?.querySelector('[data-line-total]');
      if (line) line.textContent = rupiah(qty * unitPrice);
    }
    for (const group of groups) {
      const field = group.querySelector('input');
      const qty = field.validity.valid ? field.valueAsNumber : 0;
      const packGrams = Number(group.dataset.packGrams || 1000);
      const variety = group.dataset.variety || field.name;
      const stockGrams = group.dataset.stockGrams !== undefined
        ? Number(group.dataset.stockGrams)
        : Number(group.dataset.stock) * 1000;
      const otherGrams = (usedByVariety.get(variety) || 0) - qty * packGrams;
      const remainingGrams = Math.max(stockGrams - otherGrams, 0);
      const maxField = Number(field.max || 4294967295);
      for (const button of group.querySelectorAll('button')) {
        const step = Number(button.value.split(':')[1]);
        button.disabled = step < 0
          ? !qty
          : (qty + step > maxField || (qty + step) * packGrams > remainingGrams);
      }
    }
    basket.querySelector('[data-weight]').textContent = formatGramsID(totalGrams);
    basket.querySelector('[data-subtotal]').textContent = rupiah(totalSubtotal);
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
      openInquiryAfterEdit = false;
      return;
    }
    const form = document.getElementById('edit-cart');
    const button = restoreFocus && form && actionButton(form, value);
    const baseKey = key.endsWith('-500g') ? key.slice(0, -5) : key;
    const item = document.getElementById('product-' + key) || document.getElementById('product-' + baseKey);
    if (button && !button.disabled) button.focus({ preventScroll: true });
    if (item) {
      if (!button || button.disabled) {
        item.tabIndex = -1;
        item.focus({ preventScroll: true });
      }
      const row = item.closest('.checkout-product, .checkout-item');
      const group = row?.querySelector(`.quantity-edit:has(input[name="${CSS.escape(key)}"])`) || row?.querySelector('.quantity-edit');
      const field = group?.querySelector('input');
      const packGrams = Number(group?.dataset.packGrams || 1000);
      const quantity = field && (packGrams === 500 ? field.value + ' × 500 g' : field.value + ' kg');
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
        return;
      }
    }
    if (openInquiryAfterEdit) {
      openInquiryAfterEdit = false;
      location.assign(wholesaleHref());
    }
  });
})();

function syncDeliveryForm(form, fromMethodChange = false) {
  if (!form) return;
  const selected = form.querySelector('input[name="method"]:checked');
  const method = selected?.value || '';
  const isKantorPos = method === 'kantor_pos';
  const kantorPosWrap = form.querySelector('[data-kantor-pos-fields]');
  const recipientInput = kantorPosWrap?.querySelector('#guest-name');
  const provinceSelect = form.querySelector('#shipping-province');
  const cityInput = form.querySelector('#shipping-city');
  const postalInput = form.querySelector('#shipping-postal-code');
  const provinceNote = form.querySelector('[data-kantor-pos-note]');
  if (kantorPosWrap) {
    kantorPosWrap.hidden = !isKantorPos;
    const search = kantorPosWrap.querySelector('.postal-search');
    if (search) search.hidden = !isKantorPos;
    for (const control of [recipientInput, provinceSelect, cityInput, postalInput]) {
      if (!control) continue;
      control.required = isKantorPos;
      if (control === postalInput) {
        if (isKantorPos) control.pattern = '[1-9][0-9]{4}';
        else control.removeAttribute('pattern');
      }
    }
  }
  const addressWrap = form.querySelector('[data-delivery-address]');
  if (addressWrap) {
    const needsAddress = method === 'batam' || method === 'karimun' || isKantorPos;
    const field = addressWrap.querySelector('#delivery-address');
    const label = addressWrap.querySelector('label[for="delivery-address"]');
    addressWrap.hidden = !needsAddress;
    if (field) {
      const drafts = form.addressDrafts ??= new Map();
      const previous = form.addressMethod;
      if (!fromMethodChange) {
        if (needsAddress) {
          form.addressMethod = method;
        } else if (!previous && field.value && (provinceSelect?.value || cityInput?.value || postalInput?.value)) {
          form.addressMethod = 'kantor_pos';
        }
      } else if (needsAddress) {
        if (previous && previous !== method) {
          drafts.set(previous, field.value);
          field.value = drafts.get(method) || '';
        }
        form.addressMethod = method;
      }
      field.required = needsAddress;
    }
    if (label) {
      if (method === 'karimun') {
        label.textContent = 'Nama pelabuhan tujuan di Kabupaten Karimun';
      } else if (isKantorPos) {
        label.textContent = 'Alamat jalan, nomor rumah, RT/RW, kelurahan/kecamatan';
      } else {
        label.textContent = 'Alamat lengkap pengantaran di Batam';
      }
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
  const labelFee = form.querySelector('[data-kantor-pos-label-fee]');
  const rupiah = n => 'Rp ' + n.toLocaleString('id-ID');
  if (labelFee) {
    const radio = form.querySelector('input[name="method"][value="kantor_pos"]');
    const weight = Number(radio?.dataset.weight || 0);
    const option = provinceSelect?.selectedOptions?.[0];
    const rate = Number(option?.dataset.rate || 0);
    const minRate = Number(labelFee.dataset.minRate || 0);
    labelFee.textContent = provinceSelect?.value && rate > 0 && weight > 0
      ? rupiah(weight * rate)
      : 'mulai ' + rupiah(minRate) + '/kg';
  }
  if (selected && total && feeOutput) {
    if (isKantorPos) {
      const weight = Number(selected.dataset.weight || 0);
      const weightGrams = Number(selected.dataset.weightGrams || weight * 1000);
      const option = provinceSelect?.selectedOptions?.[0];
      const rate = Number(option?.dataset.rate || 0);
      const eta = option?.dataset.eta || '';
      if (provinceSelect?.value && rate > 0 && weight > 0) {
        const fee = weight * rate;
        feeOutput.textContent = rupiah(fee);
        total.textContent = rupiah(Number(total.dataset.subtotalValue) + fee);
        if (provinceNote) {
          const ceilingNote = weightGrams > 0 && weightGrams % 1000 !== 0
            ? ' (dihitung ' + weight + ' kg)'
            : '';
          provinceNote.textContent = 'Pos Reguler dari Kantor Pos Moro (29663) · ' + rupiah(rate) + '/kg' + ceilingNote + ' · estimasi ' + eta + ' hari.';
        }
      } else {
        feeOutput.textContent = 'Pilih provinsi tujuan';
        total.textContent = '—';
        if (provinceNote) {
          provinceNote.textContent = 'Pilih provinsi untuk menghitung ongkir Pos Reguler dari Moro (29663).';
        }
      }
    } else {
      if (provinceNote) provinceNote.textContent = '';
      const fee = Number(selected.dataset.fee);
      feeOutput.textContent = rupiah(fee);
      total.textContent = rupiah(Number(total.dataset.subtotalValue) + fee);
    }
  }
}

syncDeliveryForm(document.querySelector('.checkout-delivery'));
document.addEventListener('htmx:after:swap', () => {
  syncDeliveryForm(document.querySelector('.checkout-delivery'));
});
document.addEventListener('change', event => {
  if (!event.target.matches('.checkout-delivery input[name="method"], .checkout-delivery select[name="province"]')) return;
  syncDeliveryForm(event.target.closest('.checkout-delivery'), event.target.matches('.checkout-delivery input[name="method"]'));
});

// Keep the optional lookup out of the order payload and survive HTMX form swaps.
document.addEventListener('keydown', event => {
  if (event.target.id === 'postal-query' && event.key === 'Enter') {
    event.preventDefault();
    event.target.closest('.postal-search').querySelector('button:enabled')?.focus();
  }
});

let postalTimer;
let postalRequest;
document.addEventListener('input', event => {
  if (!event.target.matches('#postal-query, #shipping-province, #shipping-city, #shipping-postal-code')) return;
  const input = event.target.form.querySelector('#postal-query');
  if (!input) return;
  if (event.target !== input) input.value = '';
  clearTimeout(postalTimer);
  postalRequest?.abort();
  const box = input.closest('.postal-search');
  const status = box.querySelector('small');
  const results = box.querySelector('.postal-results');
  results.replaceChildren();
  const query = input.value.trim();
  if (query.length < 3) {
    status.textContent = 'Ketik minimal 3 karakter atau isi tujuan secara manual.';
    return;
  }
  status.textContent = 'Mencari daerah…';
  postalTimer = setTimeout(async () => {
    if (!input.isConnected) return;
    postalRequest = new AbortController();
    const {signal} = postalRequest;
    try {
      const response = await fetch('/pesan/kode-pos?q=' + encodeURIComponent(query), {signal});
      if (!response.ok) throw new Error();
      const matches = await response.json();
      if (signal.aborted || !input.isConnected) return;
      if (!matches.length) {
        status.textContent = 'Daerah tidak ditemukan. Coba nama lain atau isi secara manual.';
      } else if (!matches.some(place => place.ProvinceCode)) {
        status.textContent = 'Hasil belum bisa dipilih. Pastikan kode pos dan provinsi sesuai, lalu isi secara manual.';
      } else {
        status.textContent = matches.length === 20 ? '20 hasil pertama. Tambahkan nama daerah untuk mempersempit pencarian.'
          : 'Pilih tujuan untuk mengisi provinsi, kota, dan kode pos.';
      }
      for (const place of matches) {
        const button = document.createElement('button');
        button.type = 'button';
        button.textContent = place.Village + ', ' + place.District + ' · ' + place.City + ', ' + place.Province + ' ' + place.PostalCode;
        if (!place.ProvinceCode) {
          button.disabled = true;
          button.textContent += ' · Periksa kembali kode pos dan provinsi.';
        }
        button.addEventListener('click', () => {
          const fields = input.form.elements;
          fields.province.value = place.ProvinceCode;
          fields.city.value = place.City;
          fields.postal_code.value = place.PostalCode;
          fields.province.dispatchEvent(new Event('change', {bubbles: true}));
          input.value = '';
          results.replaceChildren();
          if (input.form.matches('.warisan-order')) {
            input.form.dispatchEvent(new CustomEvent('postal-selection', {detail: place}));
            status.textContent = 'Tujuan terisi. Lengkapi alamat jalan dan nomor rumah.';
          } else {
            status.textContent = 'Tujuan terisi. Cantumkan ' + place.Village + ', Kec. ' + place.District + ' di alamat jalan.';
          }
          fields.address.focus();
        });
        results.append(button);
      }
    } catch {
      if (!signal.aborted) status.textContent = 'Pencarian tidak tersedia. Isi tujuan secara manual.';
    }
  }, 250);
});
