// This document lives only inside the public storefront.
(() => {
  const hasConsent = () => document.cookie.split('; ').includes('narita_statistik=yes');
  if (!hasConsent()) return;
  const {stream, ads, adsViewItem, merchant} = document.documentElement.dataset;
  const parentPage = window.parent.document;
  const shop = parentPage.querySelector('.warisan-order');
  const variant = parentPage.querySelector('[data-store-variant]');
  const landing = new URL(parentPage.URL);
  if (!(shop && landing.pathname === '/') && !(variant && /^\/produk\/[a-z0-9-]+$/.test(landing.pathname))) return;
  window.dataLayer = [];
  function tag() { window.dataLayer.push(arguments); }
  tag('consent', 'default', {analytics_storage:'granted', ad_storage:'denied', ad_user_data:'denied', ad_personalization:'denied'});
  tag('js', new Date());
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
  tag('event', 'conversion', {...settings, send_to:ads});
  if (shop) {
    const items = Array.from(shop.querySelectorAll('.choice')).map(card => ({
      item_id: card.querySelector('[data-variant]').dataset.variant,
      item_name: card.querySelector('strong').textContent.trim(),
      price: Number(shop.dataset.price)
    }));
    tag('event', 'view_item_list', {send_to: stream, item_list_name: 'Varian Narita', items});
  } else {
    const { storeVariant, variantName, price } = variant.dataset;
    const item = {item_id: storeVariant, item_name: variantName, price: Number(price), quantity: 1};
    const product = {currency: 'IDR', value: item.price, items: [item]};
    tag('event', 'view_item', {...product, send_to: [stream, merchant]});
    tag('event', 'conversion', {...settings, currency: product.currency, value: product.value, send_to: adsViewItem});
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
