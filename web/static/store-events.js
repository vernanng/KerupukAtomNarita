// This document lives only inside the public storefront or consented order confirmation.
(() => {
  const hasConsent = () => document.cookie.split('; ').some(c => c === 'narita_statistik=auto' || c === 'narita_statistik=yes');
  if (!hasConsent()) return;
  const {stream, ads, adsViewItem, adsPurchase, merchant} = document.documentElement.dataset;
  const parentPage = window.parent.document;
  const shop = parentPage.querySelector('.warisan-order');
  const grosir = parentPage.querySelector('.grosir-inquiry');
  const variant = parentPage.querySelector('[data-store-variant]');
  const purchase = parentPage.querySelector('[data-google-purchase]');
  const landing = new URL(parentPage.URL);
  const isHome = Boolean(shop && landing.pathname === '/');
  const isGrosir = Boolean(grosir && landing.pathname === '/grosir');
  const isVariant = Boolean(variant && /^\/produk\/[a-z0-9-]+$/.test(landing.pathname));
  const isContentPage = landing.pathname === '/pesan' || landing.pathname === '/blog' || /^\/policies\/[a-z0-9-]+$/.test(landing.pathname);
  const isPurchase = Boolean(purchase && adsPurchase && /^\/orders\/\d+$/.test(landing.pathname));
  if (!isHome && !isGrosir && !isVariant && !isContentPage && !isPurchase) return;

  window.dataLayer = [];
  function tag() { window.dataLayer.push(arguments); }
  tag('consent', 'default', {analytics_storage:'granted', ad_storage:'denied', ad_user_data:'denied', ad_personalization:'denied'});
  tag('js', new Date());

  if (isPurchase) {
    const adsID = adsPurchase.split('/')[0];
    const purchaseSettings = {
      send_page_view: false,
      page_location: landing.origin + '/orders/confirmed',
      page_title: 'Konfirmasi Pesanan · Narita',
      page_referrer: '',
      allow_google_signals: false,
      allow_ad_personalization_signals: false
    };
    tag('config', adsID, purchaseSettings);
    tag('event', 'conversion', {
      send_to: adsPurchase,
      value: Number(purchase.dataset.googleValue),
      currency: 'IDR',
      transaction_id: purchase.dataset.googlePurchase
    });
    const script = document.createElement('script');
    script.async = true;
    script.src = 'https://www.googletagmanager.com/gtag/js?id=' + adsID;
    document.head.append(script);
    return;
  }

  const pageURL = new URL(landing.pathname, landing.origin);
  for (const [name, value] of landing.searchParams) {
    if (/^(?:utm_(?:source|medium|campaign|id|content|term|source_platform|creative_format|marketing_tactic)|gclid|dclid|gbraid|wbraid|gad_source|gad_campaignid|srsltid)$/.test(name) &&
        /^[a-z0-9._ ~+/-]{1,100}$/i.test(value) && !pageURL.searchParams.has(name)) {
      pageURL.searchParams.set(name, value);
    }
  }
  const initialURL = parentPage.defaultView.performance.getEntriesByType('navigation')[0]?.name;
  let referrerOrigin = '';
  if (initialURL?.split('#')[0] === landing.href.split('#')[0] && parentPage.referrer.startsWith('https://')) {
    referrerOrigin = new URL(parentPage.referrer).origin + '/';
  }
  const settings = {
    send_page_view: false, page_location: pageURL.href, page_title: parentPage.title, page_referrer: referrerOrigin,
    allow_google_signals: false, allow_ad_personalization_signals: false
  };
  tag('config', stream, settings);
  tag('config', ads.split('/')[0], settings);
  tag('config', merchant, settings);
  tag('event', 'page_view', {...settings, send_to:[stream, merchant]});
  if (isHome || isGrosir || isVariant) {
    tag('event', 'conversion', {...settings, send_to:ads});
  }
  if (isHome) {
    const cards = Array.from(shop.querySelectorAll('.choice'));
    const variantNodes = cards.flatMap(card => {
      const nodes = Array.from(card.querySelectorAll('[data-variant]'));
      return nodes.map(node => ({
        id: node.dataset.variant,
        name: node.dataset.variantName || card.querySelector('strong').textContent.trim(),
        price: Number(node.dataset.price || shop.dataset.price),
        input: node.tagName === 'INPUT' ? node : card.querySelector('input[type="number"]')
      }));
    });
    const items = variantNodes.map(({id, name, price}) => ({item_id: id, item_name: name, price}));
    tag('event', 'view_item_list', {send_to: stream, item_list_name: 'Varian Narita', items});

    const prevQuantities = new Map();
    for (const {id, input} of variantNodes) {
      prevQuantities.set(id, Math.max(0, Math.trunc(Number(input?.value) || 0)));
    }
    if (typeof shop.addEventListener === 'function') {
      shop.addEventListener('change', () => {
        if (!hasConsent()) return;
        const added = [];
        for (const currentCard of shop.querySelectorAll('.choice')) {
          for (const node of currentCard.querySelectorAll('[data-variant]')) {
            const id = node.dataset.variant;
            const input = node.tagName === 'INPUT' ? node : currentCard.querySelector('input[type="number"]');
            const next = Math.max(0, Math.trunc(Number(input?.value) || 0));
            const prev = prevQuantities.get(id) ?? 0;
            prevQuantities.set(id, next);
            if (next > prev) {
              added.push({
                item_id: id,
                item_name: node.dataset.variantName || currentCard.querySelector('strong').textContent.trim(),
                price: Number(node.dataset.price || shop.dataset.price),
                quantity: next - prev
              });
            }
          }
        }
        if (added.length > 0) {
          const value = added.reduce((sum, item) => sum + item.price * item.quantity, 0);
          tag('event', 'add_to_cart', {send_to: [stream, merchant], currency: 'IDR', value, items: added});
        }
      });
    }
  } else if (isVariant) {
    const { storeVariant, variantName, price } = variant.dataset;
    const item = {item_id: storeVariant, item_name: variantName, price: Number(price), quantity: 1};
    const product = {currency: 'IDR', value: item.price, items: [item]};
    tag('event', 'view_item', {...product, send_to: [stream, merchant]});
    tag('event', 'conversion', {...settings, currency: product.currency, value: product.value, send_to: adsViewItem});
    if (typeof parentPage.querySelectorAll === 'function') {
      for (const link of parentPage.querySelectorAll('a[href^="/?"]')) {
        if (typeof link.addEventListener === 'function') {
          link.addEventListener('click', () => {
            if (!hasConsent()) return;
            tag('event', 'add_to_cart', {...product, send_to: [stream, merchant]});
          });
        }
      }
    }
  }
  function saveMeasurementCookie(name, value, maxAge) {
    if (hasConsent()) {
      document.cookie = name + '=' + value + '; Path=/; Max-Age=' + maxAge + '; SameSite=Lax; Secure';
    }
  }
  tag('get', stream, 'client_id', id => {
    if (/^\d{1,20}\.\d{1,20}$/.test(id)) saveMeasurementCookie('narita_ga_client', id, 15552000);
  });
  tag('get', stream, 'session_id', id => {
    if (/^[1-9]\d{0,15}$/.test(id) && Number.isSafeInteger(Number(id))) {
      saveMeasurementCookie('narita_ga_session', id, 1800);
    }
  });
  const script = document.createElement('script');
  script.async = true;
  script.src = 'https://www.googletagmanager.com/gtag/js?id=' + stream;
  document.head.append(script);
})();
