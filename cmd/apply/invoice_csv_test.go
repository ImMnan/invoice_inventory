package apply

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/immnan/invoice_invoice/pkg"
)

func TestApplyInvoiceCSVPostsResolvedVariantInvoice(t *testing.T) {
	csvPath := filepath.Join(t.TempDir(), "sale.csv")
	csvData := "Type,Invoice,For,Product_Id,Date,Price,Gst,Print,Color,XS,S,M,L,XL,2XL,3XL,4XL,Quantity\n" +
		"proforma,INV-1,SK-OFFICE,TEE,2027-01-02,300,5,Floral,black,,0,2,,,,,,2\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0600); err != nil {
		t.Fatal(err)
	}
	var posted pkg.Invoice
	var postedPayload json.RawMessage
	postCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.Method + " " + request.URL.Path {
		case "GET /lvs-go/customers/":
			_, _ = writer.Write([]byte(`[{"customer_id":"SK-OFFICE","name":"Office","address":"Bilimora"}]`))
		case "GET /lvs-go/product/TEE":
			_, _ = writer.Write([]byte(`{"product_id":"TEE","name":"T-shirt","stock_unit":{"canonical_unit":"piece"},"variant_dimensions":{"color":{"type":"string","required":true},"size":{"type":"string","required":true,"allowed_values":["m"]},"print":{"type":"string","required":false}}}`))
		case "GET /lvs-go/stock/TEE":
			if request.URL.Query().Get("color") != "" {
				t.Error("stock lookup should fetch product variants without a lossy filter")
			}
			_, _ = writer.Write([]byte(`[{"product_id":"TEE","variants":[{"sku":"TEE-BLACK-M-FLORAL","attributes":{"color":"black","size":"m","print":"Floral"},"quantity":{"value":"10","canonical_unit":"piece"},"pricing":{"currency":"INR","price":150,"cost":100}},{"sku":"TEE-BLACK-M-PLAIN","attributes":{"color":"black","size":"m","print":"plain"},"quantity":{"value":"10","canonical_unit":"piece"},"pricing":{"currency":"INR","price":150,"cost":100}}]}]`))
		case "POST /lvs-go/invoices/INV-1":
			postCount++
			if err := json.NewDecoder(request.Body).Decode(&postedPayload); err != nil {
				t.Error(err)
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			writer.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	t.Setenv(pkg.APIBaseURLEnv, server.URL+"/lvs-go")

	var preview bytes.Buffer
	handled, err := applyInvoiceCSVAPI(&preview, csvPath, false, false)
	if err != nil || !handled {
		t.Fatalf("preview = %q, handled=%v, err=%v", preview.String(), handled, err)
	}
	if postCount != 0 || !strings.Contains(preview.String(), "Preview only") {
		t.Fatalf("unexpected preview behavior: %q, posts=%d", preview.String(), postCount)
	}
	var output bytes.Buffer
	handled, err = applyInvoiceCSVAPI(&output, csvPath, true, false)
	if err != nil || !handled {
		t.Fatalf("apply = %q, handled=%v, err=%v", output.String(), handled, err)
	}
	if err := json.Unmarshal(postedPayload, &posted); err != nil {
		t.Fatal(err)
	}
	if postCount != 1 || posted.InvoiceID != "INV-1" || posted.Type != "Sales_Invoice" ||
		posted.For.ID != "SK-OFFICE" || len(posted.Items) != 1 {
		t.Fatalf("unexpected posted invoice: %+v", posted)
	}
	item := posted.Items[0]
	if item.SKU != "TEE-BLACK-M-FLORAL" || item.Name != "T-shirt" || item.Quantity.Value != "2" ||
		item.Attributes["print"] != "Floral" || item.Pricing.Total != "600" || item.TaxAmount != 30 {
		t.Fatalf("unexpected invoice item: %+v", item)
	}
	var payloadFields map[string]json.RawMessage
	if err := json.Unmarshal(postedPayload, &payloadFields); err != nil {
		t.Fatal(err)
	}
	if _, exists := payloadFields["tax_amount"]; exists {
		t.Fatal("invoice payload should not contain a top-level tax_amount")
	}
	var itemFields []map[string]json.RawMessage
	if err := json.Unmarshal(payloadFields["items"], &itemFields); err != nil {
		t.Fatal(err)
	}
	var taxAmount int
	if err := json.Unmarshal(itemFields[0]["tax_amount"], &taxAmount); err != nil || taxAmount != 30 {
		t.Fatalf("item tax_amount = %d, err=%v; want 30", taxAmount, err)
	}
}

func TestInvoiceCSVRejectsAmbiguousVariantInsteadOfGuessing(t *testing.T) {
	csvPath := filepath.Join(t.TempDir(), "sale.csv")
	csvData := "Type,Invoice,For,Product_Id,Price,Color,M,Quantity\nproforma,INV-2,SK-OFFICE,TEE,300,black,1,1\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/lvs-go/customers/" {
			_, _ = writer.Write([]byte(`[{"customer_id":"SK-OFFICE","name":"Office"}]`))
			return
		}
		if request.URL.Path == "/lvs-go/product/TEE" {
			_, _ = writer.Write([]byte(`{"product_id":"TEE","name":"T-shirt","stock_unit":{"canonical_unit":"piece"},"variant_dimensions":{"color":{"type":"string","required":true},"size":{"type":"string","required":true,"allowed_values":["m"]}}}`))
			return
		}
		if request.URL.Path == "/lvs-go/stock/TEE" {
			_, _ = writer.Write([]byte(`[{"product_id":"TEE","variants":[{"sku":"TEE-BLACK-M1","attributes":{"color":"black","size":"m"}},{"sku":"TEE-BLACK-M2","attributes":{"color":"black","size":"m"}}]}]`))
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()
	t.Setenv(pkg.APIBaseURLEnv, server.URL+"/lvs-go")
	handled, err := applyInvoiceCSVAPI(&bytes.Buffer{}, csvPath, false, false)
	if !handled || err == nil || !strings.Contains(err.Error(), "multiple SKUs") {
		t.Fatalf("expected ambiguous SKU error, handled=%v err=%v", handled, err)
	}
}

func TestPurchaseCSVAllowsNewSKUAndValidatesProductDimensions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/lvs-go/customers/":
			_, _ = writer.Write([]byte(`[{"customer_id":"SUPPLIER","name":"Supplier"}]`))
		case "/lvs-go/product/TEE":
			_, _ = writer.Write([]byte(`{"product_id":"TEE","name":"T-shirt","stock_unit":{"canonical_unit":"piece"},"variant_dimensions":{"color":{"type":"string","required":true},"size":{"type":"string","required":true,"allowed_values":["m","l"]},"print":{"type":"string","required":false}},"variants":[]}`))
		case "/lvs-go/stock/TEE":
			_, _ = writer.Write([]byte(`[]`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	client, err := pkg.NewAPIClient(server.URL+"/lvs-go", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	csvData := "Type,Invoice,For,Product_Id,SKU,Currency,Price,Gst,Print,Color,Size,Quantity\n" +
		"purchase-invoice,INV-1,SUPPLIER,TEE,TEE-BLUE-L-PLAIN,INR,150,5,plain,blue,l,10\n"
	rows, _, err := parseInvoiceCSV(strings.NewReader(csvData))
	if err != nil {
		t.Fatal(err)
	}
	invoices, err := buildInvoicesFromCSV(context.Background(), client, rows)
	if err != nil {
		t.Fatal(err)
	}
	item := invoices[0].Items[0]
	if item.SKU != "TEE-BLUE-L-PLAIN" || item.Name != "T-shirt" ||
		item.Attributes["print"] != "plain" || item.Attributes["size"] != "l" ||
		item.Quantity.CanonicalUnit != "piece" || item.Pricing.Currency != "INR" {
		t.Fatalf("unexpected new SKU item: %+v", item)
	}
	rows[0].quantities = map[string]int{"xl": 10}
	if _, err := buildInvoicesFromCSV(context.Background(), client, rows); err == nil || !strings.Contains(err.Error(), "invalid size") {
		t.Fatalf("expected invalid size error, got %v", err)
	}
	rows[0].invoiceType = "proforma"
	if _, err := buildInvoicesFromCSV(context.Background(), client, rows); err == nil || !strings.Contains(err.Error(), "not found in stock") {
		t.Fatalf("expected missing stock error for sale, got %v", err)
	}
}

func TestInvoiceCSVRejectsSingleSKUForMultipleSizes(t *testing.T) {
	csvData := "Type,Invoice,For,Product_Id,SKU,Price,Color,M,L\n" +
		"purchase-invoice,INV-1,SUPPLIER,TEE,TEE-BLUE,150,blue,1,1\n"
	_, _, err := parseInvoiceCSV(strings.NewReader(csvData))
	if err == nil || !strings.Contains(err.Error(), "single size") {
		t.Fatalf("expected single-size SKU error, got %v", err)
	}
}

func TestResolveInvoicePartyMatchesNameFromCustomerCollection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != "/lvs-go/customers/" || request.URL.RawQuery != "" {
			t.Errorf("unexpected customer request: %s %s?%s", request.Method, request.URL.Path, request.URL.RawQuery)
		}
		_, _ = writer.Write([]byte(`[{"customer_id":"SK21-002","name":"GJ_21","address":"Bilimora","contact":"8000302065"}]`))
	}))
	defer server.Close()
	client, err := pkg.NewAPIClient(server.URL+"/lvs-go", server.Client())
	if err != nil {
		t.Fatal(err)
	}

	party, err := resolveInvoiceParty(context.Background(), client, "gj_21", make(map[string]pkg.InvoiceParty))
	if err != nil {
		t.Fatal(err)
	}
	if party.ID != "SK21-002" || party.Name != "GJ_21" || party.Address != "Bilimora" || party.Contact != "8000302065" {
		t.Fatalf("unexpected resolved party: %+v", party)
	}
}
