# Shopper navigation and unfinished orders

With JavaScript enabled, an unfinished guest selection stays in the current
document while the shopper visits product details, Blog, Pesan and the cart.
Back and Forward fetch fresh HTML. The header retains its identity and uses
the new page's links. Without JavaScript, ordinary links and forms still work.

The browser keeps editable quantities and guest fields in memory. It never
copies a checkout key, computed price or payment token into the draft.
The server still supplies prices and stock. A shortage leaves the requested
quantity visible for correction. Reset, purchase completion, an account
transition or leaving the document discards the draft. A pickup with an
uncertain result can be checked again only with the original form key.
External payment and identity handoffs keep their native behavior.

## Cart behavior

Opening **Buka di keranjang** reviews the selection. It does not save it.
Editing the cart explicitly saves the edited quantities. **Keranjang tersimpan**
opens that server cart. It can differ from the unfinished selection at home.
A quantity specified by a direct link or the server takes precedence over
restoring quantities in memory. A saved cart is never overwritten on navigation.

## Reproduce

With Python Playwright and Chromium installed, run from the repository root.

```sh
go build -o /tmp/narita-shop-test ./cmd/server
python3 tests/shopper_navigation.py /tmp/narita-shop-test
```

The test starts a loopback server with an empty environment, blocks external
requests and uses a disposable SQLite database. At the current price of
Rp 120.000/kg, two 1 kg Bulat packs total Rp 240.000. A third pack makes
Rp 360.000. The test exercises 1280 and 390 pixel widths with scripting on
and off. The identity and receipt transitions use synthetic response markers.
