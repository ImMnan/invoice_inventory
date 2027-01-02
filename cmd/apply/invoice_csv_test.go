package apply

import (
	"bytes"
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
	postCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.Method + " " + request.URL.Path {
		case "GET /lvs-go/customers/SK-OFFICE":
			_, _ = writer.Write([]byte(`[{"customer_id":"SK-OFFICE","name":"Office","address":"Bilimora"}]`))
		case "GET /lvs-go/stock/TEE":
			if request.URL.Query().Get("color") != "" {
				t.Error("stock lookup should fetch product variants without a lossy filter")
			}
			_, _ = writer.Write([]byte(`[{"product_id":"TEE","variants":[{"sku":"TEE-BLACK-M","attributes":{"color":"black","size":"m"},"quantity":{"value":"10","canonical_unit":"piece"},"pricing":{"currency":"INR","price":150,"cost":100}}]}]`))
		case "POST /lvs-go/invoices/INV-1":
			postCount++
			if err := json.NewDecoder(request.Body).Decode(&posted); err != nil {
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
	if postCount != 1 || posted.InvoiceID != "INV-1" || posted.Type != "Sales_Invoice" ||
		posted.For.ID != "SK-OFFICE" || len(posted.Items) != 1 {
		t.Fatalf("unexpected posted invoice: %+v", posted)
	}
	item := posted.Items[0]
	if item.SKU != "TEE-BLACK-M" || item.Quantity.Value != "2" ||
		item.Attributes["print"] != "Floral" || item.Pricing.Total != "600" {
		t.Fatalf("unexpected invoice item: %+v", item)
	}
}

func TestInvoiceCSVRejectsAmbiguousVariantInsteadOfGuessing(t *testing.T) {
	csvPath := filepath.Join(t.TempDir(), "sale.csv")
	csvData := "Type,Invoice,For,Product_Id,Price,Color,M,Quantity\nproforma,INV-2,SK-OFFICE,TEE,300,black,1,1\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/lvs-go/customers/SK-OFFICE" {
			_, _ = writer.Write([]byte(`[{"customer_id":"SK-OFFICE","name":"Office"}]`))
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
