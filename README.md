# LVS Inventory CLI

The CLI reads and writes normalized inventory resources through the LVS API.
Current stock is served by `stock`; additions and deductions are served
separately by `in` and `out`. Invoices, customers, and account-scoped
transactions are also API resources.

## API configuration

The default API base URL is:

```text
https://lvs-go-653377999566.asia-south1.run.app/lvs-go
```

Override it with `LVS_API_BASE_URL`, or set `apiBaseURL` in `lvsConfig.yaml`:

```yaml
apiBaseURL: http://localhost:3000/lvs-go
```

The environment variable takes precedence over the configuration file.

## Reading resources

```sh
lvs get stock
lvs get stock CO180G-RG --color black --size m
lvs get stock CO180G-RG -o wide
lvs get stock --csv

lvs get in
lvs get in STK-2026-000123
lvs get in CO180G-RG --color black
lvs get in CO180G-RG -o wide
lvs get out
lvs get out CO180G-RG --size m

lvs get customers
lvs get customers SK21-002
lvs get customers --name Ankit --address Valsad --rating 4

lvs get invoices
lvs get invoice INV-2026-00046
lvs get invoice --for SK15-001 --sales true --isPaid false
lvs get invoice --product_id CO180G-RG

lvs get transactions
lvs get transactions hdfc
lvs get transactions hdfc-od 202612
lvs get transactions hdfc nov2026 --label fuel --for Ankit
```

`in`/`out` also accept the `purchase`/`purchases` and `sale`/`sales` aliases.
Stock, IN, and OUT output includes headings and one column per attribute by
default. `-o wide` adds SKU and resource-specific details; this also applies to
CSV output. Stock and movement variants can be filtered with `color`, `size`,
`length`, `width`, and `weight`. Customer filters include `name`, `address`, `rating`,
and `origin`. Invoice filters include `for`, `sales`, `purchase`, `isPaid`,
and `product_id`.

Transaction paths accept an optional account and period. Period formats are
provided by the API (for example `nov2026` or `202612`). Transaction filters
include `--label`, `--for`, and `--invoice-id`; `--csv` exports transaction
results as CSV, and `-o wide` shows complete narration.

## Creating resources

Pass normalized JSON with `--file` and identify its resource with `--resource`.
The CLI previews no JSON resource: use `--approve` to POST it.

```sh
lvs apply --file invoice.json --resource invoice --approve
lvs apply --file customer.json --resource customer --approve
lvs apply --file transaction.json --resource transaction --account hdfc --approve
```

The JSON must use the API resource schema. Invoice and customer IDs in the
document are used in the request path when present; transaction creation
requires an account.

An HDFC statement CSV can be previewed, then imported with `--approve`:

```sh
lvs apply --file statement.csv --hdfc --account hdfc
lvs apply --file statement.csv --hdfc --account hdfc --approve
```

The importer fetches existing transactions for that account, plans the new
records, and POSTs them individually. `--csv` emits the preview as CSV. Use
`--file` for the statement path; the required CSV columns are `Date`,
`Narration`, `Debit Amount`, `Credit Amount`, `Chq/Ref Number`, and
`Closing Balance`.

Sales (`proforma`) and purchase (`purchase-invoice`) CSV files are converted to
normalized invoices and can be previewed or POSTed similarly:

```sh
lvs apply --file invoice.csv
lvs apply --file invoice.csv --approve
```

CSV invoice conversion reads customers, products, and stock from the API.
Columns matching product dimension names provide variant attributes. Without
an `SKU` column value, the attributes must resolve to one unambiguous stock
SKU. Purchases may instead provide a new `SKU`; sales require an existing
stock SKU. When specifying a SKU, use one size per row. An optional `Currency`
column supplies the currency, otherwise it is taken from the matching stock
variant when available; without either, the currency is omitted. For a
single-size row, use either a size quantity column (such as `L`) or `Size`
and `Quantity`.
