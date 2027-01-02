package apply

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/immnan/invoice_invoice/pkg"
)

type invoiceCSVRow struct {
	invoiceID, invoiceType, customerID, productID, date, print, color string
	price, gst                                                        int
	quantities                                                        map[string]int
	row                                                               int
}

func applyInvoiceCSVAPI(output io.Writer, path string, approve, asCSV bool) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return true, fmt.Errorf("opening invoice CSV: %w", err)
	}
	defer file.Close()

	rows, recognized, err := parseInvoiceCSV(file)
	if err != nil || !recognized {
		return recognized, err
	}
	client, err := pkg.DefaultAPIClient()
	if err != nil {
		return true, err
	}
	invoices, err := buildInvoicesFromCSV(context.Background(), client, rows)
	if err != nil {
		return true, err
	}
	if !approve {
		for _, invoice := range invoices {
			fmt.Fprintf(output, "%s\t%s\t%s\t%d items\t%d\n",
				invoice.InvoiceID, invoice.Type, invoice.For.Name, len(invoice.Items), invoice.Amount)
		}
		fmt.Fprintln(output, "Preview only. Use --approve to POST.")
		return true, nil
	}
	for _, invoice := range invoices {
		if err := client.CreateInvoice(context.Background(), invoice); err != nil {
			return true, fmt.Errorf("posting invoice %s: %w", invoice.InvoiceID, err)
		}
		fmt.Fprintf(output, "Created invoice %s\n", invoice.InvoiceID)
	}
	return true, nil
}

func parseInvoiceCSV(input io.Reader) ([]invoiceCSVRow, bool, error) {
	reader := csv.NewReader(input)
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, false, fmt.Errorf("reading invoice CSV: %w", err)
	}
	if len(records) == 0 {
		return nil, false, nil
	}
	headers := make(map[string]int, len(records[0]))
	for index, name := range records[0] {
		name = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")))
		name = strings.ReplaceAll(name, " ", "_")
		headers[name] = index
	}
	if _, ok := headers["type"]; !ok {
		return nil, false, nil
	}
	if _, ok := headers["invoice"]; !ok {
		return nil, false, nil
	}
	get := func(record []string, name string) string {
		index, ok := headers[name]
		if !ok || index >= len(record) {
			return ""
		}
		return strings.TrimSpace(record[index])
	}
	required := []string{"for", "product_id", "color", "price"}
	for _, name := range required {
		if _, ok := headers[name]; !ok {
			return nil, true, fmt.Errorf("invoice CSV is missing column %q", name)
		}
	}
	sizeColumns := []string{"xs", "s", "m", "l", "xl", "2xl", "3xl", "4xl"}
	var parsed []invoiceCSVRow
	for index, record := range records[1:] {
		rowNumber := index + 2
		rowType := strings.ToLower(get(record, "type"))
		if rowType != "proforma" && rowType != "purchase-invoice" {
			return nil, true, fmt.Errorf("invalid invoice CSV type %q at row %d", rowType, rowNumber)
		}
		invoiceID, productID, customerID := get(record, "invoice"), get(record, "product_id"), get(record, "for")
		if invoiceID == "" || productID == "" || customerID == "" {
			return nil, true, fmt.Errorf("invoice, for, and product_id are required at row %d", rowNumber)
		}
		price, err := strconv.Atoi(get(record, "price"))
		if err != nil || price < 0 {
			return nil, true, fmt.Errorf("invalid price at row %d", rowNumber)
		}
		gst := 5
		if text := get(record, "gst"); text != "" {
			gst, err = strconv.Atoi(text)
			if err != nil || gst < 0 {
				return nil, true, fmt.Errorf("invalid GST at row %d", rowNumber)
			}
		}
		quantities := make(map[string]int, len(sizeColumns))
		for _, size := range sizeColumns {
			if _, ok := headers[size]; !ok {
				continue
			}
			value := get(record, size)
			if value == "" {
				continue
			}
			quantity, err := strconv.Atoi(value)
			if err != nil || quantity < 0 {
				return nil, true, fmt.Errorf("invalid %s quantity at row %d", size, rowNumber)
			}
			if quantity > 0 {
				quantities[size] += quantity
			}
		}
		if len(quantities) == 0 {
			quantityText := get(record, "quantity")
			quantity, err := strconv.Atoi(quantityText)
			if err != nil || quantity <= 0 {
				return nil, true, fmt.Errorf("positive quantity is required at row %d", rowNumber)
			}
			quantities[""] = quantity
		}
		parsed = append(parsed, invoiceCSVRow{
			invoiceID: invoiceID, invoiceType: rowType, customerID: customerID,
			productID: productID, date: get(record, "date"), print: get(record, "print"),
			color: get(record, "color"), price: price, gst: gst, quantities: quantities,
			row: rowNumber,
		})
	}
	if len(parsed) == 0 {
		return nil, true, fmt.Errorf("invoice CSV contains no invoice rows")
	}
	return parsed, true, nil
}

