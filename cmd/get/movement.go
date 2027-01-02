package get

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/url"
	"strings"
	"text/tabwriter"

	"github.com/immnan/invoice_invoice/pkg"
	"github.com/spf13/cobra"
)

func newMovementCommand(resource, direction, short string, aliases ...string) *cobra.Command {
	command := &cobra.Command{
		Use:     resource + " [id|product_id]",
		Short:   short,
		Aliases: aliases,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			output, _ := command.Flags().GetString("output")
			if output != "" && output != "wide" {
				return fmt.Errorf("unsupported output %q: use -o wide or omit --output", output)
			}
			key := ""
			if len(args) > 0 {
				key = args[0]
			}
			query := make(url.Values)
			for _, name := range variantFilterFlags {
				value, _ := command.Flags().GetString(name)
				if value != "" {
					query.Set(name, value)
				}
			}
			client, err := pkg.DefaultAPIClient()
			if err != nil {
				return err
			}
			movements, err := client.GetMovements(context.Background(), direction, key, query)
			if err != nil {
				return err
			}
			asCSV, _ := command.Flags().GetBool("csv")
			return printMovements(command.OutOrStdout(), movements, asCSV, output == "wide")
		},
	}
	command.Flags().Bool("csv", false, "Output in CSV format")
	command.Flags().StringP("output", "o", "", "Use wide to show movement details")
	for _, name := range variantFilterFlags {
		command.Flags().String(name, "", "Filter movements by "+name)
	}
	return command
}

func printMovements(output io.Writer, movements []pkg.Movement, asCSV, wide bool) error {
	attributeSets := make([]map[string]interface{}, 0, len(movements))
	for _, movement := range movements {
		attributeSets = append(attributeSets, movement.Attributes)
	}
	attributes := attributeColumns(attributeSets...)

	header := []string{"ID", "TYPE", "STATUS", "PRODUCT_ID"}
	if wide {
		header = append(header, "SKU")
	}
	for _, name := range attributes {
		header = append(header, strings.ToUpper(name))
	}
	header = append(header, "QUANTITY", "UNIT")
	if wide {
		header = append(header, "ORIGINAL_QUANTITY", "ORIGINAL_UNIT", "LOCATION_ID",
			"REFERENCE_TYPE", "REFERENCE_ID", "TIMESTAMP", "CREATED_BY")
	}
	rows := [][]string{header}
	for _, movement := range movements {
		row := []string{
			movement.ID,
			movement.Type,
			string(movement.Status),
			movement.ProductID,
		}
		if wide {
			row = append(row, movement.SKU)
		}
		row = append(row, attributeValues(movement.Attributes, attributes)...)
		unit := movement.Quantity.Canonical.CanonicalUnit
		if unit == "" {
			unit = movement.Quantity.Canonical.Unit
		}
		row = append(row, string(movement.Quantity.Canonical.Value), unit)
		if wide {
			row = append(row, string(movement.Quantity.Original.Value), movement.Quantity.Original.Unit,
				movement.LocationID, movement.ReferenceType, movement.ReferenceID,
				movement.Timestamp, movement.CreatedBy)
		}
		rows = append(rows, row)
	}

	if asCSV {
		writer := csv.NewWriter(output)
		if err := writer.WriteAll(rows); err != nil {
			return fmt.Errorf("writing movement CSV: %w", err)
		}
		return nil
	}
	writer := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		if _, err := fmt.Fprintln(writer, strings.Join(row, "\t")); err != nil {
			return fmt.Errorf("writing movement output: %w", err)
		}
	}
	if err := writer.Flush(); err != nil {
		return fmt.Errorf("writing movement output: %w", err)
	}
	return nil
}
