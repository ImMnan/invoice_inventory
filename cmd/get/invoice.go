package get

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"text/tabwriter"

	"github.com/immnan/invoice_invoice/pkg"
	"github.com/spf13/cobra"
)

var invoiceCmd = &cobra.Command{
	Use:     "invoice [invoice_id]",
	Short:   "Get invoices from the inventory API",
	Aliases: []string{"invoices", "inv"},
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := ""
		if len(args) > 0 {
			key = args[0]
		}
		query := make(url.Values)
		for _, name := range []string{"for", "sales", "purchase", "isPaid", "product_id"} {
			value, _ := cmd.Flags().GetString(name)
			if value != "" {
				query.Set(name, value)
			}
		}
		client, err := pkg.DefaultAPIClient()
		if err != nil {
			return err
		}
		invoices, err := client.GetInvoices(context.Background(), key, query)
		if err != nil {
			return err
		}
		writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		fmt.Fprintln(writer, "INVOICE\tFOR\tTYPE\tITEMS\tAMOUNT\tDATE\tIS PAID")
		for _, invoice := range invoices {
			fmt.Fprintf(writer, "%s\t%s\t%s\t%d\t%d\t%s\t%t\n",
				invoice.InvoiceID, invoice.For.Name, invoice.Type, len(invoice.Items),
				invoice.Amount, invoice.Date, invoice.IsPaid)
		}
		return writer.Flush()
	},
}

func init() {
	GetCmd.AddCommand(invoiceCmd)
	invoiceCmd.Flags().Bool("csv", false, "Output in CSV format")
	invoiceCmd.Flags().IntP("month", "m", 0, "Reserved for compatibility; invoices are served by the API")
	invoiceCmd.Flags().String("for", "", "Filter by customer name or ID")
	invoiceCmd.Flags().String("sales", "", "Filter sales invoices")
	invoiceCmd.Flags().String("purchase", "", "Filter purchase invoices")
	invoiceCmd.Flags().String("isPaid", "", "Filter by payment status")
	invoiceCmd.Flags().String("product_id", "", "Filter by product ID")
}

func PrintInvoice(formatCSV bool, invoiceIDs []string, month int) error {
	if month < 0 || month > 13 {
		return fmt.Errorf("month must be between 0 and 13")
	}
	client, err := pkg.DefaultAPIClient()
	if err != nil {
		return err
	}
	for _, id := range invoiceIDs {
		invoices, err := client.GetInvoices(context.Background(), strings.TrimSpace(id), nil)
		if err != nil {
			return err
		}
		if len(invoices) == 0 {
			return fmt.Errorf("no invoice found with invoice ID %s", id)
		}
		for _, invoice := range invoices {
			fmt.Printf("INVOICE\t%s\nFOR\t%s\nTYPE\t%s\nAMOUNT\t%d\n",
				invoice.InvoiceID, invoice.For.Name, invoice.Type, invoice.Amount)
			for _, line := range invoice.Items {
				fmt.Printf("%s\t%s\t%s %s\t%s\n",
					line.ProductID, line.SKU, line.Quantity.Value,
					line.Quantity.CanonicalUnit, line.Pricing.Total)
			}
		}
	}
	return nil
}
