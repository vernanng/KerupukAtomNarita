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

function setupStorePicker() {
  const form = document.querySelector('.warisan-order');
  if (!form || form.dataset.ready) return;
  form.dataset.ready = 'true';
  const output = form.querySelector('output');
  const inputs = Array.from(form.querySelectorAll('input[type="number"]'));
  const format = new Intl.NumberFormat('id-ID');
  function update() {
    let kg = 0;
    for (const input of inputs) {
      const amount = Math.max(0, input.valueAsNumber || 0);
      kg += amount;
      input.closest('.choice').classList.toggle('picked', amount > 0);
      input.previousElementSibling.disabled = amount === 0;
    }
    output.textContent = kg + ' kg · Rp ' + format.format(kg * Number(form.dataset.price));
  }
  for (const button of form.querySelectorAll('[data-by]')) {
    button.hidden = false;
    button.addEventListener('click', () => {
      const input = button.parentElement.querySelector('input');
      if (button.dataset.by === '1') input.stepUp(); else input.stepDown();
      update();
    });
  }
  form.addEventListener('input', update);
  output.hidden = false;
  update();
}
setupStorePicker();
document.addEventListener('htmx:after:swap', setupStorePicker);
