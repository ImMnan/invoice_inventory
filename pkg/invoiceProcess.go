package pkg

import "encoding/json"

type Invoice struct {
	Type           string        `json:"type"`
	InvoiceID      string        `json:"invoice_id"`
	For            InvoiceParty  `json:"for"`
	Date           string        `json:"date,omitempty"`
	IsPaid         bool          `json:"isPaid"`
	Items          []InvoiceLine `json:"items"`
	Amount         int           `json:"amount"`
	PartialPayment int           `json:"partial_payment"`
}

type InvoiceParty struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	Rating  int    `json:"rating,omitempty"`
	GST     string `json:"gst_number,omitempty"`
	Contact string `json:"contact,omitempty"`
	Email   string `json:"email,omitempty"`
	Origin  int    `json:"origin,omitempty"`
}

type InvoiceLine struct {
	ProductID  string                 `json:"product_id"`
	SKU        string                 `json:"sku"`
	Name       string                 `json:"name,omitempty"`
	Attributes map[string]interface{} `json:"attributes,omitempty"`
	Quantity   Quantity               `json:"quantity"`
	Pricing    InvoicePricing         `json:"pricing,omitempty"`
	GST        int                    `json:"gst,omitempty"`
	TaxAmount  int                    `json:"tax_amount"`
}

type InvoicePricing struct {
	Currency string      `json:"currency,omitempty"`
	Price    json.Number `json:"price,omitempty"`
	Total    json.Number `json:"total,omitempty"`
}
