package pkg

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAPIClientGetsFilteredResourceAndCreatesAccountTransaction(t *testing.T) {
	var postPath string
	var posted map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.Method + " " + request.URL.Path {
		case "GET /lvs-go/stock/CO180G-RG":
			if request.URL.Query().Get("color") != "black" || request.URL.Query().Get("size") != "m" {
				t.Errorf("unexpected stock query: %s", request.URL.RawQuery)
			}
			writer.Header().Set("Content-Type", "application/json")
			ioWrite(t, writer, `[{"product_id":"CO180G-RG","variants":[]}]`)
		case "POST /lvs-go/transactions/hdfc-od":
			postPath = request.URL.Path
			if err := json.NewDecoder(request.Body).Decode(&posted); err != nil {
				t.Error(err)
			}
			writer.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := NewAPIClient(server.URL+"/lvs-go", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	stock, err := client.GetStock(context.Background(), "CO180G-RG", url.Values{"color": {"black"}, "size": {"m"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(stock) != 1 || stock[0].ProductID != "CO180G-RG" {
		t.Fatalf("unexpected stock response: %+v", stock)
	}
	transaction := Transactions{Id: "txn-1", Narration: "fuel", Debit: 100}
	if err := client.CreateTransaction(context.Background(), "hdfc-od", transaction); err != nil {
		t.Fatal(err)
	}
	if postPath != "/lvs-go/transactions/hdfc-od" || posted["id"] != "txn-1" {
		t.Fatalf("unexpected POST request %q: %#v", postPath, posted)
	}
}

func TestAPIClientPassesCustomerInvoiceAndMovementFilters(t *testing.T) {
	expected := map[string]string{
		"/lvs-go/customers/":    "name=Ankit",
		"/lvs-go/invoices/":     "isPaid=false&product_id=CO180G-RG",
		"/lvs-go/in/CO180G-RG":  "color=black",
		"/lvs-go/out/CO180G-RG": "size=m",
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		query, ok := expected[request.URL.Path]
		if !ok {
			t.Errorf("unexpected endpoint: %s", request.URL.Path)
		}
		if request.URL.RawQuery != query {
			t.Errorf("unexpected query for %s: %s", request.URL.Path, request.URL.RawQuery)
		}
		_, _ = writer.Write([]byte("[]"))
	}))
	defer server.Close()
	client, err := NewAPIClient(server.URL+"/lvs-go", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		name string
		call func() error
	}{
		{"customers", func() error {
			_, err := client.GetCustomers(context.Background(), "", url.Values{"name": {"Ankit"}})
			return err
		}},
		{"invoices", func() error {
			_, err := client.GetInvoices(context.Background(), "", url.Values{"isPaid": {"false"}, "product_id": {"CO180G-RG"}})
			return err
		}},
		{"in movements", func() error {
			_, err := client.GetMovements(context.Background(), "in", "CO180G-RG", url.Values{"color": {"black"}})
			return err
		}},
		{"out movements", func() error {
			_, err := client.GetMovements(context.Background(), "out", "CO180G-RG", url.Values{"size": {"m"}})
			return err
		}},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			if err := check.call(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAPIClientReadsAccountParentTransactionDocument(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/lvs-go/transactions/" {
			t.Errorf("unexpected endpoint: %s", request.URL.Path)
		}
		_, _ = writer.Write([]byte(`{"hdfc":[{"id":"a"}],"hdfc-od":[{"id":"b"}]}`))
	}))
	defer server.Close()
	client, err := NewAPIClient(server.URL+"/lvs-go", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	transactions, err := client.GetTransactions(context.Background(), "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(transactions) != 2 {
		t.Fatalf("got %d transactions", len(transactions))
	}
}

func TestAPIClientReportsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Error(writer, "not found", http.StatusNotFound)
	}))
	defer server.Close()
	client, err := NewAPIClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.GetCustomers(context.Background(), "missing", nil)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("expected HTTP error, got %v", err)
	}
}

func ioWrite(t *testing.T, writer http.ResponseWriter, value string) {
	t.Helper()
	if _, err := writer.Write([]byte(value)); err != nil {
		t.Error(err)
	}
}
