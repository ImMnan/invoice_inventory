package get

import (
	"fmt"
	"slices"
	"strings"

	"github.com/immnan/invoice_invoice/pkg"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var GetCmd = &cobra.Command{
	Use:   "get",
	Short: "List normalized resources",
	Run: func(cmd *cobra.Command, args []string) {
		_ = cmd.Help()
	},
}

type InvoiceFilter struct {
	UnPaid     bool
	CustomerID string
	ShowAll    bool
}

type CustomerFilter struct {
	CustomerName string
	CustomerID   string
	Address      string
	Rating       int
}

func (filter InvoiceFilter) shouldShowInvoice(invoice pkg.Invoice) bool {
	if filter.UnPaid && invoice.IsPaid {
		return false
	}
	if filter.CustomerID != "" && filter.CustomerID != "all" {
		query := strings.ToLower(filter.CustomerID)
		if !strings.Contains(strings.ToLower(invoice.For.Name), query) &&
			!strings.EqualFold(invoice.For.ID, filter.CustomerID) {
			return false
		}
	}
	return invoice.InvoiceID != "" || invoice.Type != "NA"
}

func ConfigData(month int) (inventoryDB, customerDB, invoiceDB, productDB, transactionDB string, logErr error) {
	vp := viper.New()
	vp.SetConfigName("lvsConfig")
	vp.SetConfigType("yaml")
	vp.AddConfigPath("$HOME")
	vp.AddConfigPath(".")
	if err := vp.ReadInConfig(); err != nil {
		return "", "", "", "", "", err
	}
	monthSuffixes := []string{"", "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec", "Test"}
	if month < 0 || month >= len(monthSuffixes) {
		return "", "", "", "", "", fmt.Errorf("month must be between 0 and 13")
	}
	prefix := "data"
	if monthSuffixes[month] != "" {
		prefix += monthSuffixes[month]
	}
	return vp.GetString(prefix + ".inventoryData"),
		vp.GetString(prefix + ".customersData"),
		vp.GetString(prefix + ".invoicesData"),
		vp.GetString(prefix + ".productsData"),
		vp.GetString(prefix + ".transactionData"),
		nil
}

type NormalizedDataPaths struct {
	Units, Stock, InMovements, OutMovements, Services, Products string
}

func ConfigNormalized(month int) (NormalizedDataPaths, error) {
	vp := viper.New()
	vp.SetConfigName("lvsConfig")
	vp.SetConfigType("yaml")
	vp.AddConfigPath("$HOME")
	vp.AddConfigPath(".")
	if err := vp.ReadInConfig(); err != nil {
		return NormalizedDataPaths{}, err
	}
	monthSuffixes := []string{"", "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec", "Test"}
	if month < 0 || month >= len(monthSuffixes) {
		return NormalizedDataPaths{}, fmt.Errorf("month must be between 0 and 13")
	}
	prefix := "data"
	if monthSuffixes[month] != "" {
		prefix += monthSuffixes[month]
	}
	return NormalizedDataPaths{
		Units:        vp.GetString(prefix + ".unitsData"),
		Stock:        vp.GetString(prefix + ".stockData"),
		InMovements:  vp.GetString(prefix + ".inMovementsData"),
		OutMovements: vp.GetString(prefix + ".outMovementsData"),
		Services:     vp.GetString(prefix + ".serviceData"),
		Products:     vp.GetString(prefix + ".productsData"),
	}, nil
}

func (filter TransactionFilter) matches(transaction pkg.Transactions) bool {
	if filter.InvoiceID != "" && !slices.Contains(transaction.InvoiceIds, filter.InvoiceID) {
		return false
	}
	for _, label := range filter.Label {
		if !matchesTransactionField(transaction.Label, label) {
			return false
		}
	}
	return matchesTransactionField(transaction.For, filter.For)
}

func matchesTransactionField(values []string, query string) bool {
	query = strings.TrimSpace(query)
	if query == "" {
		return true
	}
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), query) {
			return true
		}
	}
	return false
}
