# Storefront verification, 12 December 2026

## Guest pickup

At 360 px, **Pesan 1 kg Bulat** selected one kilogram, scrolled to checkout and focused the recipient. Filling the name and WhatsApp number and selecting **Buat pesanan** produced the receipt on the same page. That is two button activations plus two field entries. Tapping to focus the phone adds a tap. The ten-click comparison is the supplied target. The previous Go release already had inline checkout.

An invalid phone showed an error without losing the name. Correcting it resulted in one order. Each disposable database started with 60 kg per variant. The successful order stored the guest name, normalized phone, pickup, empty address, payment at pickup, unpaid status and one Bulat line at Rp 80.000. One kilogram times Rp 80.000 plus zero freight matched the order total. Only Bulat decreased to 59 kg. Delivery requires the appropriate destination and payment. Analytics consent is optional and independent of order storage.

## Local performance

Compare release 41fa14f and this change using separate disposable SQLite databases, the same loopback width toolbar and a no-store proxy. Record PerformanceObserver paint and layout entries and same-origin static resource encodedBodySize 650 ms after load. Three consecutive 672 px loads per build without immediate DOM inspection yielded these results.

| Local metric | Previous | Revised |
| --- | ---: | ---: |
| First contentful paint, median | 88 ms | 64 ms |
| Largest contentful paint, median | 88 ms | 64 ms |
| Static response bodies | 167,943 B | 72,016 B |
| Font requests | 1 | 0 |
| Layout shift, median | 0 | 0 |
| Layout shift, highest | 0.086 | 0.242 |

The largest revised shift was the body moving before first contentful paint. Early inspection also produced shifts on both versions. These small local samples cannot establish field Core Web Vitals. Validate the deployed origin separately.

Desktop and phone previews were visually compared at 1280 and 360 px. The revised layout also fit 320 and 672 px without horizontal scrolling. Quantity buttons measured 44 × 44 CSS pixels. A product detail link and return exercised HTMX. A separate paired run of 300 warm requests per build after 30 warmups measured 103 vs 102 microseconds median and 326 vs 344 microseconds p95. Server latency was similar.

## Search and event checks

The local indexing fixture served 22 canonical sitemap URLs with descriptions and four linked variant groups with current offers. Private pages stayed out of search. Run the Go suite and `node ops/test-google-events.cjs`. Google’s strict debug validator accepted synthetic cart and checkout events. Meta tests exercise distinct consent, matching browser and server identifiers and checkout ownership. A reservation does not establish a paid purchase. Verify public indexing and platform receipt separately using the [operations guide](../ops/README.md).
