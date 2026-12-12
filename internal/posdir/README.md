# Indonesian postal directory

The embedded data contains 83,712 village or kelurahan records with 10,668 distinct postal codes across 38 provinces and 514 cities or regencies. The source is the public [kodepos-id dataset](https://github.com/mrayhanfadil/kodepos-id), which maps postal information from nomor.net to Kemendagri region codes. This snapshot is the source CSV with Git blob hash `1813c9fab6b6072fa593dd9f81f92c2de02eac52`. It retains only the province, city or regency, district, village, and postal code.

The dataset is an address reference. Check the [Pos Indonesia postal lookup](https://kodepos.posindonesia.co.id/) for authoritative confirmation when a location is missing or disputed. Delivery availability, pricing, and transit times depend on the carrier and service.

To import a reviewed source CSV and verify its coverage from the project root:

```sh
go run ./internal/posdir/import.go < kodepos_parsed.csv > destinations.csv.gz
cp destinations.csv.gz internal/posdir/destinations.csv.gz
go test ./internal/posdir
```
