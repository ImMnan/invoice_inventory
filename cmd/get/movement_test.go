package get

import (
	"bytes"
	"encoding/csv"
	"reflect"
	"testing"

	"github.com/immnan/invoice_invoice/pkg"
)

func TestPrintMovementsDefaultOutputHasHeadingsAndAttributeColumns(t *testing.T) {
	movements := []pkg.Movement{
		{
			ID: "IN-1", Type: "purchase", Status: pkg.MovementComplete,
			ProductID: "TEE", SKU: "TEE-BLACK-M",
			Attributes: map[string]interface{}{"color": "black", "size": "m"},
			Quantity: pkg.MovementQuantity{
				Canonical: pkg.Quantity{Value: "3", CanonicalUnit: "piece"},
			},
			LocationID: "warehouse", ReferenceType: "invoice", ReferenceID: "INV-1",
			Timestamp: "2027-01-02T00:00:00Z", CreatedBy: "operator",
		},
	}

	var output bytes.Buffer
	if err := printMovements(&output, movements, true, false); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	wantHeader := []string{"ID", "TYPE", "STATUS", "PRODUCT_ID", "COLOR", "SIZE", "QUANTITY", "UNIT"}
	if !reflect.DeepEqual(rows[0], wantHeader) {
		t.Fatalf("default header = %#v, want %#v", rows[0], wantHeader)
	}
	wantRow := []string{"IN-1", "purchase", "complete", "TEE", "black", "m", "3", "piece"}
	if !reflect.DeepEqual(rows[1], wantRow) {
		t.Fatalf("default row = %#v, want %#v", rows[1], wantRow)
	}
}

func TestPrintMovementsWideOutputIncludesSKUAndMovementDetails(t *testing.T) {
	movements := []pkg.Movement{{
		ID: "OUT-1", Type: "sale", Status: pkg.MovementComplete,
		ProductID: "TEE", SKU: "TEE-BLACK-M",
		Attributes: map[string]interface{}{"color": "black"},
		Quantity: pkg.MovementQuantity{
			Original:  pkg.Quantity{Value: "1", Unit: "piece"},
			Canonical: pkg.Quantity{Value: "-1", Unit: "piece"},
		},
		LocationID: "warehouse", ReferenceType: "invoice", ReferenceID: "INV-2",
		Timestamp: "2027-01-02T00:00:00Z", CreatedBy: "operator",
	}}

	var output bytes.Buffer
	if err := printMovements(&output, movements, true, true); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	wantHeader := []string{
		"ID", "TYPE", "STATUS", "PRODUCT_ID", "SKU", "COLOR", "QUANTITY", "UNIT",
		"ORIGINAL_QUANTITY", "ORIGINAL_UNIT", "LOCATION_ID", "REFERENCE_TYPE",
		"REFERENCE_ID", "TIMESTAMP", "CREATED_BY",
	}
	if !reflect.DeepEqual(rows[0], wantHeader) {
		t.Fatalf("wide header = %#v, want %#v", rows[0], wantHeader)
	}
	wantRow := []string{
		"OUT-1", "sale", "complete", "TEE", "TEE-BLACK-M", "black", "-1", "piece",
		"1", "piece", "warehouse", "invoice", "INV-2", "2027-01-02T00:00:00Z", "operator",
	}
	if !reflect.DeepEqual(rows[1], wantRow) {
		t.Fatalf("wide row = %#v, want %#v", rows[1], wantRow)
	}
}
