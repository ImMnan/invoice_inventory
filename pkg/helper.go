package pkg

type Customers struct {
	CustomerID string `json:"customer_id"`
	Name       string `json:"name"`
	Rating     int    `json:"rating"`
	Email      string `json:"email"`
	Phone      string `json:"contact"`
	Address    string `json:"address"`
	GST        string `json:"gst_number"`
	Origin     int    `json:"origin"`
}

type Transactions struct {
	Id             string   `json:"id"`
	InvoiceIds     []string `json:"invoiceIds"`
	Date           string   `json:"date"`
	Narration      string   `json:"narration"`
	Title          string   `json:"title"`
	Mode           string   `json:"mode"`
	Debit          Money    `json:"debit"`
	Credit         Money    `json:"credit"`
	ClosingBalance Money    `json:"closingBalance"`
	Label          []string `json:"label"`
	For            []string `json:"for"`
	Notes          string   `json:"notes"`
}

type TransactionAccounts map[string][]Transactions

// DisplayName returns whichever name field is populated.
func (c Customers) DisplayName() string {
	return c.Name
}
