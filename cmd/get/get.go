package get

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/immnan/invoice_invoice/pkg"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// getCmd represents the get command
var GetCmd = &cobra.Command{
	Use:   "get",
	Short: "Use get command for listing the resources within Blazemeter",
	Long:  ``,
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

func init() {

}

type Stocks struct {
	UUID     string          `json:"uuid"`
	Type     string          `json:"type"`
	Invoice  string          `json:"invoice"`
	For      string          `json:"for,omitempty"`
	From     string          `json:"from,omitempty"`
	Date     string          `json:"date,omitempty"`
	IsPaid   bool            `json:"isPaid"`
	Rejected bool            `json:"rejected"`
	Product  []ProductStruct `json:"product"`
}

type ProductStruct struct {
	ProductID   string           `json:"product_id"`
	Name        string           `json:"name"`
	Print       string           `json:"print"`
	Gen         string           `json:"gen"`
	GST         int              `json:"gst"`
	Color       map[string][]int `json:"color"`
	Total       int              `json:"total"`
	Price       int              `json:"price"`
	Description string           `json:"description"`
	Quantity    int              `json:"quantity"`
}

// StockFilter defines the filtering criteria for stocks
type StockFilter struct {
	ProductID string
	ColorFlag string
	PrintFlag string
	ShowAll   bool
	Printed   bool
}

// InvoiceFilter defines the filtering criteria for invoices
type InvoiceFilter struct {
	UnPaid     bool
	CustomerID string
	ShowAll    bool
}

// InvoiceFilter defines the filtering criteria for invoices
type CustomerFilter struct {
	CustomerName string
	CustomerID   string
	Address      string
	Rating       int
}

// shouldShowStockProduct determines if a stock/product should be displayed based on the filter
func (sf StockFilter) shouldShowStockProduct(stock Stocks, product ProductStruct) bool {
	if stock.Type != "in_stock" {
		return false
	}
	// Always exclude JOB_WORK products by default (products with IDs starting with "JOB_" or "TRADE-ML")
	// unless specifically requested by product ID
	if (len(product.ProductID) >= 4 && product.ProductID[:4] == "JOB_") || (len(product.ProductID) >= 8 && product.ProductID[:8] == "TRADE-ML") {
		// Only show JOB_ products if explicitly requested by specific product ID
		if sf.ProductID != "" && sf.ProductID != "all" && product.ProductID == sf.ProductID {
			return true
		}
		return false
	}

	// If showing all stocks
	if sf.ShowAll {
		return true
	}
	// If specific product ID is requested
	if sf.ProductID != "" && sf.ProductID != "all" {
		return product.ProductID == sf.ProductID
	}
	return false
}

// shouldShowPrintedProduct determines if a product should be displayed based on the printed flag
func (sf StockFilter) shouldShowPrintedProduct(product ProductStruct) bool {
	printName := pkg.NormalizePrint(product.Print)
	if sf.PrintFlag != "" && !strings.EqualFold(printName, pkg.NormalizePrint(sf.PrintFlag)) {
		return false
	}
	if !sf.Printed {
		return true
	}
	return printName != "plain"
}

func (sf StockFilter) shouldShowSales(stock Stocks) bool {
	if stock.Type != "sale" && stock.Type != "job_sale" {
		return false
	}

	// If showing all stocks
	if sf.ShowAll {
		return true
	}

	// If specific product ID is requested
	if sf.ProductID != "" && sf.ProductID != "all" {
		for _, p := range stock.Product {
			if p.ProductID == sf.ProductID {
				return true
			}
		}
	}

	return false
}

func (sf StockFilter) shouldShowPurchases(stock Stocks) bool {
	if stock.Type != "purchase" {
		return false
	}

	// If showing all stocks
	if sf.ShowAll {
		return true
	}

	// If specific product ID is requested
	if sf.ProductID != "" && sf.ProductID != "all" {
		for _, p := range stock.Product {
			if p.ProductID == sf.ProductID {
				return true
			}
		}
		return false
	}

	return false
}

// shouldShowColor determines if a specific color should be displayed
func (sf StockFilter) shouldShowColor(colorName string) bool {
	if sf.ColorFlag == "" {
		return true
	}
	return strings.EqualFold(colorName, strings.TrimSpace(sf.ColorFlag))
}

// prepareSizes ensures we have exactly 8 size values, padding with 0 if necessary
func prepareSizes(sizeArray []int) []int {
	sizes := make([]int, 8)
	for i := 0; i < len(sizeArray) && i < 8; i++ {
		sizes[i] = sizeArray[i]
	}
	return sizes
}

// calculateTotal calculates the total quantity across all sizes
func calculateTotal(sizes []int) int {
	total := 0
	for _, qty := range sizes {
		total += qty
	}
	return total
}

// printStockRow prints a single row of stock data to the tabwriter
func printStockRow(tabWriter *tabwriter.Writer, stock Stocks, product ProductStruct, colorName string, sizes []int, total int) {
	fmt.Fprintln(tabWriter, strings.Join(stockRowFields(stock, product, colorName, sizes, total), "\t"))
}

func stockRowFields(stock Stocks, product ProductStruct, colorName string, sizes []int, total int) []string {
	row := []string{product.ProductID, stock.Invoice, stock.Type, colorName, pkg.NormalizePrint(product.Print)}
	return appendStockQuantities(row, sizes, total)
}

func appendStockQuantities(row []string, sizes []int, total int) []string {
	for _, quantity := range sizes {
		row = append(row, strconv.Itoa(quantity))
	}
	return append(row, strconv.Itoa(total))
}

func runStockHistory(cmd *cobra.Command, args []string, showStock func(StockFilter, Stocks) bool) error {
	month, _ := cmd.Flags().GetInt("month")
	asCSV, _ := cmd.Flags().GetBool("csv")
	color, _ := cmd.Flags().GetString("color")
	design, _ := cmd.Flags().GetString("print")
	printed, _ := cmd.Flags().GetBool("printed")
	filter := StockFilter{ColorFlag: color, PrintFlag: design, Printed: printed}
	if len(args) > 0 {
		filter.ProductID = args[0]
	}
	filter.ShowAll = filter.ProductID == "" || filter.ProductID == "all"

	inventoryDB, _, _, _, _, err := ConfigData(month)
	if err != nil {
		return fmt.Errorf("fetching config data: %w", err)
	}
	db := &pkg.JsLocalDB{InventoryFile: inventoryDB}
	data, err := db.Stocks()
	if err != nil {
		return fmt.Errorf("fetching stock data: %w", err)
	}
	var stocks []Stocks
	if err := json.Unmarshal(data, &stocks); err != nil {
		return fmt.Errorf("unmarshalling stock data: %w", err)
	}
	return writeStockHistory(cmd.OutOrStdout(), stocks, filter, showStock, asCSV)
}

func writeStockHistory(output io.Writer, stocks []Stocks, filter StockFilter, showStock func(StockFilter, Stocks) bool, asCSV bool) error {
	rows := [][]string{{"PRODUCTID", "INVOICE", "TYPE", "COLOR", "DESIGN", "XS", "S", "M", "L", "XL", "2X", "3X", "4X", "TOTAL"}}
	var sizeTotals [8]int
	var grandTotal int
	for _, stock := range stocks {
		if !showStock(filter, stock) {
			continue
		}
		for _, product := range stock.Product {
			if (!filter.ShowAll && product.ProductID != filter.ProductID) || !filter.shouldShowPrintedProduct(product) {
				continue
			}
			for color, sizeArray := range product.Color {
				if !filter.shouldShowColor(color) {
					continue
				}
				sizes := prepareSizes(sizeArray)
				total := calculateTotal(sizes)
				rows = append(rows, stockRowFields(stock, product, color, sizes, total))
				for i, quantity := range sizes {
					sizeTotals[i] += quantity
				}
				grandTotal += total
			}
		}
	}

	if !asCSV {
		rows = append(rows, []string{"----------", "-----", "-----", "-----", "--", "--", "--", "--", "--", "--", "--", "--", "--", "----"})
	}
	rows = append(rows, appendStockQuantities([]string{"FINAL", "", "", "", ""}, sizeTotals[:], grandTotal))
	if asCSV {
		if err := csv.NewWriter(output).WriteAll(rows); err != nil {
			return fmt.Errorf("writing stock history CSV: %w", err)
		}
		return nil
	}
	writer := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		if _, err := fmt.Fprintln(writer, strings.Join(row, "\t")); err != nil {
			return fmt.Errorf("writing stock history table: %w", err)
		}
	}
	if err := writer.Flush(); err != nil {
		return fmt.Errorf("writing stock history table: %w", err)
	}
	return nil
}

