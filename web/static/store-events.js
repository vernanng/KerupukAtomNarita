// This document lives only inside the public storefront.
const {stream, ads, merchant} = document.documentElement.dataset;
const shop = window.parent.document.querySelector('.warisan-order');
if (shop) {
  window.dataLayer = [];
  function tag() { window.dataLayer.push(arguments); }
  tag('consent', 'default', {analytics_storage:'granted', ad_storage:'denied', ad_user_data:'denied', ad_personalization:'denied'});
  tag('js', new Date());
  const settings = {send_page_view:false, page_location:location.origin + '/', page_title:'Kerupuk Atom Narita', page_referrer:'', allow_google_signals:false};
  tag('config', stream, settings);
  tag('config', ads.split('/')[0], settings);
  tag('config', merchant, settings);
  tag('event', 'page_view', {...settings, send_to:[stream, merchant]});
  tag('event', 'conversion', {...settings, send_to:ads});
  const items = Array.from(shop.querySelectorAll('article')).map(card => ({
    item_id:card.querySelector('input').dataset.variant, item_name:card.querySelector('strong').textContent,
    price:Number(shop.dataset.price)
  }));
  tag('event', 'view_item_list', {send_to:stream, item_list_name:'Varian Narita', items});
  tag('get', stream, 'client_id', id => {
    if (/^\d{1,20}\.\d{1,20}$/.test(id)) document.cookie = 'narita_ga_client=' + id + '; Path=/; Max-Age=15552000; SameSite=Lax; Secure';
  });
  const script = document.createElement('script');
  script.async = true;
  script.src = 'https://www.googletagmanager.com/gtag/js?id=' + stream;
  document.head.append(script);
}
