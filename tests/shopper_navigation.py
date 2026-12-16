"""Run with Python Playwright, Chromium and a local Narita test binary."""
from contextlib import closing
from pathlib import Path
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time

from playwright.sync_api import sync_playwright, expect


def visit(page, selector, path):
    links = page.locator(selector)
    if not links.first.is_visible() and selector.startswith("header"):
        page.locator("header .site-menu-toggle").click()
    links.filter(visible=True).first.click()
    page.wait_for_function("path => location.pathname === path", arg=path)
    page.wait_for_function("!document.querySelector('.navigation-status')?.textContent.trim()")


def exercise(browser, origin, db, width, scripted):
    page = browser.new_page(viewport={"width": width, "height": 840}, java_script_enabled=scripted)
    errors = []
    requests = []
    page.on("pageerror", lambda error: errors.append(str(error)))
    page.on("request", lambda request: requests.append(request.url))
    page.route("**/*", lambda r: r.continue_() if r.request.url.startswith(origin + "/") else r.abort())
    page.goto(origin + "/")
    qty = page.locator(".choice input[name=bulat]")
    name = page.locator("[name=guest_name]")
    if scripted:
        expect(qty).to_have_attribute("max", "7")
        page.evaluate("window.originalHeader = document.querySelector('header.masthead')")
    qty.fill("2")
    name.fill("RecipientFixture")
    if not scripted:
        page.locator("button[value=cart]").click()
        expect(page.locator("#qty-bulat")).to_have_value("2")
        expect(page.locator("main")).to_contain_text("240.000")
        page.close()
        return

    contact = page.locator("[name=contact_phone]")
    contact.fill("081234567890")
    page.evaluate("""window.headerDetached = false;
      new MutationObserver(records => {
        if (records.some(r => Array.from(r.removedNodes).some(n =>
          n === window.originalHeader || n.contains(window.originalHeader))) && !window.originalHeader.isConnected)
          window.headerDetached = true;
      }).observe(document.body, {childList: true, subtree: true});""")

    def restored():
        expect(qty).to_have_value("2")
        expect(name).to_have_value("RecipientFixture")
        expect(contact).to_have_value("081234567890")
        assert not page.evaluate("window.headerDetached")
        expect(page.locator("[data-order-total]")).to_contain_text("240.000")
        assert page.evaluate("window.originalHeader === document.querySelector('header.masthead')")
        assert page.evaluate("""!JSON.stringify([localStorage, sessionStorage]).includes('RecipientFixture')""")

    visit(page, 'a[href="/produk/bulat"]', "/produk/bulat")
    visit(page, 'a[href="/#produk"]', "/")
    restored()
    page.route("**/blog", lambda route: route.abort(), times=1)
    page.locator('header a[href="/blog"]').first.evaluate("element => element.click()")
    expect(page.locator(".navigation-error")).to_be_visible()
    restored()
    visit(page, 'header a[href="/blog"]', "/blog")
    expect(page.locator('header a[href="/blog"]')).to_have_attribute("aria-current", "page")
    visit(page, 'header a[href="/"]', "/")
    restored()
    visit(page, "header .bag a", "/pesan")
    page.go_back()
    restored()
    page.go_forward()
    expect(page.locator("#edit-cart #qty-bulat, main.product-picker #qty-bulat")).to_have_value("2")
    page.go_back()
    restored()
    visit(page, "button[value=cart]", "/pesan/keranjang")
    expect(page.locator("#qty-bulat")).to_have_value("2")
    expect(page.locator("main")).to_contain_text("240.000")
    assert page.evaluate("window.originalHeader === document.querySelector('header.masthead')")
    # Reviewing a selection does not save it. A deliberate cart edit does.
    assert db.execute("SELECT COUNT(*) FROM saved_carts").fetchone() == (0,)
    page.locator('button[value="bulat:1"]').click()
    expect(page.locator("#qty-bulat")).to_have_value("3")
    expect(page.locator("main")).to_contain_text("360.000")
    visit(page, 'header a[href="/"]', "/")
    restored()
    visit(page, 'a[href="/pesan/keranjang"]', "/pesan/keranjang")
    expect(page.locator("#qty-bulat")).to_have_value("3")
    visit(page, 'header a[href="/"]', "/")
    restored()
    visit(page, 'a[href="/produk/bulat"]', "/produk/bulat")
    with db:
        db.execute("UPDATE online_stock SET kg=1,grams=1000 WHERE variant='bulat'")
    visit(page, 'a[href="/#produk"]', "/")
    expect(qty).to_have_value("2")
    expect(qty).to_have_attribute("max", "1")
    assert not qty.evaluate("input => input.checkValidity()")
    expect(name).to_have_value("RecipientFixture")
    with db:
        db.execute("UPDATE online_stock SET kg=7,grams=7000 WHERE variant='bulat'")
    page.locator(".warisan-order").evaluate("form => form.reset()")
    visit(page, 'a[href="/produk/bulat"]', "/produk/bulat")
    visit(page, 'a[href="/#produk"]', "/")
    expect(name).to_have_value("")
    expect(qty).to_have_value("0")
    # A sign-in transition must invalidate all guest inputs. Simulate the
    # server-rendered identity boundary without credentials.
    name.fill("RecipientFixture")
    page.route("**/produk/bulat", lambda route: route.fulfill(
        response=(response := route.fetch()),
        body=response.text().replace(" data-shopper-guest", "")), times=1)
    visit(page, 'a[href="/produk/bulat"]', "/produk/bulat")
    visit(page, 'a[href="/#produk"]', "/")
    expect(name).to_have_value("")
    # An order confirmation reached outside inline pickup clears the draft.
    name.fill("RecipientFixture")
    page.route("**/produk/bulat", lambda route: route.fulfill(
        response=(response := route.fetch()),
        body=response.text().replace('id="konten-utama"', 'id="konten-utama" data-meta-purchase="fixture"')), times=1)
    visit(page, 'a[href="/produk/bulat"]', "/produk/bulat")
    visit(page, 'a[href="/#produk"]', "/")
    expect(name).to_have_value("")
    assert not any("RecipientFixture" in url or "081234567890" in url for url in requests)
    assert not errors, errors
    page.close()


def main(binary):
    with tempfile.TemporaryDirectory() as tmp, socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        addr = "127.0.0.1:" + str(sock.getsockname()[1])
        sock.close()
        path = Path(tmp) / "shop.db"
        process = subprocess.Popen([binary, "-addr", addr, "-db", path], env={})
        try:
            with sync_playwright() as playwright:
                browser = playwright.chromium.launch()
                with closing(sqlite3.connect(path)) as db:
                    for _ in range(100):
                        if db.execute("SELECT 1 FROM sqlite_master WHERE name='online_stock'").fetchone():
                            break
                        time.sleep(.1)
                    assert process.poll() is None
                    with db:
                        db.execute("INSERT OR REPLACE INTO online_stock(variant,kg,grams) VALUES('bulat',7,7000)")
                    for width in (1280, 390):
                        for scripted in (True, False):
                            with db:
                                db.execute("DELETE FROM saved_carts")
                            exercise(browser, "http://" + addr, db, width, scripted)
                            assert db.execute("SELECT COUNT(*) FROM orders").fetchone() == (0,)
                            assert db.execute("SELECT grams FROM online_stock WHERE variant='bulat'").fetchone() == (7000,)
                            print("PASS", width, "JS", scripted, flush=True)
                browser.close()
        finally:
            process.terminate()
            process.wait(timeout=10)


if __name__ == "__main__":
    main(str(Path(sys.argv[1]).resolve()))
