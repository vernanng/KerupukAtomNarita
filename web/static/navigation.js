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
  let preservedScrollY = null;
  let nativeSubmissions = new WeakSet();
  let activeOrderToken = 0;
  let activeOrderId = '';
  let dashboardRefreshToken = 0;
  let nextSubmitToken = 0;
  let deferredNavToken = 0;
  let isDeferringNav = false;
  let isDeferringSubmit = false;
  let orderFailureSeq = 0;
  let authFailureSeq = 0;
  let latestOrderFailureKey = '';
  const CONSOLE_NOTICES_KEY = 'naritaAdminConsoleNotices';
  const PENDING_FULFILL_KEY = 'naritaAdminPendingFulfill';
  const PENDING_SIGNOUT_KEY = 'naritaAdminPendingSignOut';
  const consoleNotices = new Map();
  const inFlightOrderNotices = new Map();
  const htmxFulfillMeta = new WeakMap();
  let pendingHtmxFulfill = null;
  const pendingOrderSubmits = new Map();
  const pendingOrderWrites = new Map();
  const boundInboxLogs = new WeakSet();
  const boundInboxShells = new WeakSet();
  let waInboxPollCleanup = null;

  function persistConsoleNotices() {
    try {
      const merged = new Map();
      for (const [key, item] of consoleNotices) {
        if (!key.startsWith('order-') || item.authOnly) continue;
        merged.set(key, {
          message: item.message,
          actionHref: item.actionHref || '',
          actionLabel: item.actionLabel || '',
          verifyHref: item.verifyHref || '',
          verifyMessage: item.verifyMessage || '',
        });
      }
      for (const item of inFlightOrderNotices.values()) {
        if (!item?.key || merged.has(item.key)) continue;
        merged.set(item.key, {
          message: item.message,
          actionHref: item.actionHref || '',
          actionLabel: item.actionLabel || '',
          verifyHref: item.verifyHref || '',
          verifyMessage: item.verifyMessage || '',
        });
      }
      const items = Array.from(merged.entries());
      if (items.length) sessionStorage.setItem(CONSOLE_NOTICES_KEY, JSON.stringify(items));
      else sessionStorage.removeItem(CONSOLE_NOTICES_KEY);
    } catch {
      // Ignore storage unavailability (private browsing or restricted iframes).
    }
  }

  function hydrateConsoleNotices() {
    if (!/^\/admin(?:\/|$)/.test(location.pathname)) return;
    try {
      const raw = sessionStorage.getItem(CONSOLE_NOTICES_KEY);
      if (raw) {
        const items = JSON.parse(raw);
        if (Array.isArray(items)) {
          for (const entry of items) {
            if (!Array.isArray(entry) || typeof entry[0] !== 'string' || !entry[0].startsWith('order-') || !entry[1]?.message) continue;
            if (!consoleNotices.has(entry[0])) {
              consoleNotices.set(entry[0], {
                message: String(entry[1].message),
                actionHref: String(entry[1].actionHref || ''),
                actionLabel: String(entry[1].actionLabel || ''),
                verifyHref: String(entry[1].verifyHref || ''),
                verifyMessage: String(entry[1].verifyMessage || ''),
                staleRefresh: false,
              });
            }
          }
        }
      }
      const pendingRaw = sessionStorage.getItem(PENDING_FULFILL_KEY);
      if (pendingRaw) {
        sessionStorage.removeItem(PENDING_FULFILL_KEY);
        if (location.pathname === '/admin/orders') {
          const pending = JSON.parse(pendingRaw);
          if (pending?.orderId && /^\d+$/.test(String(pending.orderId))) {
            const ticket = document.querySelector(`.ticket[aria-labelledby="pesanan-${pending.orderId}"]`);
            const expectedSelector = expectedSelectorForAction(String(pending.action || ''));
            if (ticket && (!expectedSelector || ticket.querySelector(expectedSelector))) {
              deleteConsoleNotice('order-' + pending.orderId);
            }
          }
        }
      }
    } catch {
      // Ignore malformed storage entries.
    }
  }

  function clearConsoleNotices() {
    consoleNotices.clear();
    inFlightOrderNotices.clear();
    try {
      sessionStorage.removeItem(CONSOLE_NOTICES_KEY);
      sessionStorage.removeItem(PENDING_FULFILL_KEY);
      sessionStorage.removeItem(PENDING_SIGNOUT_KEY);
    } catch {}
  }

  function deleteConsoleNotice(key) {
    if (!consoleNotices.delete(key)) return;
    persistConsoleNotices();
  }

  function reconcileAuthenticatedNotices({ upgradeSignIn = false, maxAuthSeq = Infinity } = {}) {
    let changed = false;
    for (const [key, item] of consoleNotices) {
      if ((item.authSeq || 0) > maxAuthSeq) continue;
      if (item.authOnly) {
        consoleNotices.delete(key);
        changed = true;
        continue;
      }
      if (upgradeSignIn && item.verifyHref && item.actionLabel === 'Sign in') {
        item.actionHref = item.verifyHref;
        item.actionLabel = 'Inspect order';
        if (item.verifyMessage) item.message = item.verifyMessage;
        changed = true;
      }
    }
    if (changed) persistConsoleNotices();
  }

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
      if (input.dataset.maxBytes && window.TextEncoder) {
        const encoder = new TextEncoder();
        const validate = () => {
          const value = input.value;
          const minimum = input.minLength;
          const limit = Number(input.dataset.maxBytes);
          let message = '';
          if (encoder.encode(value).length > limit) {
            message = english ? `Password exceeds ${limit} bytes.` : `Kata sandi terlalu panjang. Gunakan maksimal ${limit} byte.`;
          } else if (value && minimum > 0 && Array.from(value).length < minimum) {
            message = english ? `Use at least ${minimum} characters.` : `Gunakan kata sandi minimal ${minimum} karakter.`;
          }
          input.setCustomValidity(message);
        };
        input.addEventListener('input', validate);
        input.addEventListener('change', validate);
      }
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

    function parseHalfKgValue(raw, minRaw, maxRaw) {
      const normalized = raw.trim().replace(',', '.');
      if (normalized === '') return { valid: false, empty: true, halfKg: 0 };
      if (!/^\d+(?:\.[05])?$/.test(normalized)) return { valid: false, empty: false, halfKg: 0 };
      const n = Number(normalized);
      const minHalf = Math.round(Number(minRaw || '0') * 2);
      const maxHalf = Math.round(Number(maxRaw || '4294967295') * 2);
      const halfKg = Math.round(n * 2);
      if (!Number.isFinite(halfKg) || halfKg < minHalf || halfKg > maxHalf) {
        return { valid: false, empty: false, halfKg: 0 };
      }
      return { valid: true, empty: false, halfKg };
    }

    function readHalfKg(input) {
      if (input.validity && input.validity.badInput) {
        return { valid: false, empty: false, halfKg: 0 };
      }
      const parsed = parseHalfKgValue(input.value, input.min, input.max);
      if (parsed.valid && !Number.isFinite(input.valueAsNumber)) {
        return { valid: false, empty: false, halfKg: 0 };
      }
      return parsed;
    }

    function formatHalfKg(halfKg) {
      const whole = Math.floor(halfKg / 2);
      return halfKg % 2 === 0 ? String(whole) : whole + '.5';
    }

    function syncStockSummary() {
      let totalHalfKg = 0;
      let hasInvalid = false;
      let dirty = false;
      for (const input of inputs) {
        const parsed = readHalfKg(input);
        const prevParsed = parseHalfKgValue(input.dataset.previous || '0', '0', input.max);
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
        const halfKg = parsed.halfKg;
        totalHalfKg += halfKg;
        if (!prevParsed.valid || halfKg !== prevParsed.halfKg) {
          dirty = true;
        }
        if (badge) {
          if (halfKg === 0) {
            badge.dataset.status = 'sold-out';
            badge.textContent = 'Sold out';
          } else if (halfKg <= 10) {
            badge.dataset.status = 'low-stock';
            badge.textContent = 'Low stock';
          } else {
            badge.dataset.status = 'in-stock';
            badge.textContent = 'In stock';
          }
        }
      }
      if (totalOut) totalOut.textContent = hasInvalid ? '—' : formatHalfKg(totalHalfKg);
      if (dirtyBadge) dirtyBadge.hidden = !dirty;
    }

    for (const button of form.querySelectorAll('[data-stock-step][hidden]')) {
      button.hidden = false;
      button.addEventListener('click', () => {
        const input = button.closest('.stock-control')?.querySelector('input[type="number"]');
        if (!input) return;
        const parsed = readHalfKg(input);
        if (!parsed.valid && !parsed.empty) return;
        const stepHalf = Math.round(Number.parseFloat(button.dataset.stockStep || '0') * 2);
        const minHalf = Math.round(Number(input.min || '0') * 2);
        const maxHalf = Math.round(Number(input.max || '4294967295') * 2);
        const base = parsed.valid ? parsed.halfKg : 0;
        input.value = formatHalfKg(Math.min(maxHalf, Math.max(minHalf, base + stepHalf)));
        syncStockSummary();
      });
    }
    for (const input of inputs) {
      input.addEventListener('input', syncStockSummary);
    }
    syncStockSummary();
  }

  function scrollInboxThreadToBottom(logEl) {
    if (!logEl) return;
    logEl.scrollTop = logEl.scrollHeight;
  }

  function setupWhatsAppInboxPolling() {
    if (waInboxPollCleanup) {
      waInboxPollCleanup();
      waInboxPollCleanup = null;
    }
    const shellEl = document.querySelector('.wa-inbox-shell[data-wa-inbox-poll]');
    if (!shellEl) return;
    const pollUrl = shellEl.dataset.waInboxPoll;
    if (!pollUrl) return;

    const pill = shellEl.querySelector('[data-wa-poll-status]');
    if (pill) pill.hidden = false;

    const initialLog = shellEl.querySelector('.wa-thread-log');
    if (initialLog && !CSS.supports('scroll-initial-target', 'nearest')) {
      scrollInboxThreadToBottom(initialLog);
    }

    let inFlight = false;
    let ackInFlight = false;
    let disposed = false;

    async function acknowledgeDisplayedThread() {
      if (ackInFlight || disposed || document.visibilityState !== 'visible' || !shellEl.isConnected) return;
      const threadEl = document.getElementById('wa-inbox-thread-live');
      if (!threadEl) return;
      if (Array.from(threadEl.querySelectorAll('audio, video')).some(m => !m.paused)) return;
      const logEl = threadEl.querySelector('.wa-thread-log');
      if (logEl && logEl.scrollHeight - logEl.scrollTop - logEl.clientHeight >= 48) return;
      const unread = Number(threadEl.dataset.waUnread);
      const seenMsgId = Number(threadEl.dataset.waLatestMsgId);
      if (!unread || !seenMsgId || !threadEl.dataset.waPhone || !threadEl.dataset.waFormToken) return;

      ackInFlight = true;
      try {
        const res = await fetch('/admin/whatsapp/inbox/read', {
          method: 'POST',
          credentials: 'same-origin',
          body: new URLSearchParams({
            form_token: threadEl.dataset.waFormToken,
            phone: threadEl.dataset.waPhone,
            local_only: '1',
            seen_msg_id: String(seenMsgId)
          })
        });
        if (res.ok && threadEl.isConnected && Number(threadEl.dataset.waLatestMsgId) === seenMsgId) {
          threadEl.dataset.waUnread = '0';
        }
      } catch {
        // Retry on next poll while threadEl still carries unread > 0.
      } finally {
        ackInFlight = false;
      }
    }

    function bindThreadScrollAck() {
      const logEl = shellEl.querySelector('.wa-thread-log');
      if (!logEl || boundInboxLogs.has(logEl)) return;
      boundInboxLogs.add(logEl);
      logEl.addEventListener('scroll', () => {
        if (logEl.scrollHeight - logEl.scrollTop - logEl.clientHeight < 48) {
          acknowledgeDisplayedThread();
        }
      }, { passive: true });
    }
    bindThreadScrollAck();

    async function refreshInbox() {
      if (disposed || inFlight || document.visibilityState !== 'visible' || !shellEl.isConnected) return;
      inFlight = true;
      try {
        const res = await fetch(pollUrl, {
          credentials: 'same-origin',
          cache: 'no-store',
          headers: { 'X-Narita-Poll': '1' }
        });
        if (!res.ok || res.redirected || disposed || !shellEl.isConnected) return;
        const html = await res.text();
        if (disposed || document.visibilityState !== 'visible' || !shellEl.isConnected) return;
        const doc = new DOMParser().parseFromString(html, 'text/html');
        if (!doc.querySelector('.wa-inbox-shell')) return;

        const fetchedPill = doc.querySelector('[data-wa-poll-status]');
        if (fetchedPill) fetchedPill.hidden = false;

        const currentLog = shellEl.querySelector('.wa-thread-log');
        const prevScrollTop = currentLog ? currentLog.scrollTop : 0;
        const wasNearBottom = !currentLog || (currentLog.scrollHeight - currentLog.scrollTop - currentLog.clientHeight < 48);
        let threadSwapped = false;

        for (const id of ['wa-inbox-workspace-tabs', 'wa-inbox-filter-tabs', 'wa-inbox-list-live', 'wa-inbox-thread-live', 'wa-inbox-window-live']) {
          const cur = document.getElementById(id);
          const next = doc.getElementById(id);
          if (!cur || !next) continue;
          if (id === 'wa-inbox-thread-live' && Array.from(cur.querySelectorAll('audio, video')).some(m => !m.paused)) {
            continue;
          }
          if (cur.innerHTML !== next.innerHTML) {
            for (const attr of Array.from(next.attributes)) {
              if (attr.name.startsWith('data-wa-')) cur.setAttribute(attr.name, attr.value);
            }
            cur.innerHTML = next.innerHTML;
            if (id === 'wa-inbox-thread-live') threadSwapped = true;
          }
        }

        const livePill = shellEl.querySelector('[data-wa-poll-status]');
        if (livePill) livePill.hidden = false;

        if (threadSwapped) {
          const updatedLog = shellEl.querySelector('.wa-thread-log');
          if (updatedLog) {
            if (wasNearBottom) scrollInboxThreadToBottom(updatedLog);
            else updatedLog.scrollTop = prevScrollTop;
          }
          bindThreadScrollAck();
          const threadEl = document.getElementById('wa-inbox-thread-live');
          if (threadEl && threadEl.dataset.waLatestMsgId) {
            for (const seenInput of shellEl.querySelectorAll('.wa-composer-wrap input[name="seen_msg_id"]')) {
              seenInput.value = threadEl.dataset.waLatestMsgId;
            }
          }
        }
        await acknowledgeDisplayedThread();
      } catch {
        // Ignore transient network errors; next 5s poll will retry.
      } finally {
        inFlight = false;
      }
    }

    const timer = window.setInterval(refreshInbox, 5000);
    const onVisibility = () => {
      if (document.visibilityState === 'visible') refreshInbox();
    };
    document.addEventListener('visibilitychange', onVisibility);
    waInboxPollCleanup = () => {
      disposed = true;
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }

  function formatUploadSize(bytes) {
    if (bytes >= 1024 * 1024) {
      return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
    }
    return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  }

  function setupWhatsAppInboxTools() {
    const shellEl = document.querySelector('.wa-inbox-shell');
    if (!shellEl || boundInboxShells.has(shellEl)) return;
    boundInboxShells.add(shellEl);

    const textarea = shellEl.querySelector('#inbox-reply-body');
    const fileInput = shellEl.querySelector('#inbox-reply-file');
    const fileChip = shellEl.querySelector('[data-wa-file-chip]');
    const fileNameOut = shellEl.querySelector('[data-wa-file-name]');
    const fileClear = shellEl.querySelector('[data-wa-file-clear]');
    const quoteBanner = shellEl.querySelector('[data-wa-quote-banner]');
    const quoteSender = shellEl.querySelector('[data-wa-quote-sender]');
    const quotePreview = shellEl.querySelector('[data-wa-quote-preview]');
    const quoteClear = shellEl.querySelector('[data-wa-quote-clear]');
    const replyToInputs = Array.from(shellEl.querySelectorAll('.wa-composer-wrap input[name="reply_to"]'));
    const templateSelect = shellEl.querySelector('[data-wa-template-select]');
    const templateLangInput = shellEl.querySelector('#wa-template-lang');

    function setQuoteTarget(id, sender, preview) {
      for (const input of replyToInputs) input.value = id;
      if (quoteSender) quoteSender.textContent = sender || '';
      if (quotePreview) quotePreview.textContent = preview || '';
      if (quoteBanner) quoteBanner.hidden = !id;
    }

    shellEl.addEventListener('click', event => {
      const quickBtn = event.target.closest('.wa-quick-chip[data-wa-insert-body]');
      if (quickBtn && textarea) {
        const snippet = quickBtn.dataset.waInsertBody || '';
        if (snippet) {
          const existing = textarea.value;
          const sep = existing.trim() === '' ? '' : (existing.endsWith('\n') ? '\n' : '\n\n');
          textarea.value = existing + sep + snippet;
          textarea.dispatchEvent(new Event('input', { bubbles: true }));
          textarea.focus();
          textarea.setSelectionRange(textarea.value.length, textarea.value.length);
        }
        return;
      }

      const quoteBtn = event.target.closest('.wa-quote-btn[data-wa-reply-to]');
      if (quoteBtn) {
        event.preventDefault();
        setQuoteTarget(
          quoteBtn.dataset.waReplyTo || '',
          quoteBtn.dataset.waReplySender || '',
          quoteBtn.dataset.waReplyPreview || ''
        );
        if (textarea) textarea.focus();
      }
    });

    if (quoteClear) {
      quoteClear.addEventListener('click', () => {
        setQuoteTarget('', '', '');
      });
    }

    function syncSelectedFile() {
      if (!fileInput || !fileChip || !fileNameOut) return;
      const file = fileInput.files && fileInput.files[0];
      if (!file) {
        fileInput.setCustomValidity('');
        fileChip.hidden = true;
        fileNameOut.textContent = '';
        return;
      }
      const isPDF = file.type === 'application/pdf' || file.name.toLowerCase().endsWith('.pdf');
      const maxBytes = isPDF ? 10 * 1024 * 1024 : 5 * 1024 * 1024;
      if (file.size > maxBytes) {
        const msg = isPDF ? 'PDF files must be 10 MB or smaller.' : 'Images must be 5 MB or smaller.';
        fileInput.setCustomValidity(msg);
        fileNameOut.textContent = `${file.name} (${formatUploadSize(file.size)}) — ${msg}`;
      } else {
        fileInput.setCustomValidity('');
        fileNameOut.textContent = `${file.name} (${formatUploadSize(file.size)})`;
      }
      fileChip.hidden = false;
    }

    if (fileInput) {
      fileInput.addEventListener('change', syncSelectedFile);
    }
    if (fileClear && fileInput) {
      fileClear.addEventListener('click', () => {
        fileInput.value = '';
        syncSelectedFile();
      });
    }

    if (textarea) {
      textarea.addEventListener('keydown', event => {
        if ((event.ctrlKey || event.metaKey) && event.key === 'Enter' && !event.isComposing) {
          event.preventDefault();
          textarea.form?.requestSubmit();
        }
      });
    }

    if (templateSelect && templateLangInput) {
      const syncTemplateLang = () => {
        const opt = templateSelect.selectedOptions && templateSelect.selectedOptions[0];
        if (opt && opt.dataset.lang) {
          templateLangInput.value = opt.dataset.lang;
        }
      };
      templateSelect.addEventListener('change', syncTemplateLang);
      if (!templateLangInput.value) syncTemplateLang();
    }
  }

  function syncPage({ clearAuth = false } = {}) {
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
    setupOrderPopup();
    setupWhatsAppInboxPolling();
    setupWhatsAppInboxTools();
    syncConsoleNoticesForCurrentRoute({ clearAuth });
  }

  function syncConsoleNoticesForCurrentRoute({ clearAuth = false } = {}) {
    if (location.pathname === '/masuk') {
      reconcileAuthenticatedNotices({ upgradeSignIn: false });
      return;
    }
    if (!/^\/admin(?:\/|$)/.test(location.pathname)) return;
    hydrateConsoleNotices();
    if (clearAuth) reconcileAuthenticatedNotices({ upgradeSignIn: Boolean(document.querySelector('.owner-masthead')) });
    deleteConsoleNotice('refresh');
    const selected = location.pathname === '/admin/orders'
      ? (new URLSearchParams(location.search).get('pesanan') || '')
      : '';
    const selectedKey = selected ? 'order-' + selected : '';
    const focusKey = (selectedKey && consoleNotices.has(selectedKey))
      ? selectedKey
      : ((!selectedKey && !anchorTarget() && Array.from(consoleNotices.keys()).find(k => k.startsWith('order-'))) || '');
    renderConsoleNotices({ focusKey, skipInspectFor: selectedKey });
    if (selectedKey) deleteConsoleNotice(selectedKey);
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
  setupOrderPopup();
  setupWhatsAppInboxPolling();
  setupWhatsAppInboxTools();
  try {
    if (sessionStorage.getItem(PENDING_SIGNOUT_KEY)) {
      sessionStorage.removeItem(PENDING_SIGNOUT_KEY);
      if (!/^\/admin(?:\/|$)/.test(location.pathname) && !document.querySelector('.owner-masthead')) {
        clearConsoleNotices();
      }
    }
  } catch {}
  syncConsoleNoticesForCurrentRoute({ clearAuth: Boolean(document.querySelector('.owner-masthead')) });
  window.addEventListener('hashchange', syncNavigation);

  function isDialogElement(el) {
    return typeof HTMLDialogElement === 'function' &&
      'showModal' in HTMLDialogElement.prototype &&
      el instanceof HTMLDialogElement;
  }

  function isAuthError(res, finalPath) {
    return res.status === 401 || res.status === 403 || finalPath === '/masuk';
  }

  // Each background operation needs its own HTMX queue, independent of navigation.
  async function backgroundRequest(url, { body, headers, redirect, timeout = 30000 } = {}) {
    const source = document.createElement('span');
    source.hidden = true;
    document.body.append(source);
    let result;
    source.addEventListener('htmx:config:request', event => {
      const request = event.detail.ctx.request;
      if (body) request.body = body;
      if (redirect) request.redirect = redirect;
      request.timeout = timeout;
    });
    source.addEventListener('htmx:after:request', event => {
      // Validate tickets and receipts before changing the screen.
      event.preventDefault();
      const { response, text } = event.detail.ctx;
      result = { res: response.raw, text };
    });
    try {
      await window.htmx.ajax(body ? 'POST' : 'GET', url, { source, headers, swap: 'none' });
      if (!result) throw new Error('Request interrupted');
      return result;
    } finally {
      source.remove();
    }
  }
  window.naritaRequest = backgroundRequest;

  function currentOpenOrderPopup(orderId) {
    const curDialog = document.getElementById('order-popup');
    const curBody = document.getElementById('order-popup-body');
    if (!isDialogElement(curDialog) || !curDialog.open || activeOrderId !== orderId || !curBody) return null;
    return { dialog: curDialog, body: curBody };
  }

  function renderAuthAlert(bodyEl, msg, nextRoute) {
    const alert = document.createElement('p');
    alert.setAttribute('role', 'alert');
    alert.tabIndex = -1;
    alert.textContent = msg + ' ';
    const loginLink = document.createElement('a');
    loginLink.href = '/masuk?next=' + encodeURIComponent(nextRoute);
    loginLink.textContent = 'Sign in';
    alert.append(loginLink);
    bodyEl.replaceChildren(alert);
    alert.focus();
    alert.scrollIntoView({ block: 'nearest' });
  }

  function expectedSelectorForAction(action) {
    switch (action) {
      case 'pickup_ready': return '.ticket-actions [data-status="ready"]';
      case 'dispatched': return '.ticket-actions [data-status="dispatched"]';
      case 'pickup_paid':
      case 'pickup_collected': return '.ticket-actions [data-status="paid"]';
      case 'pickup_cancel': return '[data-status="cancelled"]';
      default: return '';
    }
  }

  function renderTicketInto(bodyEl, html, url, token, notice = '', statusText = '') {
    if (token !== activeOrderToken || !bodyEl?.isConnected) return true;
    const doc = new DOMParser().parseFromString(html, 'text/html');
    const ticket = doc.querySelector('.ticket');
    if (!ticket) return false;
    const imported = document.importNode(ticket, true);
    const isPending = Boolean(activeOrderId && pendingOrderSubmits.has(activeOrderId));
    for (const f of imported.querySelectorAll('form')) {
      f.setAttribute('hx-boost', 'false');
      if (isPending) f.setAttribute('aria-busy', 'true');
    }
    if (isPending) {
      for (const btn of imported.querySelectorAll('form button')) btn.disabled = true;
    }
    if (notice) {
      const alert = document.createElement('p');
      alert.setAttribute('role', 'alert');
      alert.tabIndex = -1;
      alert.textContent = notice;
      bodyEl.replaceChildren(alert, imported);
      alert.focus();
      alert.scrollIntoView({ block: 'nearest' });
    } else if (isPending) {
      const pendingNote = document.createElement('p');
      pendingNote.setAttribute('role', 'status');
      pendingNote.textContent = 'Updating order…';
      bodyEl.replaceChildren(pendingNote, imported);
    } else if (statusText) {
      const statusNote = document.createElement('p');
      statusNote.setAttribute('role', 'status');
      statusNote.tabIndex = -1;
      statusNote.textContent = statusText;
      bodyEl.replaceChildren(statusNote, imported);
      statusNote.focus();
      statusNote.scrollIntoView({ block: 'nearest' });
    } else {
      bodyEl.replaceChildren(imported);
    }
    return true;
  }

  async function loadOrderTicket(bodyEl, url, token, { notice = '', statusText = '' } = {}) {
    try {
      const { res, text } = await backgroundRequest(url);
      if (token !== activeOrderToken || !bodyEl?.isConnected) return false;
      const finalPath = new URL(res.url || url, location.href).pathname;
      if (isAuthError(res, finalPath)) {
        renderAuthAlert(bodyEl, notice || 'Your admin access is unavailable or your session expired.', location.pathname + location.search);
        return false;
      }
      if (!res.ok) throw new Error('HTTP ' + res.status);
      if (!renderTicketInto(bodyEl, text, url, token, notice, statusText)) {
        throw new Error('Missing ticket');
      }
      return true;
    } catch {
      if (token !== activeOrderToken || !bodyEl?.isConnected) return false;
      const alert = document.createElement('p');
      alert.setAttribute('role', 'alert');
      alert.tabIndex = -1;
      alert.textContent = notice ? notice + ' ' : 'Could not load order details. ';
      const fallback = document.createElement('a');
      fallback.href = url;
      fallback.textContent = 'Open order page';
      alert.append(fallback);
      bodyEl.replaceChildren(alert);
      alert.focus();
      alert.scrollIntoView({ block: 'nearest' });
      return false;
    }
  }

  async function reloadLiveTicketWithNotice(orderId, orderHref, noticeMsg) {
    const orderNoticeKey = 'order-' + orderId;
    const consoleMsg = noticeMsg.includes('#' + orderId) ? noticeMsg : `Order #${orderId}: ${noticeMsg}`;
    showConsoleNotice(orderNoticeKey, consoleMsg, orderHref, 'Inspect order');
    const livePopup = currentOpenOrderPopup(orderId);
    if (!livePopup) return;
    const liveToken = ++activeOrderToken;
    const loaded = await loadOrderTicket(livePopup.body, orderHref, liveToken, { notice: noticeMsg });
    if (loaded && currentOpenOrderPopup(orderId)) {
      deleteConsoleNotice(orderNoticeKey);
      renderConsoleNotices();
    }
  }

  function restoreQueueFocus(preferredOrderId = '', preferredTabHref = '') {
    const openDialog = document.getElementById('order-popup');
    if (isDialogElement(openDialog) && openDialog.open) return;
    const queue = document.getElementById('needs-attention');
    if (!queue) return;
    let target = null;
    if (preferredTabHref) {
      target = Array.from(queue.querySelectorAll('.desk-tabs a')).find(a => a.getAttribute('href') === preferredTabHref) || null;
    }
    if (!target && /^\d+$/.test(String(preferredOrderId || ''))) {
      target = queue.querySelector(`a[data-order-popup="${preferredOrderId}"]`);
    }
    if (!target) {
      target = queue.querySelector('.desk-tabs [aria-current="page"]') || queue.querySelector('h2');
    }
    if (!target) return;
    if (target.tagName === 'H2' && target.tabIndex < 0 && !target.hasAttribute('tabindex')) target.tabIndex = -1;
    target.focus({ preventScroll: true });
  }

  function renderConsoleNotices({ focusKey = '', skipInspectFor = '' } = {}) {
    if (!/^\/admin(?:\/|$)/.test(location.pathname)) return;
    const root = document.getElementById('konten-utama');
    const queue = document.getElementById('needs-attention');
    const host = queue || root;
    if (!root || !host) return;
    for (const old of root.querySelectorAll('[data-console-notice]')) old.remove();
    if (!consoleNotices.size) return;

    const anchor = queue ? queue.querySelector(':scope > header') : null;
    let insertAfter = anchor;
    let focusTarget = null;
    for (const [key, item] of consoleNotices) {
      const notice = document.createElement('p');
      notice.className = 'navigation-error';
      notice.setAttribute('role', 'alert');
      notice.tabIndex = -1;
      notice.dataset.consoleNotice = 'true';
      notice.dataset.noticeKey = key;
      if (item.staleRefresh) notice.dataset.refreshStale = 'true';
      notice.textContent = item.message;
      const isSelectedOrder = Boolean(skipInspectFor && key === skipInspectFor);
      const omitLink = Boolean(isSelectedOrder && item.actionLabel === 'Inspect order');
      const hasLink = !omitLink && Boolean(item.actionHref && item.actionLabel);
      if (hasLink) {
        const link = document.createElement('a');
        link.href = item.actionHref;
        link.textContent = item.actionLabel;
        notice.append(' ', link);
      }
      const selectedId = isSelectedOrder && key.startsWith('order-') ? key.slice('order-'.length) : '';
      const ticketHead = /^\d+$/.test(selectedId)
        ? root.querySelector(`.ticket[aria-labelledby="pesanan-${selectedId}"] > .ticket-head`)
        : null;
      if (ticketHead) {
        ticketHead.after(notice);
      } else if (insertAfter) {
        insertAfter.after(notice);
        insertAfter = notice;
      } else {
        host.prepend(notice);
        insertAfter = notice;
      }
      if (hasLink) window.htmx?.process(notice);
      if (focusKey && key === focusKey) focusTarget = notice;
    }
    const openDialog = document.getElementById('order-popup');
    if (focusTarget && !(isDialogElement(openDialog) && openDialog.open)) {
      focusTarget.focus({ preventScroll: true });
      focusTarget.scrollIntoView({ block: 'nearest' });
    }
  }

  function showConsoleNotice(key, message, actionHref, actionLabel, { staleRefresh = false, authOnly = false, verifyHref = '', verifyMessage = '' } = {}) {
    if (!/^\/admin(?:\/|$)/.test(location.pathname)) return;
    const authSeq = (authOnly || actionLabel === 'Sign in') ? ++authFailureSeq : 0;
    consoleNotices.set(key, { message, actionHref, actionLabel, staleRefresh, authOnly, authSeq, verifyHref, verifyMessage });
    persistConsoleNotices();
    if (key.startsWith('order-')) {
      orderFailureSeq++;
      latestOrderFailureKey = key;
    }
    renderConsoleNotices({ focusKey: key });
  }

  async function refreshAdminConsoleInBackground({ confirmed = true } = {}) {
    const expectedDashboard = document.getElementById('owner-orders');
    const expectedRoute = location.pathname + location.search;
    if (!expectedDashboard || location.pathname !== '/admin') return;
    const refreshToken = ++dashboardRefreshToken;
    const refreshAuthSeq = authFailureSeq;
    const isCurrent = () => refreshToken === dashboardRefreshToken && expectedDashboard.isConnected && (location.pathname + location.search) === expectedRoute;
    const failureMsg = confirmed
      ? 'Order updated, but the dashboard could not refresh automatically.'
      : 'The dashboard could not refresh automatically. Check the latest order status before trying again.';
    try {
      const { res, text } = await backgroundRequest(expectedRoute, {
        headers: { 'Narita-Fragment': 'owner-orders', 'Narita-Account': expectedDashboard.dataset.account }
      });
      if (!isCurrent()) return;
      const finalPath = new URL(res.url || expectedRoute, location.href).pathname;
      if (!res.ok || finalPath !== '/admin') {
        if (isAuthError(res, finalPath)) {
          showConsoleNotice('refresh', 'Your admin session expired. Sign in again to refresh the dashboard.', '/masuk?next=' + encodeURIComponent(expectedRoute), 'Sign in', { staleRefresh: true, authOnly: true });
        } else {
          showConsoleNotice('refresh', failureMsg, expectedRoute, 'Refresh dashboard', { staleRefresh: true });
        }
        return;
      }
      const doc = new DOMParser().parseFromString(text, 'text/html');
      if (!isCurrent()) return;
      if (doc.getElementById('owner-orders')?.dataset.account !== expectedDashboard.dataset.account) {
        throw new Error('Dashboard account changed');
      }
      const nextKpis = doc.querySelector('.admin-kpis');
      const nextQueue = doc.getElementById('needs-attention');
      const nextSide = doc.querySelector('.admin-side-stack');
      if (!nextKpis || !nextQueue || !nextSide) {
        showConsoleNotice('refresh', failureMsg, expectedRoute, 'Refresh dashboard', { staleRefresh: true });
        return;
      }
      const curKpis = expectedDashboard.querySelector('.admin-kpis');
      const curQueue = expectedDashboard.querySelector('#needs-attention');
      const curSide = expectedDashboard.querySelector('.admin-side-stack');
      const activeEl = document.activeElement;
      const focusedNoticeKey = activeEl?.closest?.('[data-console-notice]')?.dataset.noticeKey || '';
      const focusedInQueue = Boolean(curQueue && activeEl && curQueue.contains(activeEl));
      const focusedOrderId = activeEl?.closest?.('a[data-order-popup]')?.dataset.orderPopup || '';
      const focusedTabHref = activeEl?.closest?.('.desk-tabs a')?.getAttribute('href') || '';
      const focusedKpiHref = (curKpis && activeEl && curKpis.contains(activeEl)) ? (activeEl.closest('a[href]')?.getAttribute('href') || '') : '';
      const focusedSideHref = (curSide && activeEl && curSide.contains(activeEl)) ? (activeEl.closest('a[href]')?.getAttribute('href') || '') : '';
      const replaceSection = (cur, next) => {
        if (!cur || !next) return null;
        const imported = document.importNode(next, true);
        cur.replaceWith(imported);
        window.htmx?.process(imported);
        return imported;
      };
      const nextKpisEl = replaceSection(curKpis, nextKpis);
      replaceSection(curQueue, nextQueue);
      const nextSideEl = replaceSection(curSide, nextSide);
      consoleNotices.delete('refresh');
      reconcileAuthenticatedNotices({ upgradeSignIn: true, maxAuthSeq: refreshAuthSeq });
      renderConsoleNotices({ focusKey: focusedNoticeKey });
      const openDialog = document.getElementById('order-popup');
      if (!(isDialogElement(openDialog) && openDialog.open) && (!focusedNoticeKey || !consoleNotices.has(focusedNoticeKey))) {
        if (focusedInQueue || focusedNoticeKey) {
          restoreQueueFocus(focusedOrderId, focusedTabHref);
        } else if (focusedKpiHref && nextKpisEl) {
          Array.from(nextKpisEl.querySelectorAll('a[href]')).find(a => a.getAttribute('href') === focusedKpiHref)?.focus({ preventScroll: true });
        } else if (focusedSideHref && nextSideEl) {
          Array.from(nextSideEl.querySelectorAll('a[href]')).find(a => a.getAttribute('href') === focusedSideHref)?.focus({ preventScroll: true });
        }
      }
    } catch {
      if (isCurrent()) showConsoleNotice('refresh', failureMsg, expectedRoute, 'Refresh dashboard', { staleRefresh: true });
    }
  }

  function setupOrderPopup() {
    const dialog = document.getElementById('order-popup');
    if (!isDialogElement(dialog) || dialog.dataset.popupReady === 'true') return;
    dialog.dataset.popupReady = 'true';
    if (!dialog.open) activeOrderId = '';

    const body = document.getElementById('order-popup-body');
    const fullLink = dialog.querySelector('[data-order-popup-full]');

    dialog.addEventListener('close', () => {
      if (dialog.open) return;
      const closedOrderId = activeOrderId;
      activeOrderToken++;
      activeOrderId = '';
      dialog.returnValue = '';
      const orderKey = closedOrderId ? 'order-' + closedOrderId : '';
      const focusKey = (orderKey && consoleNotices.has(orderKey))
        ? orderKey
        : Array.from(consoleNotices.keys()).reverse().find(k => k.startsWith('order-')) ||
          (consoleNotices.has('refresh') ? 'refresh' : '');
      if (focusKey) {
        renderConsoleNotices({ focusKey });
        return;
      }
      if (!document.activeElement || document.activeElement === document.body || !document.activeElement.isConnected) {
        restoreQueueFocus(closedOrderId);
      }
    });

    if (fullLink) {
      fullLink.addEventListener('click', (event) => {
        if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        if (dialog.open) dialog.close();
      });
    }

    if (!('closedBy' in HTMLDialogElement.prototype)) {
      const outside = (e) => {
        const r = dialog.getBoundingClientRect();
        return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
      };
      let pressedOutside = false;
      dialog.addEventListener('pointerdown', (e) => { pressedOutside = outside(e); });
      dialog.addEventListener('pointerup', (e) => { if (pressedOutside && outside(e)) dialog.close(); });
    }

    body.addEventListener('submit', async (event) => {
      if (event.defaultPrevented) return;
      const form = event.target;
      if (!(form instanceof HTMLFormElement)) return;
      const actionAttr = form.getAttribute('action') || '';
      const actionURL = new URL(actionAttr, location.href);
      const match = /^\/admin\/orders\/(\d+)\/fulfill$/.exec(actionURL.pathname);
      if (!match) return;
      if (isDeferringSubmit) {
        event.preventDefault();
        event.stopPropagation();
        return;
      }
      event.preventDefault();
      event.stopPropagation();

      const token = activeOrderToken;
      const submittedOrderId = match[1];
      if (pendingOrderSubmits.has(submittedOrderId)) return;
      const submitToken = ++nextSubmitToken;
      const submittedOrderHref = fullLink ? fullLink.href : actionURL.href;
      const unconfirmedMsg = `Could not confirm whether Order #${submittedOrderId} was updated. Check the latest status before trying again.`;
      const params = new URLSearchParams(new FormData(form));
      if (event.submitter?.name) params.set(event.submitter.name, event.submitter.value);
      const submittedAction = params.get('action') || '';
      pendingOrderSubmits.set(submittedOrderId, submitToken);
      body.querySelector(':scope > [role="status"]')?.remove();
      body.querySelector(':scope > [role="alert"]')?.remove();

      const allForms = Array.from(body.querySelectorAll('form'));
      const allButtons = Array.from(body.querySelectorAll('form button'));
      for (const f of allForms) f.setAttribute('aria-busy', 'true');
      for (const btn of allButtons) btn.disabled = true;

      const clearSubmitLock = () => {
        if (pendingOrderSubmits.get(submittedOrderId) === submitToken) {
          pendingOrderSubmits.delete(submittedOrderId);
        }
      };

      inFlightOrderNotices.set(submitToken, {
        key: 'order-' + submittedOrderId,
        message: unconfirmedMsg,
        actionHref: submittedOrderHref,
        actionLabel: 'Inspect order',
      });
      persistConsoleNotices();
      const writePromise = backgroundRequest(actionURL.href, {
        headers: { 'Narita-Fragment': 'order-ticket' },
        body: params,
      });
      pendingOrderWrites.set(submitToken, writePromise);

      try {
        const { res, text } = await writePromise;
        pendingOrderWrites.delete(submitToken);
        inFlightOrderNotices.delete(submitToken);
        persistConsoleNotices();
        const finalPath = new URL(res.url || actionURL.href, location.href).pathname;
        clearSubmitLock();

        const livePopup = currentOpenOrderPopup(submittedOrderId);
        const orderNoticeKey = 'order-' + submittedOrderId;
        if (isAuthError(res, finalPath)) {
          const orderPath = new URL(submittedOrderHref, location.href);
          const verifyNext = orderPath.pathname + orderPath.search + orderPath.hash;
          const nextRoute = res.redirected ? verifyNext : (location.pathname + location.search);
          const msg = res.redirected
            ? `Your admin session expired, and Order #${submittedOrderId} may already have been updated. Sign in and verify its status before trying again.`
            : 'Your admin access is unavailable or your session expired. Sign in again to continue.';
          if (!livePopup || res.redirected) {
            showConsoleNotice(orderNoticeKey, msg, '/masuk?next=' + encodeURIComponent(nextRoute), 'Sign in', {
              authOnly: !res.redirected,
              verifyHref: res.redirected ? verifyNext : '',
              verifyMessage: res.redirected
                ? `Order #${submittedOrderId} may already have been updated before your session expired. Verify its status before trying again.`
                : '',
            });
          }
          if (livePopup) {
            ++activeOrderToken;
            renderAuthAlert(livePopup.body, msg, nextRoute);
          }
          return;
        }
        if (!res.redirected && res.status >= 400 && res.status < 500) {
          const msg = text.trim() || 'Could not update this order.';
          if (res.status === 409) {
            void refreshAdminConsoleInBackground({ confirmed: false });
            await reloadLiveTicketWithNotice(submittedOrderId, submittedOrderHref, msg);
            return;
          }
          if (livePopup && livePopup.body === body && token === activeOrderToken) {
            for (const f of allForms) f.removeAttribute('aria-busy');
            for (const btn of allButtons) btn.disabled = false;
            body.querySelector(':scope > [role="status"]')?.remove();
            let alert = body.querySelector(':scope > [role="alert"]');
            if (!alert) {
              alert = document.createElement('p');
              alert.setAttribute('role', 'alert');
              alert.tabIndex = -1;
              body.prepend(alert);
            }
            alert.textContent = msg;
            alert.focus();
            alert.scrollIntoView({ block: 'nearest' });
            return;
          }
          await reloadLiveTicketWithNotice(submittedOrderId, submittedOrderHref, msg);
          return;
        }
        if (res.ok && finalPath === '/admin/orders') {
          const doc = new DOMParser().parseFromString(text, 'text/html');
          const ticket = doc.querySelector(`.ticket[aria-labelledby="pesanan-${submittedOrderId}"]`);
          if (!ticket) throw new Error(unconfirmedMsg);
          const expectedSelector = expectedSelectorForAction(submittedAction);
          const applied = !expectedSelector || Boolean(ticket.querySelector(expectedSelector));
          if (!applied) {
            const changedMsg = `Order #${submittedOrderId} changed before completion. Review the current status before trying again.`;
            void refreshAdminConsoleInBackground({ confirmed: false });
            if (livePopup) {
              deleteConsoleNotice(orderNoticeKey);
              renderConsoleNotices();
              const liveToken = ++activeOrderToken;
              if (!renderTicketInto(livePopup.body, text, submittedOrderHref, liveToken, changedMsg)) {
                await reloadLiveTicketWithNotice(submittedOrderId, submittedOrderHref, changedMsg);
              }
            } else {
              showConsoleNotice(orderNoticeKey, changedMsg, submittedOrderHref, 'Inspect order');
            }
            return;
          }
          deleteConsoleNotice(orderNoticeKey);
          renderConsoleNotices();
          void refreshAdminConsoleInBackground();
          if (!livePopup) return;
          const liveToken = ++activeOrderToken;
          if (!renderTicketInto(livePopup.body, text, submittedOrderHref, liveToken, '', 'Order updated.')) {
            await loadOrderTicket(livePopup.body, submittedOrderHref, liveToken, { statusText: 'Order updated.' });
          }
          return;
        }
        throw new Error(unconfirmedMsg);
      } catch {
        pendingOrderWrites.delete(submitToken);
        inFlightOrderNotices.delete(submitToken);
        persistConsoleNotices();
        clearSubmitLock();
        void refreshAdminConsoleInBackground({ confirmed: false });
        await reloadLiveTicketWithNotice(submittedOrderId, submittedOrderHref, unconfirmedMsg);
      } finally {
        pendingOrderWrites.delete(submitToken);
        if (inFlightOrderNotices.delete(submitToken)) persistConsoleNotices();
        clearSubmitLock();
      }
    }, true);

    // Delegate row clicks inside #narita-navigation so background refreshes stay wired.
    const main = document.getElementById('konten-utama');
    if (main && main.dataset.popupDelegated !== 'true') {
      main.dataset.popupDelegated = 'true';
      main.addEventListener('click', (event) => {
        if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        const link = event.target.closest('a[data-order-popup]');
        if (!link) return;
        const currentDialog = document.getElementById('order-popup');
        if (!isDialogElement(currentDialog)) return;
        if (isDeferringSubmit) {
          event.preventDefault();
          event.stopPropagation();
          return;
        }
        event.preventDefault();
        event.stopPropagation();
        deferredNavToken++;
        if (isDeferringNav) {
          isDeferringNav = false;
          if (!request) status.textContent = '';
        }

        if (request) {
          if (!request.link) return;
          request.ctx.request.abort();
          request = null;
          status.textContent = '';
        }

        const token = ++activeOrderToken;
        const orderId = link.dataset.orderPopup;
        const reopenedId = String(orderId || '');
        activeOrderId = reopenedId;
        const currentTitle = document.getElementById('order-popup-title');
        const currentBody = document.getElementById('order-popup-body');
        const currentFull = currentDialog.querySelector('[data-order-popup-full]');
        if (currentTitle) currentTitle.textContent = 'Order #' + orderId;
        if (currentFull) currentFull.href = link.href;
        if (currentBody) {
          const loading = document.createElement('p');
          loading.className = 'admin-dialog-loading';
          loading.setAttribute('role', 'status');
          loading.textContent = 'Loading order…';
          currentBody.replaceChildren(loading);
        }
        currentDialog.showModal();
        const noticeKey = 'order-' + reopenedId;
        const existingNotice = (!pendingOrderSubmits.has(reopenedId) && consoleNotices.get(noticeKey)?.message) || '';
        void loadOrderTicket(currentBody, link.href, token, { notice: existingNotice }).then(loaded => {
          if (loaded && existingNotice && consoleNotices.get(noticeKey)?.message === existingNotice && currentOpenOrderPopup(reopenedId)) {
            deleteConsoleNotice(noticeKey);
            renderConsoleNotices();
          }
        });
      }, true);
    }
  }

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

  function deferUntilOrderWrites(onReady, { isSubmit = false } = {}) {
    if (isDeferringSubmit) return;
    const openDialog = document.getElementById('order-popup');
    if (isDialogElement(openDialog) && openDialog.open) openDialog.close();

    const navToken = ++deferredNavToken;
    status.textContent = page().lang === 'en' ? 'Finishing order update…' : 'Menyelesaikan pembaruan…';

    if (isSubmit) {
      isDeferringNav = false;
      isDeferringSubmit = true;
      (async () => {
        try {
          while (pendingOrderWrites.size > 0) {
            await Promise.allSettled(Array.from(pendingOrderWrites.values()));
          }
        } finally {
          isDeferringSubmit = false;
          if (!request && !isDeferringNav) status.textContent = '';
        }
        onReady();
      })();
      return;
    }

    isDeferringNav = true;
    const failureSeqAtStart = orderFailureSeq;
    (async () => {
      while (pendingOrderWrites.size > 0) {
        await Promise.allSettled(Array.from(pendingOrderWrites.values()));
        if (navToken !== deferredNavToken || isDeferringSubmit) return;
      }
      if (navToken !== deferredNavToken || isDeferringSubmit) return;
      isDeferringNav = false;
      if (!request) status.textContent = '';
      if (orderFailureSeq !== failureSeqAtStart) {
        renderConsoleNotices({ focusKey: latestOrderFailureKey });
        return;
      }
      onReady();
    })();
  }

  shell?.addEventListener('click', event => {
    if (!pendingOrderWrites.size && !isDeferringSubmit) return;
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    const link = event.target.closest?.('a[href]');
    if (!link || link.matches('[data-order-popup]') || link.hasAttribute('download')) return;
    if (link.target && link.target !== '_self') return;
    const unboosted = Boolean(link.closest('[hx-boost="false"], [hx-boost\\:inherited="false"]'));
    let url;
    try {
      url = new URL(link.href, location.href);
    } catch {
      return;
    }
    if (url.origin !== location.origin) return;

    event.preventDefault();
    event.stopPropagation();
    if (isDeferringSubmit) return;
    const targetHref = url.href;
    deferUntilOrderWrites(() => {
      if (unboosted) {
        location.assign(targetHref);
        return;
      }
      if (link.isConnected) {
        link.click();
        return;
      }
      const replacement = Array.from(shell.querySelectorAll('a[href]')).find(a => a.href === targetHref);
      if (replacement) {
        replacement.click();
        return;
      }
      if (window.htmx?.ajax) {
        window.htmx.ajax('GET', targetHref, { target: shell, select: '#narita-page', swap: 'innerHTML settle:0', push: targetHref });
        return;
      }
      location.assign(targetHref);
    });
  }, true);

  shell?.addEventListener('submit', event => {
    if ((!pendingOrderWrites.size && !isDeferringSubmit) || event.defaultPrevented) return;
    const form = event.target;
    if (!(form instanceof HTMLFormElement) || form.method === 'dialog' || form.closest('#order-popup-body')) return;

    const actionAttr = form.getAttribute('action') || '';
    const submitter = event.submitter || null;
    event.preventDefault();
    event.stopPropagation();
    if (isDeferringSubmit) return;
    deferUntilOrderWrites(() => {
      if (form.isConnected) {
        submitter && form.contains(submitter) ? form.requestSubmit(submitter) : form.requestSubmit();
        return;
      }
      const replacement = Array.from(shell.querySelectorAll('form')).find(f => f.getAttribute('action') === actionAttr);
      replacement?.requestSubmit();
    }, { isSubmit: true });
  }, true);

  async function fetchWithLayoutStyles(action, options) {
    const response = await fetch(action, options);
    if (response.headers.has('HX-Retarget') || !response.headers.get('Content-Type')?.startsWith('text/html') ||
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
    let error = container.querySelector(':scope > .navigation-error:not([data-console-notice])');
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
    link.closest('.site-menu[popover]')?.hidePopover?.();
    if (location.hash !== link.hash) location.hash = link.hash;
    target.tabIndex = -1;
    target.focus({ preventScroll: true });
    target.scrollIntoView();
  }, true);

  document.addEventListener('htmx:before:request', event => {
    const { ctx } = event.detail;
    if (ctx.target !== shell) return;
    if (isDeferringSubmit) {
      event.preventDefault();
      return;
    }
    if (ctx.request.form?.getAttribute('action') === '/keluar') {
      try { sessionStorage.setItem(PENDING_SIGNOUT_KEY, '1'); } catch {}
    }
    if (!ctx.request.form && !(ctx.sourceElement instanceof HTMLAnchorElement) && pendingHtmxFulfill?.postCtx?.hx?.location) {
      htmxFulfillMeta.set(ctx, {
        orderId: pendingHtmxFulfill.orderId,
        action: pendingHtmxFulfill.action,
      });
      pendingHtmxFulfill = null;
    } else if (ctx.request.form instanceof HTMLFormElement) {
      try {
        const formUrl = new URL(ctx.request.form.getAttribute('action') || '', location.href);
        const fulfillMatch = /^\/admin\/orders\/(\d+)\/fulfill$/.exec(formUrl.pathname);
        if (fulfillMatch) {
          const actionVal = ctx.request.submitter?.value || (new FormData(ctx.request.form).get('action') || '');
          const fulfillMeta = { orderId: fulfillMatch[1], action: String(actionVal) };
          htmxFulfillMeta.set(ctx, fulfillMeta);
          pendingHtmxFulfill = { ...fulfillMeta, postCtx: ctx };
          try { sessionStorage.setItem(PENDING_FULFILL_KEY, JSON.stringify(fulfillMeta)); } catch {}
        }
      } catch {}
    }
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
    deferredNavToken++;
    isDeferringNav = false;
    // Only request a fragment when the current screen can accept it. A normal
    // page response still uses the inherited shell target after a redirect.
    const { form, submitter, headers } = ctx.request;
    const orders = link && sourceElement.pathname === location.pathname && sourceElement.closest('[data-account]');
    if (orders && !document.getElementById('auth-alert')) {
      headers['Narita-Fragment'] = orders.id;
      headers['Narita-Account'] = orders.dataset.account;
      ctx.fragmentTarget = orders;
    } else if (form?.matches('.stock-form')) {
      headers['Narita-Fragment'] = 'stock';
      ctx.fragmentTarget = form.closest('main');
    } else if (form?.id === 'edit-cart' && (submitter?.value === 'update' || submitter?.value.includes(':'))) {
      headers['Narita-Fragment'] = form.elements.namedItem('step').value;
      headers['Narita-Account'] = form.elements.namedItem('account').value;
      ctx.fragmentTarget = form.closest('main');
    }
    request = { ctx, link };
    ctx.fetch = fetchWithLayoutStyles;
    for (const error of shell.querySelectorAll('.navigation-error:not([data-console-notice])')) error.remove();
    const openMenu = sourceElement.closest('.site-menu[popover]');
    if (openMenu?.hidePopover && openMenu.matches(':popover-open')) openMenu.hidePopover();
    const openDialog = sourceElement.closest('dialog[open]');
    if (isDialogElement(openDialog)) openDialog.close();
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
    if (ctx.target !== shell && request?.ctx !== ctx) return;
    if (pendingHtmxFulfill?.postCtx === ctx) {
      pendingHtmxFulfill = null;
      if (!ctx.hx?.redirect) {
        try { sessionStorage.removeItem(PENDING_FULFILL_KEY); } catch {}
      }
    }
    if (ctx.request.form?.getAttribute('action') === '/keluar') {
      try { sessionStorage.removeItem(PENDING_SIGNOUT_KEY); } catch {}
    }
    ctx.request.form?.removeAttribute('aria-busy');
    if (request?.ctx !== ctx) return;
    request = null;
    status.textContent = '';
  });

  // Re-fetch shopper history from Go without caching private HTML or
  // replacing this tab's JS context. Leave account and admin history alone.
  let renderedShopperURL = location.href;
  function shopperPath(path) {
    return /^\/(?:produk\/[^/]+|blog(?:\/[^/]+)?|pesan(?:\/keranjang)?|grosir)?$/.test(path);
  }

  document.addEventListener('htmx:before:history:restore', event => {
    const dest = new URL(event.detail.path, location.href);
    if (dest.origin !== location.origin || !shopperPath(dest.pathname) ||
        !shopperPath(new URL(renderedShopperURL).pathname) ||
        !shell.querySelector('.masthead:not(.owner-masthead)')) return;
    // Rapid Back/Forward can overtake an earlier history fetch.
    if (request && request.ctx.request.method !== 'GET') return;
    if (request) {
      request.ctx.superseded = true;
      request.ctx.request.abort();
      request = null;
    }
    event.preventDefault();
    const controller = new AbortController();
    window.htmx.ajax('GET', dest.href, {
      target: shell, select: '#narita-page', swap: 'innerHTML settle:0', push: false,
      request: {
        headers: {'HX-History-Restore-Request': 'true'},
        signal: controller.signal, abort: () => controller.abort()
      }
    });
  });

  document.addEventListener('htmx:before:swap', event => {
    const { ctx, tasks } = event.detail;
    if (ctx.superseded) {
      event.preventDefault();
      return;
    }
    if (ctx.target !== shell && request?.ctx !== ctx) return;
    const type = ctx.response.headers.get('Content-Type') || '';
    const hasPage = type.startsWith('text/html') && tasks.some(task =>
      task.target === shell && task.fragment.querySelector('#narita-page'));
    const target = ctx.fragmentTarget;
    const hasFragment = target?.isConnected && ctx.hx?.retarget === '#' + target.id &&
      tasks.some(task => task.target === target && task.fragment.firstElementChild?.id === target.id);
    if (hasPage && ctx.response.status < 400) {
      const current = shell.querySelector('header.masthead:not(.owner-masthead)');
      const incoming = tasks.find(task => task.target === shell)?.fragment
        .querySelector('header.masthead:not(.owner-masthead)');
      if (current && incoming) {
        // Let HTMX preserve the mounted header only if the swap proceeds.
        current.id = incoming.id = 'shopper-masthead';
        incoming.setAttribute('hx-preserve', 'true');
        ctx.shopperHeader = incoming.cloneNode(true);
      }
    }
    if (hasPage || hasFragment) {
      if (ctx.response.status < 400 && ctx.sourceElement?.closest('.desk-tabs, .customer-filter, .order-list-links')) {
        preservedScrollY = window.scrollY;
        shell.style.minBlockSize = shell.offsetHeight + 'px';
      } else {
        preservedScrollY = null;
      }
      return;
    }
    event.preventDefault();
    if (ctx.response.status === 204 || ctx.response.status === 304) return;
    const message = type.startsWith('text/plain') && ctx.response.status >= 400 ? ctx.text.trim() : '';
    showError(ctx.sourceElement, message || requestError(ctx.request.method));
  });

  document.addEventListener('htmx:error', event => {
    const { ctx } = event.detail;
    if (ctx?.target !== shell || ctx.superseded) return;
    if (ctx.request.headers?.['HX-History-Restore-Request'] && request?.ctx === ctx) {
      history.replaceState(history.state, '', renderedShopperURL);
    }
    showError(ctx.sourceElement, requestError(ctx.request.method));
  });

  document.addEventListener('htmx:before:history:update', event => {
    const update = event.detail.history;
    const destination = new URL(update.path, location.href);
    const source = event.detail.sourceElement;
    if (update.type === 'push' && shopperPath(location.pathname) && shopperPath(destination.pathname)) {
      history.replaceState({ ...history.state, shopperScroll: window.scrollY }, '', location.href);
    }
    // Sign-in, registration and recovery share one temporary history entry.
    const authStep = location.pathname === '/masuk' &&
      (destination.pathname === '/masuk' || source?.matches('form[action="/masuk/email"]'));
    const quantityEdit = source?.matches('#edit-cart') && destination.pathname === location.pathname;
    if (authStep || quantityEdit || destination.href === location.href) update.type = 'replace';
  });

  document.addEventListener('htmx:after:swap', event => {
    const { ctx } = event.detail;
    if (ctx.target !== shell && request?.ctx !== ctx) return;
    queueMicrotask(() => { renderedShopperURL = location.href; });
    if (ctx.shopperHeader) {
      const header = shell.querySelector('#shopper-masthead');
      if (header) {
        header.replaceChildren(...ctx.shopperHeader.childNodes);
        window.htmx.process(header.firstElementChild);
      }
    }
    const savedY = preservedScrollY;
    preservedScrollY = null;
    if (ctx.request.form?.getAttribute('action') === '/keluar') {
      try { sessionStorage.removeItem(PENDING_SIGNOUT_KEY); } catch {}
      if (ctx.response.status < 400 && !/^\/admin(?:\/|$)/.test(location.pathname)) {
        clearConsoleNotices();
      }
    }
    hydrateConsoleNotices();
    const fulfill = htmxFulfillMeta.get(ctx);
    if (fulfill) {
      try { sessionStorage.removeItem(PENDING_FULFILL_KEY); } catch {}
      if (ctx.response.status < 400 && location.pathname === '/admin/orders') {
        const ticket = document.getElementById('konten-utama')?.querySelector(`.ticket[aria-labelledby="pesanan-${fulfill.orderId}"]`);
        const expectedSelector = expectedSelectorForAction(fulfill.action);
        if (ticket && (!expectedSelector || ticket.querySelector(expectedSelector))) {
          deleteConsoleNotice('order-' + fulfill.orderId);
        }
      }
    }
    shell.style.minBlockSize = '';
    const main = document.getElementById('konten-utama');
    if (!main) return;
    if (!ctx.hx?.retarget) {
      syncPage({ clearAuth: ctx.response.status < 400 });
    } else if (main.dataset.shopHref) {
      shell.querySelector('.bag a').href = main.dataset.shopHref;
      shell.querySelector('.profile a').href = main.dataset.accountHref;
    } else if (main.querySelector('.stock-form')) {
      setupStockControls();
    }
    if (ctx.hx?.retarget) syncConsoleNoticesForCurrentRoute({ clearAuth: ctx.response.status < 400 });
    const isError = ctx.response.status >= 400;
    const alert = isError && (
      main.querySelector('p[role="alert"]:not([data-console-notice])') ||
      (ctx.response.status < 500 && main.querySelector('[aria-invalid="true"]')) ||
      main.querySelector('[role="alert"]:not([data-console-notice])')
    );
    if (ctx.request.form?.id === "edit-cart" && ctx.response.status === 200 &&
        ctx.request.submitter?.value.includes(':')) return;
    const currentTab = main.querySelector(':is(.desk-tabs, .customer-filter, .order-list-links) [aria-current="page"]');
    if (!isError && savedY !== null && currentTab) {
      window.scrollTo(window.scrollX, savedY);
      currentTab.focus({ preventScroll: true });
      return;
    }
    const anchor = anchorTarget();
    const selectedOrder = location.pathname === '/admin/orders'
      ? (new URLSearchParams(location.search).get('pesanan') || '')
      : '';
    const matchingNotice = /^\d+$/.test(selectedOrder)
      ? main.querySelector(`[data-console-notice][data-notice-key="order-${selectedOrder}"]`)
      : null;
    const consoleAlert = matchingNotice || (!selectedOrder && !anchor ? main.querySelector('[data-console-notice]') : null);
    const focusAlert = alert || consoleAlert;
    const focus = focusAlert || anchor || main;
    if (focus.tabIndex < 0 && !focus.hasAttribute('tabindex')) focus.tabIndex = -1;
    if (focusAlert) {
      if (ctx.request) ctx.request.anchor = '';
      focus.focus({ preventScroll: true });
      focus.scrollIntoView({ block: 'nearest' });
    } else {
      focus.focus({ preventScroll: true });
      if (ctx.request.headers?.['HX-History-Restore-Request'] && Number.isFinite(history.state?.shopperScroll)) {
        window.scrollTo(0, history.state.shopperScroll);
      } else if (anchor) anchor.scrollIntoView();
      else window.scrollTo(0, 0);
    }
  });

  document.addEventListener('submit', event => {
    if (event.target.closest('#order-popup-body')) return;
    if ((pendingOrderWrites.size > 0 || isDeferringSubmit) && event.target instanceof HTMLFormElement && event.target.method !== 'dialog' && event.target.closest('#narita-navigation')) return;
    if (!event.target.closest('[hx-boost="false"], [hx-boost\\:inherited="false"]')) return;
    if (request) {
      event.preventDefault();
      return;
    }
    if (event.target.matches('.warisan-order') && !event.submitter?.formTarget && window.htmx) return;
    if (event.target.getAttribute?.('action') === '/keluar') {
      try { sessionStorage.setItem(PENDING_SIGNOUT_KEY, '1'); } catch {}
    }
    if (event.target instanceof HTMLFormElement) {
      try {
        const formUrl = new URL(event.target.getAttribute('action') || '', location.href);
        const fulfillMatch = /^\/admin\/orders\/(\d+)\/fulfill$/.exec(formUrl.pathname);
        if (fulfillMatch) {
          const actionVal = event.submitter?.value || (new FormData(event.target).get('action') || '');
          sessionStorage.setItem(PENDING_FULFILL_KEY, JSON.stringify({ orderId: fulfillMatch[1], action: String(actionVal) }));
        }
      } catch {}
    }
    // A wholesale draft opens another tab, so this page must accept the next inquiry.
    if (event.submitter?.value === 'grosir_whatsapp' || event.target.getAttribute('action') === '/grosir/whatsapp') return;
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