type stockRow struct {
	stock   Stocks
	product ProductStruct
	color   string
	sizes   []int
	total   int
}

func sortStockRows(rows []stockRow) {
	sort.SliceStable(rows, func(first, second int) bool {
		left, right := rows[first], rows[second]
		leftFields := []string{left.product.ProductID, pkg.NormalizePrint(left.product.Print), left.color, left.stock.Invoice}
		rightFields := []string{right.product.ProductID, pkg.NormalizePrint(right.product.Print), right.color, right.stock.Invoice}
		for index := range leftFields {
			leftValue, rightValue := strings.ToLower(leftFields[index]), strings.ToLower(rightFields[index])
			if leftValue != rightValue {
				return leftValue < rightValue
			}
		}
		return false
	})
}

func ConfigData(month int) (inventoryDB, customerDB, invoiceDB, productDB, transactionDB string, logErr error) {

	vp := viper.New()
	vp.SetConfigName("lvsConfig")
	vp.SetConfigType("yaml")
	//	vp.AddConfigPath(".")
	vp.AddConfigPath("$HOME")
	vp.AddConfigPath(".")
	err := vp.ReadInConfig()
	if err != nil {
		return "", "", "", "", "", err
	}
	var inventoryData, customerData, invoiceData, productData, transactionData string
	monthSuffixes := []string{"", "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec", "Test"}
	suffix := monthSuffixes[month]
	prefix := "data"
	if suffix != "" {
		prefix += suffix
	}
	inventoryData = vp.GetString(prefix + ".inventoryData")
	customerData = vp.GetString(prefix + ".customersData")
	invoiceData = vp.GetString(prefix + ".invoicesData")
	productData = vp.GetString(prefix + ".productsData")
	transactionData = vp.GetString(prefix + ".transactionData")

	return inventoryData, customerData, invoiceData, productData, transactionData, nil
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
