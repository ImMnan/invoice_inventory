package pkg

import (
	"math/big"
	"os"
	"path/filepath"
	"testing"
)

func testUnitRegistry(t *testing.T) *UnitRegistry {
	t.Helper()
	registry, err := NewUnitRegistry(map[string]Unit{
		"piece": {Dimension: "count", Symbol: "pc", BaseUnit: true, FactorToBase: "1"},
		"kg":    {Dimension: "mass", Symbol: "kg", BaseUnit: true, FactorToBase: "1"},
		"g":     {Dimension: "mass", Symbol: "g", BaseUnit: false, FactorToBase: "0.001"},
		"m":     {Dimension: "length", Symbol: "m", BaseUnit: true, FactorToBase: "1"},
		"cm":    {Dimension: "length", Symbol: "cm", BaseUnit: false, FactorToBase: "0.01"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

func TestExactUnitConversion(t *testing.T) {
	registry := testUnitRegistry(t)
	tests := []struct {
		value, from, to, want string
	}{
		{"5000", "g", "kg", "5"},
		{"100", "cm", "m", "1"},
		{"3", "piece", "piece", "3"},
	}
	for _, test := range tests {
		got, err := registry.Convert(test.value, test.from, test.to)
		if err != nil {
			t.Fatalf("convert %s %s to %s: %v", test.value, test.from, test.to, err)
		}
		if FormatDecimal(got) != test.want {
			t.Fatalf("convert %s %s to %s = %s, want %s", test.value, test.from, test.to, FormatDecimal(got), test.want)
		}
	}
	if _, err := registry.Convert("1", "kg", "m"); err == nil {
		t.Fatal("expected incompatible-dimension conversion error")
	}
	if _, err := registry.Convert("1", "kg", "unknown"); err == nil {
		t.Fatal("expected unknown-unit conversion error")
	}
}

func TestSKUAndVariantResolution(t *testing.T) {
	product := ProductCatalogItem{
		ProductID: "CO180G-RG",
		StockUnit: StockUnit{CanonicalUnit: "piece"},
		VariantDimensions: map[string]VariantDimension{
			"color": {Type: "string", Required: true},
			"size":  {Type: "string", Required: true, Allowed: []string{"xs", "s", "m", "l"}},
		},
		Variants: []ProductVariant{
			{SKU: "CO180G-RG-BLACK-M", Attributes: map[string]interface{}{"color": "black", "size": "m"}},
		},
	}
	resolved, err := ResolveVariantSKU(product, "CO180G-RG-BLK-M", map[string]interface{}{"color": "black", "size": "m"})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.SKU != "CO180G-RG-BLACK-M" {
		t.Fatalf("resolved SKU = %q", resolved.SKU)
	}
	if NormalizeVariantToken("BLK") != "black" {
		t.Fatal("BLK alias was not normalized")
	}
	if err := ValidateVariant(product, product.Variants[0]); err != nil {
		t.Fatal(err)
	}
}

func TestCompletedAndPendingMovementSemantics(t *testing.T) {
	registry := testUnitRegistry(t)
	stock := map[string]*big.Rat{
		"CO180G-RG-BLACK-M": new(big.Rat).SetInt64(10),
	}
	pending := Movement{
		ID: "pending", Status: MovementInProgress, SKU: "CO180G-RG-BLK-M",
		Quantity: MovementQuantity{Canonical: Quantity{Value: "-5", CanonicalUnit: "piece"}},
	}
	updated, err := ApplyCompletedMovements(registry, stock, pending)
	if err != nil {
		t.Fatal(err)
	}
	if updated["CO180G-RG-BLACK-M"].Cmp(big.NewRat(10, 1)) != 0 {
		t.Fatal("pending movement changed stock")
	}
	complete := Movement{
		ID: "complete", Status: MovementComplete, SKU: "CO180G-RG-BLK-M",
		Quantity: MovementQuantity{Canonical: Quantity{Value: "-5", CanonicalUnit: "piece"}},
	}
	updated, err = ApplyCompletedMovements(registry, stock, complete)
	if err != nil {
		t.Fatal(err)
	}
	if updated["CO180G-RG-BLACK-M"].Cmp(big.NewRat(5, 1)) != 0 {
		t.Fatal("complete sale did not reduce stock")
	}
	complete.Quantity.Canonical.Value = "-20"
	if _, err := ApplyCompletedMovements(registry, stock, complete); err == nil {
		t.Fatal("expected insufficient-stock rejection")
	}
}

func TestServiceValidationIsAllOrNothing(t *testing.T) {
	service := ServiceDefinition{
		ServiceID: "STITCH",
		Inputs: []ServiceQuantity{
			{ProductID: "fabric", Quantity: "2"},
			{ProductID: "rib", Quantity: "1"},
		},
		Outputs: []ServiceQuantity{{ProductID: "shirt", Quantity: "1"}},
	}
	stock := map[string]*big.Rat{
		"fabric": new(big.Rat).SetInt64(5),
		"rib":    new(big.Rat).SetInt64(0),
	}
	before := new(big.Rat).Set(stock["fabric"])
	if _, err := ExecuteService(service, stock); err == nil {
		t.Fatal("expected insufficient rib stock")
	}
	if stock["fabric"].Cmp(before) != 0 {
		t.Fatal("failed service partially consumed stock")
	}
	stock["rib"].SetInt64(1)
	updated, err := ExecuteService(service, stock)
	if err != nil {
		t.Fatal(err)
	}
	if updated["fabric"].Cmp(big.NewRat(3, 1)) != 0 ||
		updated["rib"].Cmp(big.NewRat(0, 1)) != 0 ||
		updated["shirt"].Cmp(big.NewRat(1, 1)) != 0 {
		t.Fatalf("unexpected service stock: %v", updated)
	}
}

func TestAtomicWrite(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "inventory.json")
	if err := AtomicWriteFile(path, []byte(`[{"type":"in_stock"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != `[{"type":"in_stock"}]` {
		t.Fatalf("atomic write = %q, %v", data, err)
	}
}
