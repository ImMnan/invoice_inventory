package apply

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/immnan/invoice_invoice/pkg"
	"github.com/spf13/cobra"
)

var ApplyCmd = ApplyCommand()

func ApplyCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Create API resources from JSON or bank-statement data",
		RunE: func(cmd *cobra.Command, args []string) error {
			path, _ := cmd.Flags().GetString("file")
			approve, _ := cmd.Flags().GetBool("approve")
			asCSV, _ := cmd.Flags().GetBool("csv")
			account, _ := cmd.Flags().GetString("account")
			resource, _ := cmd.Flags().GetString("resource")
			hdfc, _ := cmd.Flags().GetBool("hdfc")
			month, _ := cmd.Flags().GetInt("month")
			color, _ := cmd.Flags().GetString("color")
			printName, _ := cmd.Flags().GetString("print")
			if month < 0 || month > 13 {
				return fmt.Errorf("month must be between 0 and 13")
			}
			if path == "" {
				if hdfc {
					return fmt.Errorf("--file is required with --hdfc")
				}
				return cmd.Help()
			}
			if hdfc {
				if color != "" || printName != "" {
					return fmt.Errorf("--color and --print are only supported for stock")
				}
				if resource != "" {
					return fmt.Errorf("--resource cannot be combined with --hdfc")
				}
				return applyHDFCTransactionsAPI(cmd.OutOrStdout(), path, account, approve, asCSV)
			}
			if color != "" || printName != "" {
				return fmt.Errorf("--color and --print are only supported for stock")
			}
			if strings.HasSuffix(strings.ToLower(path), ".csv") {
				recognized, err := applyInvoiceCSVAPI(cmd.OutOrStdout(), path, approve, asCSV)
				if err != nil {
					return err
				}
				if recognized {
					return nil
				}
				return nil
			}
			if !approve {
				return fmt.Errorf("use --approve to POST the resource")
			}
			if resource == "" {
				return fmt.Errorf("--resource is required (invoice, customer, or transaction)")
			}
			client, err := pkg.DefaultAPIClient()
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read resource JSON: %w", err)
			}
			switch strings.ToLower(resource) {
			case "invoice":
				var invoice pkg.Invoice
				if err := json.Unmarshal(data, &invoice); err != nil {
					return fmt.Errorf("decode invoice JSON: %w", err)
				}
				if err := client.CreateInvoice(context.Background(), invoice); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Created invoice %s\n", invoice.InvoiceID)
			case "customer":
				var customer pkg.Customers
				if err := json.Unmarshal(data, &customer); err != nil {
					return fmt.Errorf("decode customer JSON: %w", err)
				}
				if err := client.CreateCustomer(context.Background(), customer); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Created customer %s\n", customer.CustomerID)
			case "transaction":
				if account == "" {
					return fmt.Errorf("--account is required for a transaction")
				}
				var transaction pkg.Transactions
				if err := json.Unmarshal(data, &transaction); err != nil {
					return fmt.Errorf("decode transaction JSON: %w", err)
				}
				if err := client.CreateTransaction(context.Background(), account, transaction); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Created transaction %s in account %s\n", transaction.Id, account)
			default:
				return fmt.Errorf("unsupported resource %q: use invoice, customer, or transaction", resource)
			}
			return nil
		},
	}
	cmd.Flags().StringP("file", "f", "", "JSON resource or bank statement file")
	cmd.Flags().Bool("approve", false, "POST the resource to the API")
	cmd.Flags().Bool("hdfc", false, "Import an HDFC bank statement")
	cmd.Flags().Bool("csv", false, "Output transaction preview in CSV format")
	cmd.Flags().String("account", "hdfc", "Transaction account")
	cmd.Flags().String("resource", "", "JSON resource type: invoice, customer, or transaction")
	cmd.Flags().IntP("month", "m", 0, "Reserved for transaction import compatibility")
	cmd.Flags().StringP("color", "c", "", "Stock preview color filter")
	cmd.Flags().String("print", "", "Stock preview design filter")
	return cmd
}

func applyHDFCTransactionsAPI(output io.Writer, path, account string, approve, asCSV bool) error {
	client, err := pkg.DefaultAPIClient()
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("opening transaction CSV: %w", err)
	}
	defer file.Close()
	rows, err := (pkg.TransactionHDFC{}).Parse(file)
	if err != nil {
		return err
	}
	existing, err := client.GetTransactions(context.Background(), account, "", nil)
	if err != nil {
		return fmt.Errorf("fetching %s transaction history: %w", account, err)
	}
	plan, err := pkg.PlanRemoteTransactionImport(existing, rows)
	if err != nil {
		return err
	}
	plan.Path = "API account: " + account
	if err := writeRemoteTransactionPreview(output, plan, asCSV); err != nil {
		return err
	}
	if !approve {
		if !asCSV {
			_, err = fmt.Fprintln(output, "Preview only. Use --approve to POST.")
		}
		return err
	}
	for _, transaction := range plan.New {
		if err := client.CreateTransaction(context.Background(), account, transaction); err != nil {
			return fmt.Errorf("posting transaction %q: %w", transaction.Id, err)
		}
	}
	if !asCSV {
		_, err = fmt.Fprintf(output, "Posted %d new transactions; skipped %d existing transactions.\n", len(plan.New), plan.Skipped)
	}
	return err
}

func writeRemoteTransactionPreview(output io.Writer, plan *pkg.TransactionImport, asCSV bool) error {
	rows := [][]string{{"ID", "DATE", "NARRATION", "MODE", "DEBIT", "CREDIT", "BALANCE"}}
	for _, txn := range plan.New {
		rows = append(rows, []string{txn.Id, txn.Date, txn.Narration, txn.Mode, txn.Debit.String(), txn.Credit.String(), txn.ClosingBalance.String()})
	}
	if asCSV {
		writer := csv.NewWriter(output)
		if err := writer.WriteAll(rows); err != nil {
			return fmt.Errorf("writing transaction preview CSV: %w", err)
		}
		return nil
	}
	if _, err := fmt.Fprintf(output, "Transaction destination: %s\nNew: %d; already imported: %d\n", plan.Path, len(plan.New), plan.Skipped); err != nil {
		return fmt.Errorf("writing transaction preview: %w", err)
	}
	return nil
}
