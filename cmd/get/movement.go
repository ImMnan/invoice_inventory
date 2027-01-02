package get

import (
	"context"
	"fmt"
	"net/url"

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
			for _, movement := range movements {
				fmt.Fprintf(command.OutOrStdout(), "%s\t%s\t%s\t%s\t%s\t%s\n",
					movement.ID, movement.Type, movement.Status, movement.ProductID, movement.SKU,
					string(movement.Quantity.Canonical.Value)+" "+movement.Quantity.Canonical.Unit)
			}
			return nil
		},
	}
	for _, name := range variantFilterFlags {
		command.Flags().String(name, "", "Filter transactions by "+name)
	}
	return command
}
