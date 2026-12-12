# Buku financial records

As the verified owner, open **Menu → Financial ledger**. Set start and end dates to review that inclusive period in WIB. Open the source and evidence for a row before correcting it.

## Cash, receivables, and production

- The legacy **Bon receivables** report at `/admin/buku/bon` tracks amounts already handed over and payments already recorded. Compare opening balance plus handovers minus cash, transfers, and verified online receipts against closing balance. A later payment can explain the difference between a reporting date and the current account balance.
- **Cash close** records the opening float and physical close for each day. Enter other cash movements with a unique evidence reference. Buku calculates expected cash as opening cash plus receipts and other additions minus payments and deposits. Document differences against receipts or a count sheet. Verify bank credits against statement evidence and link each credit to the matching transfer or deposit.
- **Production cost (HPP)** records actual ingredient, oil, packaging, labor, and eligible direct production costs. Record usable output in grams and link sales to the production batch. Cost per kg divides recorded cost by usable output. Compare each batch’s recorded sales and cost of the quantity sold to review its gross margin.

## Evidence and journals

1. Open **Accounting evidence**. Enter the original document reference, transaction date, source, amount, and an internal archive pointer. Cross-check duplicates across cash, Bon, bank, and production records.
2. The owner reviews the original and records up to four journal lines with equal debit and credit totals. Explain any difference from the evidence amount. Return evidence that needs correction with the reason.
3. In **Journal and balances**, set a date range to see opening balances, movements, and closing balances. To correct a posted journal, record one reversal dated on or after the original. Repost corrected evidence on or after the reversal date. The original and its reversal remain in history.

## Reconcile DOKU

The DOKU report shows provider activity, verification exceptions, and payout evidence. Search by invoice or reference. Use **Recheck with DOKU** for a saved pending record. Compare the provider amount and status with the order or installment before recording a resolution. An identical verified provider event applies once.

For payout reconciliation, import the normalized settlement detail and enter the separate bank credit evidence. Buku reconciles on startup and every minute. Matched payouts show their fee and payout journals. Review missing detail, wrong amounts, and conflicting references before proceeding. Correct a credit that has yet to post through the evidence correction form. Use **Journal and balances** to reverse a posted entry. [Settlement evidence format and rehearsal](../ops/README.md#doku-settlement-evidence)

## Tax review

The owner records Narita’s actual legal form, tax year, reporting standard, PPh regime, and PKP status. Select **Belum diketahui** where the records are incomplete. Set the effective date and keep corrections visible in that date’s history. Use the report period to see which recorded profile applied. Buku uses the saved profile and reviewed evidence for its calculations.

In **Tax review**, classify posted journals using the original documents. For business turnover, enter the recognition date and gross amount before discounts. Review unposted evidence, refunds, reversals, and unresolved classifications separately. Match sources across the shop, external accounts, and any activities outside Buku.

Open **PPh Final UMKM bulanan** for a completed calendar month. Record the eligibility review, source references, prior-year turnover test, turnover outside Buku, and reconciled payment and withholding evidence. A blank amount represents missing evidence. Enter zero when the documents support it. An earlier correction can require later months to be reviewed again. **Rekap SPT Tahunan UMKM** sums reviewed months and flags gaps. Use the rekap as evidence when preparing the filing through DJP.

Buku records the owner’s review and can show a separate simulation with fictional numbers. Tax profile and calculations are internal records. Registration, filing, and tax payment take place through the appropriate external process. For the rules underlying a review, use the legislation and official implementation guidance for the selected period. [PP 55/2022](https://jdih.kemenkeu.go.id/api/download/cab6ec99-3dbc-47c6-adbf-ea5f0f7117d6/55TAHUN2022PP.pdf) · [PP 20/2026](https://jdih.kemenkeu.go.id/api/download/d057ff82-50e7-4127-b66b-f704a36f071d/2026pp020.pdf) · [DJP’s PP 20/2026 FAQ](https://pajak.go.id/id/edukasi-pajak/sumber-belajar-pajak/faq-pp-nomor-20-tahun-2026-penyesuaian-pengaturan-di-bidang-pajak-penghasilan-20261020)

## Rehearse with synthetic data

With the trusted preview certificate in `.preview-mac`, run these commands in separate MacBook terminals:

```sh
go run ./ops/kartu-demo -port 18916 -cert .preview-mac/cert.pem -key .preview-mac/key.pem
```

```sh
go run ./ops/preview-width -site-port 18916 -port 18926 -tls-cert .preview-mac/cert.pem -tls-key .preview-mac/key.pem
```

In Codex’s @Browser, open [the synthetic Buku demo](https://127.0.0.1:18926/pratinjau). It opens a fresh database as a synthetic owner. Follow the example for **8 December 2026**. In cash close, Rp 200.000 opening cash plus Rp 320.000 in sales minus Rp 80.000 for oil leaves Rp 440.000 expected. The Rp 435.000 count shows a Rp 5.000 shortage. In accounting evidence, open `DEMO-OIL-01` to trace the Rp 80.000 inventory debit and cash credit. In HPP, open `DEMO-BATCH-01`. The Rp 320.000 total for 8 kg produces a cost of Rp 40.000 per kg. Stop the preview and toolbar with Ctrl+C.
