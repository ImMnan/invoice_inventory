package get

import "github.com/spf13/cobra"

func init() {
	GetCmd.AddCommand(newSaleCommand())
}

func newSaleCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "sale",
		Short:   "Get sale details for a product",
		Aliases: []string{"sales", "sl"},
		Long:    `Fetches sale information for the given product ID. If no product_id is provided, shows all sales.`,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStockHistory(cmd, args, StockFilter.shouldShowSales)
		},
	}
	cmd.Flags().BoolP("help", "h", false, "Help message for toggle")
	cmd.Flags().Bool("csv", false, "Output in CSV format")
	cmd.Flags().BoolP("printed", "p", false, "Show printed sale values")
	cmd.Flags().String("print", "", "Filter by design name (use plain for unprinted sales)")
	cmd.Flags().StringP("color", "c", "", "Show sale values for specific color only (e.g., red, green, blue)")
	cmd.Flags().IntP("month", "m", 0, "Month to fetch sales for (default is current month)")
	return cmd
}

type SaleFilter struct {
	ProductID string
	ColorFlag string
	ShowAll   bool
	Printed   bool
}
