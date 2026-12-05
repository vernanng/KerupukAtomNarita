(() => {
  const shell = document.getElementById('narita-navigation');
  const status = document.querySelector('.navigation-status');
  const styles = document.querySelectorAll('link[data-layout-style]');
  let request;
  let historyRequest;
  let nativeSubmissions = new WeakSet();

  function fitHeader(row) {
    const header = row.closest('.masthead');
    const menu = row.querySelector('.site-menu');
    const toggle = row.querySelector('.site-menu-toggle');
    const wasOpen = menu.matches(':popover-open');
    const activeLink = menu.contains(document.activeElement) ? document.activeElement : null;
    menu.removeAttribute('popover');
    header.classList.add('is-inline');
    if (row.scrollWidth <= row.clientWidth) {
      if (activeLink) activeLink.focus({ preventScroll: true });
      return;
    }
    header.classList.remove('is-inline');
    menu.setAttribute('popover', 'auto');
    if (wasOpen) {
      menu.showPopover({ source: toggle });
      if (activeLink) activeLink.focus({ preventScroll: true });
    } else if (activeLink) {
      toggle.focus({ preventScroll: true });
    }
  }

  const headerObserver = new ResizeObserver(entries => {
    for (const { target } of entries) fitHeader(target);
  });

  function observeHeader() {
    if (!('popover' in HTMLElement.prototype)) return;
    headerObserver.disconnect();
    headerObserver.observe(shell.querySelector('.masthead-inner'));
  }

  function page() {
    return document.getElementById('narita-page');
  }

  // Older Narita releases used local storage. Clear both HTMX cache formats.
  for (const storage of ['localStorage', 'sessionStorage']) {
    try {
      window[storage].removeItem('htmx-history-cache');
    } catch {
      // Browsers can deny storage access.
    }
  }

  function syncPage() {
    const { layout } = page().dataset;
    document.body.classList.toggle('showcase', layout === 'showcase');
    document.body.classList.toggle('blog-page', layout === 'blog-page');
    for (const style of styles) {
      style.media = style.dataset.layoutStyle.split(' ').includes(layout) ? 'all' : 'not all';
    }
    observeHeader();
  }

  observeHeader();

  function anchorTarget() {
    try {
      return document.getElementById(decodeURIComponent(location.hash.slice(1)));
    } catch {
      return null;
    }
  }

  function showError(source, message) {
    const form = source instanceof HTMLFormElement ? source : null;
    const container = form || document.getElementById('konten-utama');
    if (!container) return;
    let error = container.querySelector(':scope > .navigation-error');
    if (!error) {
      error = document.createElement('p');
      error.className = 'navigation-error';
      error.setAttribute('role', 'alert');
      error.tabIndex = -1;
      if (form) form.append(error);
      else container.prepend(error);
    }
    error.textContent = message;
    error.focus();
  }

  function requestError(verb) {
    if (verb === 'get') {
      return 'Halaman belum dapat dimuat. Silakan coba lagi.';
    }
    return 'Perubahan belum bisa dipastikan. Periksa status terbaru sebelum mencoba lagi.';
  }

  function updateStatus() {
    status.textContent = historyRequest || request?.verb === 'get' ? 'Memuat halaman…'
      : request ? 'Mengirim perubahan…' : '';
  }

  document.addEventListener('htmx:confirm', event => {
    const { elt, target, verb, path } = event.detail;
    if (target === shell && verb === 'get' && elt instanceof HTMLAnchorElement &&
        request?.link && request.path !== path) {
      request.xhr.abort();
    }
  });

  document.addEventListener('htmx:beforeRequest', event => {
    if (event.detail.target !== shell) return;
    if (historyRequest || (request && event.detail.requestConfig.triggeringEvent)) {
      event.preventDefault();
      return;
    }
    const { xhr, elt, requestConfig } = event.detail;
    request = { xhr, verb: requestConfig.verb, path: requestConfig.path,
      link: requestConfig.verb === 'get' && elt instanceof HTMLAnchorElement };
    const form = elt instanceof HTMLFormElement ? elt : null;
    for (const error of shell.querySelectorAll('.navigation-error')) error.remove();
    elt.closest('.site-menu[popover]')?.hidePopover();
    if (form) form.setAttribute('aria-busy', 'true');
    updateStatus();
    xhr.addEventListener('loadend', () => {
      if (form) form.removeAttribute('aria-busy');
      if (request?.xhr === xhr) request = null;
      updateStatus();
    }, { once: true });
  });

  document.addEventListener('htmx:beforeSwap', event => {
    const { xhr, requestConfig } = event.detail;
    if (event.target !== shell) return;
    const type = xhr.getResponseHeader('Content-Type') || '';
    const hasPage = type.startsWith('text/html') && xhr.responseText.includes('<div id="narita-page"');
    if (hasPage) {
      // Validation and stock conflicts return an updated server-rendered form.
      event.detail.shouldSwap = true;
      event.detail.isError = false;
      return;
    }
    event.detail.shouldSwap = false;
    const message = type.startsWith('text/plain') && xhr.status >= 400 ? xhr.responseText.trim() : '';
    showError(requestConfig.triggeringEvent?.target, message || requestError(requestConfig.verb));
  });

  for (const name of ['htmx:sendError', 'htmx:timeout']) {
    document.addEventListener(name, event => {
      const { elt, target, requestConfig } = event.detail;
      if (target !== shell) return;
      showError(elt, requestError(requestConfig.verb));
    });
  }

  document.addEventListener('htmx:beforeHistoryUpdate', event => {
    const update = event.detail.history;
    if (new URL(update.path, location.href).href === location.href) update.type = 'replace';
  });

  document.addEventListener('htmx:afterSwap', event => {
    if (event.target === shell) syncPage();
  });

  document.addEventListener('htmx:afterSettle', event => {
    if (event.target !== shell || !event.detail.xhr) return;
    const main = document.getElementById('konten-utama');
    if (!main) return;
    if (event.detail.xhr.status >= 400) {
      const alert = main.querySelector('[role="alert"]');
      if (alert) {
        alert.tabIndex = -1;
        alert.focus();
        return;
      }
    }
    const anchor = anchorTarget();
    const focus = anchor || main;
    if (focus.tabIndex < 0 && !focus.hasAttribute('tabindex')) focus.tabIndex = -1;
    focus.focus({ preventScroll: true });
    if (anchor) anchor.scrollIntoView();
    else window.scrollTo(0, 0);
  });

  window.addEventListener('popstate', () => {
    request?.xhr.abort();
    historyRequest?.abort();
  });

  document.addEventListener('htmx:historyCacheMiss', event => {
    const { xhr } = event.detail;
    historyRequest = xhr;
    updateStatus();
    xhr.timeout = 30000;
    for (const name of ['error', 'timeout']) {
      xhr.addEventListener(name, () => location.reload(), { once: true });
    }
    xhr.addEventListener('loadend', () => {
      if (historyRequest === xhr) historyRequest = null;
      updateStatus();
    }, { once: true });
  });
  document.addEventListener('htmx:historyCacheMissLoad', event => {
    const finalURL = new URL(event.detail.xhr.responseURL);
    if (finalURL.pathname !== location.pathname || finalURL.search !== location.search) {
      history.replaceState(history.state, '', finalURL);
    }
  });
  document.addEventListener('htmx:historyCacheMissLoadError', () => location.reload());
  document.addEventListener('htmx:historyRestore', () => {
    syncPage();
    anchorTarget()?.scrollIntoView();
  });

  document.addEventListener('submit', event => {
    if (!event.target.closest('[hx-boost="false"]')) return;
    // Leave the native submitter enabled so its name and value reach Go.
    if (request || historyRequest || nativeSubmissions.has(event.target)) event.preventDefault();
    else nativeSubmissions.add(event.target);
  }, true);

  window.addEventListener('pagehide', () => {
    if (page().matches('[hx-history="false"]')) document.documentElement.dataset.reloading = '';
  });
  window.addEventListener('pageshow', event => {
    nativeSubmissions = new WeakSet();
    if (event.persisted && document.documentElement.hasAttribute('data-reloading')) location.reload();
  });
})();
