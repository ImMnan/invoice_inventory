package get

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestStockDesignFilter(t *testing.T) {
	filter := StockFilter{ProductID: "TEE", PrintFlag: "floral", ColorFlag: "RED"}
	if !filter.shouldShowStockProduct(Stocks{Type: "in_stock"}, ProductStruct{ProductID: "TEE"}) ||
		!filter.shouldShowPrintedProduct(ProductStruct{Print: "Floral"}) || !filter.shouldShowColor("red") {
		t.Fatal("matching product, design and color were excluded")
	}
	if filter.shouldShowPrintedProduct(ProductStruct{}) || filter.shouldShowStockProduct(Stocks{Type: "in_stock"}, ProductStruct{ProductID: "OTHER"}) {
		t.Fatal("nonmatching product or design was included")
	}
	if (StockFilter{Printed: true}).shouldShowPrintedProduct(ProductStruct{Print: "plain"}) {
		t.Fatal("plain stock should not count as printed")
	}
	if !(StockFilter{PrintFlag: "plain"}).shouldShowPrintedProduct(ProductStruct{}) {
		t.Fatal("legacy empty print should match plain")
	}
}

func TestStockRowsSortByProductThenDesignThenColor(t *testing.T) {
	rows := []stockRow{
		{product: ProductStruct{ProductID: "A", Print: "Zebra"}, color: "blue"},
		{product: ProductStruct{ProductID: "A", Print: "Floral"}, color: "red"},
		{product: ProductStruct{ProductID: "Z", Print: "Floral"}, color: "blue"},
		{product: ProductStruct{ProductID: "B", Print: "Floral"}, color: "blue"},
		{product: ProductStruct{ProductID: "A", Print: "Floral"}, color: "blue"},
		{product: ProductStruct{ProductID: "A", Print: "Zebra"}, color: "red"},
	}
	sortStockRows(rows)
	want := []struct{ productID, design, color string }{
		{"A", "Floral", "blue"},
		{"A", "Floral", "red"},
		{"A", "Zebra", "blue"},
		{"A", "Zebra", "red"},
		{"B", "Floral", "blue"},
		{"Z", "Floral", "blue"},
	}
	for index, expected := range want {
		row := rows[index]
		if row.product.ProductID != expected.productID || row.product.Print != expected.design || row.color != expected.color {
			t.Fatalf("row %d = %s/%s/%s, want %s/%s/%s", index,
				row.product.ProductID, row.product.Print, row.color,
				expected.productID, expected.design, expected.color)
		}
	}
}

func TestStockHistoryCSV(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Chdir(dir)

	design := `Floral, "Blue"`
	printed := ProductStruct{ProductID: "TEE", Print: design, Color: map[string][]int{"red": {1, 2}, "blue": {8}}}
	plain := ProductStruct{ProductID: "TEE", Color: map[string][]int{"red": {2}}}
	job := ProductStruct{ProductID: "JOB_TEE", Color: map[string][]int{"red": {3, 4}}}
	stocks := []Stocks{
		{Type: "purchase", Invoice: "P,1", Product: []ProductStruct{printed, plain}},
		{Type: "purchase", Invoice: "P2", Product: []ProductStruct{job}},
		{Type: "sale", Invoice: "S1", Product: []ProductStruct{plain}},
		{Type: "job_sale", Invoice: "J1", Product: []ProductStruct{job}},
		{Type: "in_stock", Product: []ProductStruct{plain}},
	}
	data, err := json.Marshal(stocks)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("inventory.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	config := "data:\n  inventoryData: inventory.json\n"
	if err := os.WriteFile("lvsConfig.yaml", []byte(config), 0600); err != nil {
		t.Fatal(err)
	}

	run := func(t *testing.T, args ...string) string {
		t.Helper()
		cmd := &cobra.Command{Use: "get"}
		cmd.AddCommand(newPurchaseCommand(), newSaleCommand())
		var output bytes.Buffer
		cmd.SetOut(&output)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		return output.String()
	}
	header := []string{"PRODUCTID", "INVOICE", "TYPE", "COLOR", "DESIGN", "XS", "S", "M", "L", "XL", "2X", "3X", "4X", "TOTAL"}
	tests := []struct {
		name string
		args []string
		want [][]string
	}{
		{"filtered purchase", []string{"pr", "TEE", "--csv", "--color", "RED", "--printed"}, [][]string{
			header,
			{"TEE", "P,1", "purchase", "red", design, "1", "2", "0", "0", "0", "0", "0", "0", "3"},
			{"FINAL", "", "", "", "", "1", "2", "0", "0", "0", "0", "0", "0", "3"},
		}},
		{"sale and job sale", []string{"sl", "--csv", "--print", "plain"}, [][]string{
			header,
			{"TEE", "S1", "sale", "red", "plain", "2", "0", "0", "0", "0", "0", "0", "0", "2"},
			{"JOB_TEE", "J1", "job_sale", "red", "plain", "3", "4", "0", "0", "0", "0", "0", "0", "7"},
			{"FINAL", "", "", "", "", "5", "4", "0", "0", "0", "0", "0", "0", "9"},
		}},
		{"no matches", []string{"sl", "missing", "--csv"}, [][]string{
			header,
			{"FINAL", "", "", "", "", "0", "0", "0", "0", "0", "0", "0", "0", "0"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := csv.NewReader(strings.NewReader(run(t, tt.args...))).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(rows, tt.want) {
				t.Fatalf("CSV rows = %q, want %q", rows, tt.want)
			}
		})
	}
	t.Run("default table", func(t *testing.T) {
		output := run(t, "sl")
		lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
		if len(lines) != 5 || !reflect.DeepEqual(strings.Fields(lines[0]), header) ||
			!strings.HasPrefix(lines[3], "----------") ||
			strings.Join(strings.Fields(lines[4]), " ") != "FINAL 5 4 0 0 0 0 0 0 9" {
			t.Fatalf("unexpected default table:\n%s", output)
		}
	})
}
