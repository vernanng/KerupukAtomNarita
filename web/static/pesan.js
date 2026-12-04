let pickerFocus;

document.addEventListener('htmx:beforeSwap', (event) => {
  const action = event.detail.requestConfig.elt;
  if (event.detail.target.id === 'order' && action === document.activeElement) {
    pickerFocus = action.id;
  }
});

document.addEventListener('htmx:afterSwap', (event) => {
  if (event.target.id !== 'order') return;

  document.querySelector('#cart-announcement').textContent =
    event.target.querySelector('[data-cart-status]').textContent;
  if (pickerFocus && document.activeElement === document.body) {
    const alternate = pickerFocus.startsWith('minus-')
      ? pickerFocus.replace('minus-', 'add-')
      : pickerFocus.replace('add-', 'minus-');
    document.getElementById(alternate)?.focus({ preventScroll: true });
  }
  pickerFocus = undefined;
});

if (typeof document.querySelector('#cart-sheet')?.showModal === 'function') {
  let loading = false;
  document.addEventListener('click', async (event) => {
    const cartSheet = document.querySelector('#cart-sheet');
    if (event.target === cartSheet) {
      cartSheet.close();
      return;
    }

    const cartLink = event.target.closest('#pesan-cart');
    if (!cartSheet || !cartLink || event.defaultPrevented || event.button !== 0 ||
        event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;

    event.preventDefault();
    if (loading || cartSheet.open) return;
    loading = true;
    try {
      const response = await fetch(cartLink.href);
      if (!response.ok && response.status !== 400) throw new Error('Keranjang tidak tersedia.');
      const page = new DOMParser().parseFromString(await response.text(), 'text/html');
      const receipt = page.querySelector('#receipt');
      if (!receipt) throw new Error('Rincian keranjang tidak tersedia.');
      if (!cartSheet.isConnected) return;
      cartSheet.querySelector('#sheetbody').replaceChildren(receipt);
      cartSheet.showModal();
    } catch {
      if (cartSheet.isConnected) location.assign(cartLink.href);
    } finally {
      loading = false;
    }
  });

  document.addEventListener('close', (event) => {
    const focused = document.activeElement;
    if (event.target.id === 'cart-sheet' &&
        (focused === document.body || event.target.contains(focused))) {
      document.querySelector('#pesan-cart')?.focus({ preventScroll: true });
    }
  }, true);
}
