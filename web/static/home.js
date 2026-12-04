(() => {
  const homepage = document.querySelector('#homepage');
  const sheet = document.querySelector('#cart-sheet');
  const htmx = window.htmx;
  const cartPath = () => location.pathname + location.search;
  let renderedPath = cartPath();
  let queue = Promise.resolve();
  let generation = 0;
  let focusId;

  function enqueue(action) {
    const current = generation;
    queue = queue.then(() => {
      if (current === generation) return action(current);
    });
  }

  function cancelPending() {
    generation++;
    queue = Promise.resolve();
    if (htmx) htmx.trigger(homepage, 'htmx:abort');
    if (sheet.open) sheet.close();
  }

  async function swapPicker(url, current) {
    const order = document.querySelector('#order');
    try {
      await htmx.ajax('GET', url, {
        source: homepage, target: order, select: '#order', swap: 'outerHTML settle:0ms show:none',
      });
      return current === generation && !order.isConnected;
    } catch {
      return false;
    }
  }

  window.addEventListener('popstate', () => {
    cancelPending();
    if (cartPath() === renderedPath) return;
    const url = location.href;
    enqueue(async (current) => {
      if (await swapPicker(url, current)) {
        renderedPath = cartPath();
      } else if (current === generation) {
        location.reload();
      }
    });
  });
  window.addEventListener('pagehide', cancelPending);

  homepage.addEventListener('htmx:beforeSwap', (event) => {
    const focused = document.activeElement;
    if (focused.matches('[data-quantity], #home-cart')) focusId = focused.id;
  });

  document.addEventListener('htmx:afterSwap', (event) => {
    if (event.target.id !== 'order') return;

    document.querySelector('#cart-announcement').textContent =
      event.target.querySelector('[data-cart-status]').textContent;
    if (focusId && document.activeElement === document.body) {
      const alternate = focusId.startsWith('minus-')
        ? focusId.replace('minus-', 'add-')
        : focusId.replace('add-', 'minus-');
      const control = document.getElementById(focusId) || document.getElementById(alternate);
      control?.focus({ preventScroll: true });
    }
    focusId = undefined;
  });

  document.addEventListener('click', (event) => {
    if (event.target === sheet) {
      sheet.close();
      return;
    }
    if (event.defaultPrevented || event.button !== 0 ||
        event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;

    const back = event.target.closest('[data-return-to-picker]');
    if (back && sheet.contains(back)) {
      event.preventDefault();
      sheet.close();
      document.querySelector('#order').focus();
      return;
    }

    const quantity = event.target.closest('[data-quantity]');
    if (htmx && quantity) {
      event.preventDefault();
      const id = quantity.id;
      enqueue(async (current) => {
        // Each click uses the link from the last confirmed cart, even if the click arrived earlier.
        const link = document.getElementById(id);
        if (!link) return;
        const url = link.pathname + link.search;
        if (await swapPicker(url, current)) {
          history.pushState(null, '', url);
          renderedPath = cartPath();
        } else if (current === generation) {
          cancelPending();
          location.assign(link.href);
        }
      });
      return;
    }

    const cart = event.target.closest('#home-cart');
    if (!cart || typeof sheet.showModal !== 'function') return;
    event.preventDefault();
    enqueue(() => {
      if (sheet.open) return;
      const receipt = document.querySelector('#home-receipt');
      const trigger = document.querySelector('#home-cart');
      if (!receipt) {
        location.assign(trigger.href);
        return;
      }

      // The receipt was rendered with this picker state, including its checkout link.
      sheet.querySelector('#sheetbody').replaceChildren(receipt.content.cloneNode(true));
      trigger.focus({ preventScroll: true });
      sheet.showModal();
    });
  });

  sheet.addEventListener('close', () => {
    if (document.activeElement === document.body) {
      document.querySelector('#home-cart').focus({ preventScroll: true });
    }
  });
})();

const copyCode = document.querySelector('.copy-code');
if (copyCode) {
  copyCode.hidden = false;
  const code = copyCode.firstElementChild;
  const status = document.querySelector('.copy-status');
  let reset;
  copyCode.addEventListener('click', async () => {
    clearTimeout(reset);
    try {
      await navigator.clipboard.writeText(code.textContent);
      status.textContent = 'Kode lokasi tersalin';
      copyCode.classList.add('copied');
    } catch {
      const range = document.createRange();
      range.selectNodeContents(code);
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      status.textContent = 'Pilih Salin untuk menyalin kode';
    }
    reset = setTimeout(() => {
      status.textContent = '';
      copyCode.classList.remove('copied');
    }, 2400);
  });
  copyCode.addEventListener('animationend', () => copyCode.classList.remove('copied'));
}
