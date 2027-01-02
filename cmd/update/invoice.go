package update

import (
	"context"
	"fmt"
	"strings"

	"github.com/immnan/invoice_invoice/pkg"
	"github.com/spf13/cobra"
)

var invoiceCmd = &cobra.Command{
	Use:     "invoice <invoice_id> [invoice_id ...]",
	Short:   "Update invoice payment information through the API",
	Aliases: []string{"invoices", "inv"},
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		month, _ := cmd.Flags().GetInt("month")
		pay, _ := cmd.Flags().GetInt("pay")
		paid, _ := cmd.Flags().GetBool("paid")
		return updateInvoiceById(args, month, pay, paid)
	},
}

func init() {
	UpdateCmd.AddCommand(invoiceCmd)
	invoiceCmd.Flags().IntP("month", "m", 0, "Reserved for compatibility; invoices are served by the API")
	invoiceCmd.Flags().IntP("pay", "p", 0, "Update payment received for the invoice")
	invoiceCmd.Flags().Bool("paid", false, "Confirm all payment received")
}

func updateInvoiceById(invoiceIDs []string, month, pay int, paid bool) error {
	if paid && pay != 0 {
		return fmt.Errorf("--pay and --paid cannot be used together")
	}
	if !paid && pay == 0 {
		return fmt.Errorf("provide either --pay or --paid")
	}
	if pay != 0 && len(invoiceIDs) != 1 {
		return fmt.Errorf("--pay can only be used with one invoice ID")
	}
	if month < 0 || month > 13 {
		return fmt.Errorf("month must be between 0 and 13")
	}
	client, err := pkg.DefaultAPIClient()
	if err != nil {
		return err
	}
	for _, invoiceID := range invoiceIDs {
		invoices, err := client.GetInvoices(context.Background(), strings.TrimSpace(invoiceID), nil)
		if err != nil {
			return err
		}
		if len(invoices) != 1 {
			return fmt.Errorf("expected one invoice for ID %s, got %d", invoiceID, len(invoices))
		}
		invoice := invoices[0]
		if paid {
			invoice.IsPaid = true
		} else {
			invoice.PartialPayment += pay
			if invoice.PartialPayment >= invoice.Amount {
				invoice.IsPaid = true
			}
		}
		if err := client.CreateInvoice(context.Background(), invoice); err != nil {
			return fmt.Errorf("updating invoice %s: %w", invoiceID, err)
		}
	}
	fmt.Printf("Updated %d invoice(s) successfully\n", len(invoiceIDs))
	return nil
}
