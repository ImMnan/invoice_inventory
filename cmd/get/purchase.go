package get

import "github.com/spf13/cobra"

func init() {
	GetCmd.AddCommand(newPurchaseCommand())
}

func newPurchaseCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "purchase",
		Short:   "Get purchase details for a product",
		Aliases: []string{"purchases", "pr"},
		Long:    `Fetches purchase information for the given product ID. If no product_id is provided, shows all purchases.`,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStockHistory(cmd, args, StockFilter.shouldShowPurchases)
		},
	}
	cmd.Flags().BoolP("help", "h", false, "Help message for toggle")
	cmd.Flags().Bool("csv", false, "Output in CSV format")
	cmd.Flags().BoolP("printed", "p", false, "Show printed purchase values")
	cmd.Flags().String("print", "", "Filter by design name (use plain for unprinted purchases)")
	cmd.Flags().StringP("color", "c", "", "Show purchase values for specific color only (e.g., red, green, blue)")
	cmd.Flags().IntP("month", "m", 0, "Month to fetch purchases for (default is current month)")
	return cmd
}

type PurchaseFilter struct {
	ProductID string
	ColorFlag string
	ShowAll   bool
	Printed   bool
}
