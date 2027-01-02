package get

import (
	"bytes"
	"encoding/csv"
	"reflect"
	"testing"

	"github.com/immnan/invoice_invoice/pkg"
)

func TestPrintStockUsesAttributeColumnsAndHidesDetailsByDefault(t *testing.T) {
	products := []pkg.StockProduct{{
		ProductID: "TEE",
		Variants: []pkg.StockVariant{
			{
				SKU:        "TEE-BLACK-M",
				Attributes: map[string]interface{}{"color": "black", "size": "m"},
				Location:   "warehouse",
				Quantity:   pkg.Quantity{Value: "3", CanonicalUnit: "piece"},
				Pricing:    pkg.NormalizedMoney{Currency: "INR", Cost: "150", Price: "300"},
			},
			{
				SKU:        "TEE-RED-L",
				Attributes: map[string]interface{}{"color": "red", "size": "l", "print": "floral"},
				Quantity:   pkg.Quantity{Value: "2", CanonicalUnit: "piece"},
			},
		},
	}}

	var output bytes.Buffer
	if err := printStock(&output, products, true, false); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	wantHeader := []string{"PRODUCT_ID", "COLOR", "PRINT", "SIZE", "QUANTITY", "UNIT"}
	if !reflect.DeepEqual(rows[0], wantHeader) {
		t.Fatalf("default header = %#v, want %#v", rows[0], wantHeader)
	}
	wantFirst := []string{"TEE", "black", "", "m", "3", "piece"}
	if !reflect.DeepEqual(rows[1], wantFirst) {
		t.Fatalf("default row = %#v, want %#v", rows[1], wantFirst)
	}
}

func TestPrintStockWideIncludesSKUAndStockDetails(t *testing.T) {
	products := []pkg.StockProduct{{
		ProductID: "TEE",
		Variants: []pkg.StockVariant{{
			SKU:        "TEE-BLACK-M",
			Attributes: map[string]interface{}{"color": "black"},
			Location:   "warehouse",
			Quantity:   pkg.Quantity{Value: "3", CanonicalUnit: "piece"},
			Pricing:    pkg.NormalizedMoney{Currency: "INR", Cost: "150", Price: "300"},
		}},
	}}

	var output bytes.Buffer
	if err := printStock(&output, products, true, true); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	wantHeader := []string{"PRODUCT_ID", "SKU", "COLOR", "QUANTITY", "UNIT", "LOCATION", "CURRENCY", "COST", "PRICE"}
	if !reflect.DeepEqual(rows[0], wantHeader) {
		t.Fatalf("wide header = %#v, want %#v", rows[0], wantHeader)
	}
	wantRow := []string{"TEE", "TEE-BLACK-M", "black", "3", "piece", "warehouse", "INR", "150", "300"}
	if !reflect.DeepEqual(rows[1], wantRow) {
		t.Fatalf("wide row = %#v, want %#v", rows[1], wantRow)
	}
}