func buildInvoicesFromCSV(ctx context.Context, client *pkg.APIClient, rows []invoiceCSVRow) ([]pkg.Invoice, error) {
	type groupedInvoice struct {
		invoice pkg.Invoice
	}
	groups := make(map[string]*groupedInvoice)
	orderedIDs := make([]string, 0)
	stockCache := make(map[string][]pkg.StockProduct)
	customerCache := make(map[string]pkg.InvoiceParty)

	for _, row := range rows {
		group := groups[row.invoiceID]
		typeName := "Sales_Invoice"
		if row.invoiceType == "purchase-invoice" {
			typeName = "Purchase_Invoice"
		}
		if group == nil {
			party, err := resolveInvoiceParty(ctx, client, row.customerID, customerCache)
			if err != nil {
				return nil, fmt.Errorf("row %d: %w", row.row, err)
			}
			date := row.date
			if date == "" {
				date = time.Now().Format(time.DateOnly)
			}
			group = &groupedInvoice{
				invoice: pkg.Invoice{
					Type: typeName, InvoiceID: row.invoiceID, For: party,
					Date: date, IsPaid: false,
				},
			}
			groups[row.invoiceID] = group
			orderedIDs = append(orderedIDs, row.invoiceID)
		} else if group.invoice.Type != typeName || group.invoice.For.ID != row.customerID {
			return nil, fmt.Errorf("invoice %q has conflicting type or customer at row %d", row.invoiceID, row.row)
		}
		productStock, ok := stockCache[row.productID]
		if !ok {
			var err error
			productStock, err = client.GetStock(ctx, row.productID, nil)
			if err != nil {
				return nil, fmt.Errorf("row %d: fetch stock variants for %s: %w", row.row, row.productID, err)
			}
			stockCache[row.productID] = productStock
		}
		for size, quantity := range row.quantities {
			variant, err := resolveCSVVariant(productStock, row.color, size)
			if err != nil {
				return nil, fmt.Errorf("row %d: %w", row.row, err)
			}
			total := row.price * quantity
			group.invoice.Items = append(group.invoice.Items, pkg.InvoiceLine{
				ProductID: row.productID,
				SKU:       variant.SKU,
				Name:      row.productID,
				Attributes: func() map[string]interface{} {
					attributes := make(map[string]interface{}, len(variant.Attributes)+1)
					for key, value := range variant.Attributes {
						attributes[key] = value
					}
					if row.print != "" {
						attributes["print"] = row.print
					}
					return attributes
				}(),
				Quantity: pkg.Quantity{Value: pkg.Decimal(strconv.Itoa(quantity)), CanonicalUnit: variant.Quantity.CanonicalUnit},
				Pricing: pkg.InvoicePricing{
					Currency: variant.Pricing.Currency,
					Price:    jsonNumber(row.price),
					Total:    jsonNumber(total),
				},
				GST:       row.gst,
				TaxAmount: total * row.gst / 100,
			})
			group.invoice.Amount += total
		}
	}
	invoices := make([]pkg.Invoice, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		group := groups[id]
		invoices = append(invoices, group.invoice)
	}
	return invoices, nil
}

func resolveInvoiceParty(ctx context.Context, client *pkg.APIClient, key string, cache map[string]pkg.InvoiceParty) (pkg.InvoiceParty, error) {
	if party, ok := cache[key]; ok {
		return party, nil
	}
	customers, err := client.GetCustomers(ctx, "", nil)
	if err != nil {
		return pkg.InvoiceParty{}, err
	}
	var matches []pkg.Customers
	for _, customer := range customers {
		if strings.EqualFold(strings.TrimSpace(customer.CustomerID), strings.TrimSpace(key)) ||
			strings.EqualFold(strings.TrimSpace(customer.DisplayName()), strings.TrimSpace(key)) {
			matches = append(matches, customer)
		}
	}
	if len(matches) != 1 {
		return pkg.InvoiceParty{}, fmt.Errorf("customer %q resolved to %d records; expected exactly one", key, len(matches))
	}
	customer := matches[0]
	party := pkg.InvoiceParty{
		ID: customer.CustomerID, Name: customer.DisplayName(), Address: customer.Address,
		Rating: customer.Rating, GST: customer.GST, Contact: customer.Phone,
		Email: customer.Email, Origin: customer.Origin,
	}
	cache[key] = party
	return party, nil
}

func resolveCSVVariant(products []pkg.StockProduct, color, size string) (pkg.StockVariant, error) {
	var candidates []pkg.StockVariant
	for _, product := range products {
		for _, variant := range product.Variants {
			if !strings.EqualFold(strings.TrimSpace(fmt.Sprint(variant.Attributes["color"])), strings.TrimSpace(color)) {
				continue
			}
			if size != "" && !strings.EqualFold(strings.TrimSpace(fmt.Sprint(variant.Attributes["size"])), size) {
				continue
			}
			candidates = append(candidates, variant)
		}
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	skus := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		skus = append(skus, candidate.SKU)
	}
	sort.Strings(skus)
	if len(candidates) == 0 {
		return pkg.StockVariant{}, fmt.Errorf("no stock SKU matches color %q and size %q", color, size)
	}
	return pkg.StockVariant{}, fmt.Errorf("color %q and size %q match multiple SKUs: %s", color, size, strings.Join(skus, ", "))
}

func jsonNumber(value int) json.Number {
	return json.Number(strconv.Itoa(value))
}
