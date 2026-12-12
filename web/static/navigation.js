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

  // Share public journal anchors and the bare console path with the loopback toolbar.
  if (parent !== window && location.hostname === '127.0.0.1') {
    let toolbarOrigin;
    const journalAnchor = /^#blog(?:-[a-z0-9]+(?:-[a-z0-9]+)*)?$/;
    function reportPreviewLocation() {
      if (!toolbarOrigin) return;
      if (location.pathname === '/admin') {
        parent.postMessage('narita-admin-console', toolbarOrigin);
      } else {
        const anchor = location.pathname === '/' && journalAnchor.test(location.hash)
          ? location.hash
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

  function syncPage() {
    const { layout } = page().dataset;
    document.documentElement.lang = page().lang;
    document.body.classList.toggle('showcase', layout === 'showcase');
    for (const style of styles) {
      style.link.media = style.layouts.includes(layout) ? 'all' : 'not all';
    }
    observeHeader();
    syncJournal();
  }

  function syncJournal() {
    const journal = document.getElementById('blog');
    if (!journal) return;
    const target = anchorTarget();
    const active = target === journal || target?.matches('#blog .blog-article');
    const link = document.querySelector('#site-menu a[href="/#blog"]');
    if (active) link?.setAttribute('aria-current', 'location');
    else link?.removeAttribute('aria-current');

    // Preserve checkout and receipt destinations when an order is in progress.
    const login = document.querySelector('#site-menu a[href^="/masuk"]');
    if (!login) return;
    const next = new URL(login.href).searchParams.get('next');
    if (next && !next.startsWith('/#blog')) return;
    login.href = active ? '/masuk?' + new URLSearchParams({ next: '/#' + target.id }) : '/masuk';
  }

  observeHeader();
  syncJournal();
  window.addEventListener('hashchange', syncJournal);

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

  // Keep the live storefront form when following section links, even
  // when a shortcut or sign-in added a query string to the URL.
  document.addEventListener('click', event => {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    const link = event.target.closest('a[href^="/#"], a[href^="#blog"]');
    if (!link || !document.getElementById('blog')) return;
    if (!link.hash.startsWith('#blog') && document.querySelector('[data-order-received]')) return;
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
    const alert = ctx.response.status >= 400 && main.querySelector('[role="alert"]');
    if (ctx.request.form?.id === "edit-cart" && ctx.response.status === 200) return;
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
