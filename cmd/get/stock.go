package get

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/immnan/invoice_invoice/pkg"
	"github.com/spf13/cobra"
)

var variantFilterFlags = []string{"color", "size", "length", "width", "weight"}

var stockCmd = &cobra.Command{
	Use:   "stock [product_id]",
	Short: "Get normalized stock from the inventory API",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		asCSV, _ := cmd.Flags().GetBool("csv")
		output, _ := cmd.Flags().GetString("output")
		if output != "" && output != "wide" {
			return fmt.Errorf("unsupported output %q: use -o wide or omit --output", output)
		}
		productID := ""
		if len(args) == 1 {
			productID = args[0]
		}
		query := make(map[string][]string)
		for _, name := range variantFilterFlags {
			value, _ := cmd.Flags().GetString(name)
			if value != "" {
				query[name] = []string{value}
			}
		}
		client, err := pkg.DefaultAPIClient()
		if err != nil {
			return err
		}
		products, err := client.GetStock(context.Background(), productID, query)
		if err != nil {
			return err
		}
		return printStock(cmd.OutOrStdout(), products, asCSV, output == "wide")
	},
}

func init() {
	GetCmd.AddCommand(stockCmd)
	stockCmd.Flags().Bool("csv", false, "Output in CSV format")
	stockCmd.Flags().StringP("output", "o", "", "Use wide to show SKU, location, and pricing")
	for _, name := range variantFilterFlags {
		stockCmd.Flags().String(name, "", "Filter stock variants by "+name)
	}
}

func printStock(output io.Writer, products []pkg.StockProduct, asCSV, wide bool) error {
	var attributeSets []map[string]interface{}
	for _, product := range products {
		for _, variant := range product.Variants {
			attributeSets = append(attributeSets, variant.Attributes)
		}
	}
	attributes := attributeColumns(attributeSets...)

	header := []string{"PRODUCT_ID"}
	if wide {
		header = append(header, "SKU")
	}
	for _, name := range attributes {
		header = append(header, strings.ToUpper(name))
	}
	header = append(header, "QUANTITY", "UNIT")
	if wide {
		header = append(header, "LOCATION", "CURRENCY", "COST", "PRICE")
	}
	rows := [][]string{header}
	for _, product := range products {
		for _, variant := range product.Variants {
			row := []string{product.ProductID}
			if wide {
				row = append(row, variant.SKU)
			}
			row = append(row, attributeValues(variant.Attributes, attributes)...)
			row = append(row, string(variant.Quantity.Value), variant.Quantity.CanonicalUnit)
			if wide {
				row = append(row, variant.Location, variant.Pricing.Currency,
					string(variant.Pricing.Cost), string(variant.Pricing.Price))
			}
			rows = append(rows, row)
		}
	}
	if asCSV {
		writer := csv.NewWriter(output)
		if err := writer.WriteAll(rows); err != nil {
			return fmt.Errorf("writing stock CSV: %w", err)
		}
		return nil
	}

	writer := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		if _, err := fmt.Fprintln(writer, strings.Join(row, "\t")); err != nil {
			return fmt.Errorf("writing stock table: %w", err)
		}
	}
	if err := writer.Flush(); err != nil {
		return fmt.Errorf("writing stock table: %w", err)
	}
	return nil
}

func attributeColumns(attributeSets ...map[string]interface{}) []string {
	names := make(map[string]struct{})
	for _, attributes := range attributeSets {
		for name := range attributes {
			names[name] = struct{}{}
		}
	}
	columns := make([]string, 0, len(names))
	for name := range names {
		columns = append(columns, name)
	}
	sort.Strings(columns)
	return columns
}

func attributeValues(attributes map[string]interface{}, columns []string) []string {
	values := make([]string, 0, len(columns))
	for _, name := range columns {
		if value, exists := attributes[name]; exists {
			values = append(values, fmt.Sprint(value))
		} else {
			values = append(values, "")
		}
	}
	return values
}
