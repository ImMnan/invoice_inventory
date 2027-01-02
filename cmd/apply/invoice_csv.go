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
	sku, currency                                                     string
	price, gst                                                        int
	quantities                                                        map[string]int
	fields                                                            map[string]string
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
			quantities[strings.ToLower(get(record, "size"))] = quantity
		} else if size := get(record, "size"); size != "" {
			for columnSize := range quantities {
				if !strings.EqualFold(size, columnSize) {
					return nil, true, fmt.Errorf("row %d: size conflicts with size quantity columns", rowNumber)
				}
			}
		}
		if get(record, "sku") != "" && len(quantities) > 1 {
			return nil, true, fmt.Errorf("row %d: SKU requires a single size per row", rowNumber)
		}
		fields := make(map[string]string, len(headers))
		for name := range headers {
			fields[name] = get(record, name)
		}
		parsed = append(parsed, invoiceCSVRow{
			invoiceID: invoiceID, invoiceType: rowType, customerID: customerID,
			productID: productID, date: get(record, "date"), print: get(record, "print"),
			color: get(record, "color"), price: price, gst: gst, quantities: quantities,
			sku: get(record, "sku"), currency: get(record, "currency"), fields: fields,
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
	productCache := make(map[string]pkg.ProductCatalogItem)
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
		product, ok := productCache[row.productID]
		if !ok {
			products, err := client.GetProducts(ctx, row.productID)
			if err != nil {
				return nil, fmt.Errorf("row %d: fetch product %s: %w", row.row, row.productID, err)
			}
			if len(products) != 1 || !strings.EqualFold(products[0].ProductID, row.productID) {
				return nil, fmt.Errorf("row %d: product %q resolved to %d matching records", row.row, row.productID, len(products))
			}
			product = products[0]
			productCache[row.productID] = product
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
			attributes := make(map[string]interface{})
			for name := range product.VariantDimensions {
				if name != "size" && row.fields[name] != "" {
					attributes[name] = row.fields[name]
				}
				for _, name := range []string{"color", "print"} {
					if row.fields[name] != "" {
						attributes[name] = row.fields[name]
					}
				}
			}
			if size != "" {
				attributes["size"] = size
			}
			var variant pkg.StockVariant
			if row.sku == "" {
				var err error
				variant, err = resolveCSVVariant(productStock, attributes)
				if err != nil {
					return nil, fmt.Errorf("row %d: %w", row.row, err)
				}
				for key, value := range variant.Attributes {
					if _, exists := attributes[key]; !exists {
						attributes[key] = value
					}
				}
			} else {
				variant.SKU = row.sku
				found := false
				for _, stock := range productStock {
					for _, existing := range stock.Variants {
						if strings.EqualFold(existing.SKU, row.sku) {
							variant = existing
							found = true
							for name, value := range existing.Attributes {
								if actual, exists := attributes[name]; exists &&
									!strings.EqualFold(strings.TrimSpace(fmt.Sprint(actual)), strings.TrimSpace(fmt.Sprint(value))) {
									return nil, fmt.Errorf("row %d: SKU %q has conflicting stock attribute %s", row.row, row.sku, name)
								}
								if _, exists := attributes[name]; !exists {
									attributes[name] = value
								}
							}
						}
					}
				}
				if !found && row.invoiceType != "purchase-invoice" {
					return nil, fmt.Errorf("row %d: SKU %q not found in stock for sale", row.row, row.sku)
				}
			}
			for name := range attributes {
				if _, exists := product.VariantDimensions[name]; !exists {
					return nil, fmt.Errorf("row %d: product %q has no %q dimension", row.row, row.productID, name)
				}
			}
			if err := pkg.ValidateVariant(product, pkg.ProductVariant{SKU: variant.SKU, Attributes: attributes}); err != nil {
				return nil, fmt.Errorf("row %d: %w", row.row, err)
			}
			if strings.TrimSpace(product.StockUnit.CanonicalUnit) == "" {
				return nil, fmt.Errorf("row %d: product %q has no canonical stock unit", row.row, row.productID)
			}
			for _, catalogVariant := range product.Variants {
				if !strings.EqualFold(catalogVariant.SKU, variant.SKU) {
					continue
				}
				for name, value := range attributes {
					if fixed, exists := catalogVariant.Attributes[name]; exists &&
						!strings.EqualFold(strings.TrimSpace(fmt.Sprint(value)), strings.TrimSpace(fmt.Sprint(fixed))) {
						return nil, fmt.Errorf("row %d: SKU %q has conflicting %s", row.row, variant.SKU, name)
					}
				}
			}
			total := row.price * quantity
			currency := row.currency
			if currency == "" {
				currency = variant.Pricing.Currency
			}
			group.invoice.Items = append(group.invoice.Items, pkg.InvoiceLine{
				ProductID:  row.productID,
				SKU:        variant.SKU,
				Name:       product.Name,
				Attributes: attributes,
				Quantity:   pkg.Quantity{Value: pkg.Decimal(strconv.Itoa(quantity)), CanonicalUnit: product.StockUnit.CanonicalUnit},
				Pricing: pkg.InvoicePricing{
					Currency: currency,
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

func resolveCSVVariant(products []pkg.StockProduct, attributes map[string]interface{}) (pkg.StockVariant, error) {
	var candidates []pkg.StockVariant
	for _, product := range products {
		for _, variant := range product.Variants {
			matches := true
			for name, value := range attributes {
				actual, exists := variant.Attributes[name]
				if !exists || !strings.EqualFold(strings.TrimSpace(fmt.Sprint(actual)), strings.TrimSpace(fmt.Sprint(value))) {
					matches = false
					break
				}
			}
			if matches {
				candidates = append(candidates, variant)
			}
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
		return pkg.StockVariant{}, fmt.Errorf("no stock SKU matches attributes %v; specify SKU for a new purchase variant", attributes)
	}
	return pkg.StockVariant{}, fmt.Errorf("attributes %v match multiple SKUs: %s", attributes, strings.Join(skus, ", "))
}

func jsonNumber(value int) json.Number {
	return json.Number(strconv.Itoa(value))
}
