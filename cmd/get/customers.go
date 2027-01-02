package get

import (
	"context"
	"fmt"
	"net/url"
	"text/tabwriter"

	"github.com/immnan/invoice_invoice/pkg"
	"github.com/spf13/cobra"
)

var customersCmd = &cobra.Command{
	Use:     "customers [customer_id]",
	Short:   "Get customers from the inventory API",
	Aliases: []string{"customer", "cs"},
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := ""
		if len(args) > 0 {
			key = args[0]
		}
		query := make(url.Values)
		for _, name := range []string{"name", "address", "rating", "origin"} {
			value, _ := cmd.Flags().GetString(name)
			if value != "" {
				query.Set(name, value)
			}
		}
		client, err := pkg.DefaultAPIClient()
		if err != nil {
			return err
		}
		customers, err := client.GetCustomers(context.Background(), key, query)
		if err != nil {
			return err
		}
		writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		fmt.Fprintln(writer, "CUSTOMER\tID\tRATE\tPHONE\tADDRESS\tORIGIN")
		for _, customer := range customers {
			fmt.Fprintf(writer, "%s\t%s\t%d\t%s\t%s\t%d\n",
				customer.DisplayName(), customer.CustomerID, customer.Rating,
				customer.Phone, customer.Address, customer.Origin)
		}
		return writer.Flush()
	},
}

func init() {
	GetCmd.AddCommand(customersCmd)
	customersCmd.Flags().String("name", "", "Filter customers by name")
	customersCmd.Flags().String("address", "", "Filter customers by address")
	customersCmd.Flags().String("rating", "", "Filter customers by rating")
	customersCmd.Flags().String("origin", "", "Filter customers by origin")
}
