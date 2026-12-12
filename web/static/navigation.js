(() => {
  const shell = document.getElementById('narita-navigation');
  const status = document.querySelector('.navigation-status');
  const styles = Array.from(document.querySelectorAll('[data-layout-style]'), node => {
    const deferred = node instanceof HTMLTemplateElement;
    return {
      layouts: node.dataset.layoutStyle.split(' '),
      link: deferred ? node.content.firstElementChild : node,
      placeholder: deferred ? node : null,
      pending: null
    };
  });
  let request;
  let nativeSubmissions = new WeakSet();

  const journalAnchor = /^#blog(?:-[a-z0-9]+(?:-[a-z0-9]+)*)?$/;
  // Old shared links and cached redirects used homepage fragments.
  if (location.pathname === '/' && journalAnchor.test(location.hash)) {
    location.replace('/blog?from=home' + location.hash);
    return;
  }

  // Share public journal anchors and the bare console path with the loopback toolbar.
  if (parent !== window && location.hostname === '127.0.0.1') {
    let toolbarOrigin;
    function reportPreviewLocation() {
      if (!toolbarOrigin) return;
      if (location.pathname === '/admin') {
        parent.postMessage('narita-admin-console', toolbarOrigin);
      } else {
        const anchor = location.pathname === '/blog'
          ? (journalAnchor.test(location.hash) ? location.hash : '#blog')
          : '';
        parent.postMessage({ naritaBlogAnchor: anchor }, toolbarOrigin);
      }
    }
    window.addEventListener('message', event => {
      if (event.source !== parent || event.data !== 'narita-preview-location' || event.origin === 'null') return;
      const origin = new URL(event.origin);
      if (origin.hostname !== location.hostname || origin.protocol !== location.protocol) return;
      toolbarOrigin = event.origin;
      reportPreviewLocation();
    });
    document.addEventListener('htmx:after:history:update', reportPreviewLocation);
    window.addEventListener('pageshow', reportPreviewLocation);
    window.addEventListener('popstate', reportPreviewLocation);
    window.addEventListener('hashchange', reportPreviewLocation);
  }

  function fitHeader(row) {
    const header = row.closest('.masthead');
    const menu = row.querySelector('.site-menu');
    const toggle = row.querySelector('.site-menu-toggle');
    const wasOpen = menu.matches(':popover-open');
    const activeLink = menu.contains(document.activeElement) ? document.activeElement : null;
    menu.removeAttribute('popover');
    header.classList.remove('is-compact');
    header.classList.add('is-inline');
    if (row.scrollWidth <= row.clientWidth) {
      if (activeLink) activeLink.focus({ preventScroll: true });
      return;
    }
    header.classList.remove('is-inline');
    header.classList.add('is-compact');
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
    const row = shell.querySelector('.masthead:not(.owner-masthead) .masthead-inner');
    if (row) headerObserver.observe(row);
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

  function setupPasswordToggles() {
    const english = document.documentElement.lang === 'en';
    const showText = english ? 'Show' : 'Tampilkan';
    const hideText = english ? 'Hide' : 'Sembunyikan';
    const showLabel = english ? 'Show password' : 'Tampilkan kata sandi';
    const hideLabel = english ? 'Hide password' : 'Sembunyikan kata sandi';
    for (const button of document.querySelectorAll('.password-toggle[hidden]')) {
      const input = document.getElementById(button.getAttribute('aria-controls') || '') ||
        button.closest('.password-field')?.querySelector('input');
      if (!input) continue;
      button.hidden = false;
      button.textContent = showText;
      button.setAttribute('aria-label', showLabel);
      button.addEventListener('click', () => {
        const show = input.type === 'password';
        input.type = show ? 'text' : 'password';
        button.setAttribute('aria-pressed', String(show));
        button.textContent = show ? hideText : showText;
        button.setAttribute('aria-label', show ? hideLabel : showLabel);
      });
    }
  }

  function setupStockControls() {
    const form = document.querySelector('.stock-form');
    if (!form) return;
    const totalOut = document.querySelector('[data-stock-total]');
    const dirtyBadge = form.querySelector('[data-stock-dirty]');
    const inputs = Array.from(form.querySelectorAll('.stock-control input[type="number"]'));

    function readWholeKg(input) {
      const raw = input.value.trim();
      if (raw === '') return { valid: false, empty: true, kg: 0 };
      const n = input.valueAsNumber;
      const min = Number(input.min || '0');
      const max = Number(input.max || '4294967295');
      if (!Number.isFinite(n) || !Number.isInteger(n) || n < min || n > max) {
        return { valid: false, empty: false, kg: 0 };
      }
      return { valid: true, empty: false, kg: n };
    }

    function syncStockSummary() {
      let total = 0;
      let hasInvalid = false;
      let dirty = false;
      for (const input of inputs) {
        const parsed = readWholeKg(input);
        const badge = input.closest('.stock-field')?.querySelector('[data-stock-badge]');
        if (!parsed.valid) {
          hasInvalid = true;
          dirty = true;
          if (badge) {
            badge.dataset.status = 'sold-out';
            badge.textContent = 'Invalid';
          }
          continue;
        }
        const kg = parsed.kg;
        total += kg;
        if (String(kg) !== (input.dataset.previous || '')) {
          dirty = true;
        }
        if (badge) {
          if (kg === 0) {
            badge.dataset.status = 'sold-out';
            badge.textContent = 'Sold out';
          } else if (kg <= 5) {
            badge.dataset.status = 'low-stock';
            badge.textContent = 'Low stock';
          } else {
            badge.dataset.status = 'in-stock';
            badge.textContent = 'In stock';
          }
        }
      }
      if (totalOut) totalOut.textContent = hasInvalid ? '—' : String(total);
      if (dirtyBadge) dirtyBadge.hidden = !dirty;
    }

    for (const button of form.querySelectorAll('[data-stock-step][hidden]')) {
      button.hidden = false;
      button.addEventListener('click', () => {
        const input = button.closest('.stock-control')?.querySelector('input[type="number"]');
        if (!input) return;
        const parsed = readWholeKg(input);
        if (!parsed.valid && !parsed.empty) return;
        const step = Number.parseInt(button.dataset.stockStep || '0', 10);
        const min = Number(input.min || '0');
        const max = Number(input.max || '4294967295');
        const base = parsed.valid ? parsed.kg : 0;
        input.value = String(Math.min(max, Math.max(min, base + step)));
        syncStockSummary();
      });
    }
    for (const input of inputs) {
      input.addEventListener('input', syncStockSummary);
    }
    syncStockSummary();
  }

  function syncPage() {
    const { layout } = page().dataset;
    document.documentElement.lang = page().lang;
    document.body.classList.toggle('showcase', layout === 'showcase');
    for (const style of styles) {
      style.link.media = style.layouts.includes(layout) ? 'all' : 'not all';
    }
    observeHeader();
    syncNavigation();
    setupPasswordToggles();
    setupStockControls();
  }

  function syncNavigation() {
    if (location.pathname === '/') {
      const section = ['#produk', '#cerita'].includes(location.hash) ? location.hash : '#konten-utama';
      for (const link of document.querySelectorAll('#site-menu a[href^="/#"]')) {
        if (link.hash === section) link.setAttribute('aria-current', section === '#konten-utama' ? 'page' : 'location');
        else link.removeAttribute('aria-current');
      }
    }
    if (!document.getElementById('blog')) return;
    const login = document.querySelector('#brand-navigation a[href^="/masuk"]');
    if (!login) return;
    const article = document.getElementById(location.hash.slice(1));
    login.href = article?.matches('article[id^="blog-"]')
      ? '/masuk?' + new URLSearchParams({ next: '/blog' + location.hash })
      : '/masuk';
  }

  observeHeader();
  syncNavigation();
  setupPasswordToggles();
  setupStockControls();
  window.addEventListener('hashchange', syncNavigation);

  function loadStyle(style) {
    if (style.pending || !style.placeholder) return style.pending;
    const { link, placeholder } = style;
    style.pending = new Promise(resolve => {
      function finish(event) {
        link.removeEventListener('load', finish);
        link.removeEventListener('error', finish);
        style.pending = null;
        if (event.type === 'load') {
          style.placeholder = null;
        } else {
          link.replaceWith(placeholder);
        }
        resolve();
      }
      link.addEventListener('load', finish);
      link.addEventListener('error', finish);
      placeholder.replaceWith(link);
    });
    return style.pending;
  }

  async function fetchWithLayoutStyles(action, options) {
    const response = await fetch(action, options);
    if (!response.headers.get('Content-Type')?.startsWith('text/html') ||
        !styles.some(style => style.placeholder)) return response;
    // Find the fixed page wrapper in the cloned response. Leave the original
    // response body and URL intact for HTMX selection and browser history.
    const markup = await response.clone().text();
    const layout = /<div id="narita-page" data-layout="([a-z-]+)"/.exec(markup)?.[1];
    await Promise.all(styles.filter(style => style.layouts.includes(layout)).map(loadStyle));
    options.signal?.throwIfAborted();
    return response;
  }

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

  function requestError(method) {
    if (page().lang === 'en') return method === 'GET'
      ? 'This page could not be loaded. Please try again.'
      : 'Check the latest status before submitting again.';
    if (method === 'GET') {
      return 'Halaman belum dapat dimuat. Silakan coba lagi.';
    }
    return 'Perubahan belum bisa dipastikan. Periksa status terbaru sebelum mencoba lagi.';
  }

  // Keep the live storefront form when following section links on the homepage,
  // even when a shortcut or sign-in added a query string to the URL.
  document.addEventListener('click', event => {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    const link = event.target.closest('a[href^="/#"], a[href^="#blog"]');
    if (!link) return;
    if (!link.hash.startsWith('#blog') && (location.pathname !== '/' || !document.querySelector('.warisan-order:not([data-order-received])'))) return;
    const target = document.getElementById(link.hash.slice(1));
    if (!target) return;
    event.preventDefault();
    event.stopPropagation();
    link.closest('.site-menu[popover]')?.hidePopover();
    if (location.hash !== link.hash) location.hash = link.hash;
    target.tabIndex = -1;
    target.focus({ preventScroll: true });
    target.scrollIntoView();
  }, true);

  document.addEventListener('htmx:before:request', event => {
    const { ctx } = event.detail;
    if (ctx.target !== shell) return;
    const { sourceElement, sourceEvent } = ctx;
    const link = sourceElement instanceof HTMLAnchorElement;
    if (request && sourceEvent.type) {
      // Replace pending link navigation. A write or its redirect must finish first.
      const differentDestination = request.ctx.request.action !== ctx.request.action ||
        request.ctx.request.anchor !== ctx.request.anchor;
      if (link && request.link && differentDestination) {
        request.ctx.request.abort();
      } else {
        event.preventDefault();
        return;
      }
    }
    request = { ctx, link };
    ctx.fetch = fetchWithLayoutStyles;
    for (const error of shell.querySelectorAll('.navigation-error')) error.remove();
    sourceElement.closest('.site-menu[popover]')?.hidePopover();
    ctx.request.form?.setAttribute('aria-busy', 'true');
    delete status.dataset.cartUpdate;
    const loading = ctx.request.method === 'GET';
    status.textContent = page().lang === 'en'
      ? (loading ? 'Loading page…' : 'Submitting changes…')
      : (loading ? 'Memuat halaman…' : 'Mengirim perubahan…');
  });

  // htmx dispatches the final event on document after removing its source.
  document.addEventListener('htmx:finally:request', event => {
    const { ctx } = event.detail;
    if (ctx.target !== shell) return;
    ctx.request.form?.removeAttribute('aria-busy');
    if (request?.ctx !== ctx) return;
    request = null;
    status.textContent = '';
  });

  document.addEventListener('htmx:before:swap', event => {
    const { ctx, tasks } = event.detail;
    if (ctx.target !== shell) return;
    const type = ctx.response.headers.get('Content-Type') || '';
    const hasPage = type.startsWith('text/html') && tasks.some(task =>
      task.target === shell && task.fragment.querySelector('#narita-page'));
    if (hasPage) return;
    event.preventDefault();
    if (ctx.response.status === 204 || ctx.response.status === 304) return;
    const message = type.startsWith('text/plain') && ctx.response.status >= 400 ? ctx.text.trim() : '';
    showError(ctx.sourceElement, message || requestError(ctx.request.method));
  });

  document.addEventListener('htmx:error', event => {
    const { ctx } = event.detail;
    if (ctx?.target === shell) showError(ctx.sourceElement, requestError(ctx.request.method));
  });

  document.addEventListener('htmx:before:history:update', event => {
    const update = event.detail.history;
    const destination = new URL(update.path, location.href);
    const source = event.detail.sourceElement;
    // Sign-in, registration and recovery share one temporary history entry.
    const authStep = location.pathname === '/masuk' &&
      (destination.pathname === '/masuk' || source?.matches('form[action="/masuk/email"]'));
    const quantityEdit = source?.matches('#edit-cart') && destination.pathname === location.pathname;
    if (authStep || quantityEdit || destination.href === location.href) update.type = 'replace';
  });

  document.addEventListener('htmx:after:swap', event => {
    const { ctx } = event.detail;
    if (ctx.target !== shell) return;
    syncPage();
    const main = document.getElementById('konten-utama');
    if (!main) return;
    const isError = ctx.response.status >= 400;
    const alert = isError && (
      main.querySelector('p[role="alert"]') ||
      (ctx.response.status < 500 && main.querySelector('[aria-invalid="true"]')) ||
      main.querySelector('[role="alert"]')
    );
    if (ctx.request.form?.id === "edit-cart" && ctx.response.status === 200 &&
        ctx.request.submitter?.value.includes(':')) return;
    const anchor = anchorTarget();
    const focus = alert || anchor || main;
    if (focus.tabIndex < 0 && !focus.hasAttribute('tabindex')) focus.tabIndex = -1;
    if (alert) {
      focus.focus();
    } else {
      focus.focus({ preventScroll: true });
      if (anchor) anchor.scrollIntoView();
      else window.scrollTo(0, 0);
    }
  });

  document.addEventListener('submit', event => {
    if (!event.target.closest('[hx-boost="false"], [hx-boost\\:inherited="false"]')) return;
    if (request) {
      event.preventDefault();
      return;
    }
    if (event.target.dataset.inlinePickup === 'true' && event.submitter?.matches('[data-quick-action]')) return;
    // Leave the native submitter enabled so its name and value reach Go.
    if (nativeSubmissions.has(event.target)) event.preventDefault();
    else nativeSubmissions.add(event.target);
  }, true);

  window.addEventListener('pagehide', () => {
    if (page().matches('[data-private-navigation]')) document.documentElement.dataset.reloading = '';
  });
  window.addEventListener('pageshow', event => {
    nativeSubmissions = new WeakSet();
    if (event.persisted && document.documentElement.hasAttribute('data-reloading')) location.reload();
  });
})();
