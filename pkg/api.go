package pkg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

const (
	DefaultAPIBaseURL = "https://lvs-go-653377999566.asia-south1.run.app/lvs-go"
	APIBaseURLEnv     = "LVS_API_BASE_URL"
)

type APIClient struct {
	baseURL    *url.URL
	httpClient *http.Client
}

func NewAPIClient(baseURL string, httpClient *http.Client) (*APIClient, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("API base URL is required")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("invalid API base URL %q", baseURL)
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &APIClient{baseURL: parsed, httpClient: httpClient}, nil
}

func DefaultAPIClient() (*APIClient, error) {
	baseURL := strings.TrimSpace(os.Getenv(APIBaseURLEnv))
	if baseURL == "" {
		config := viper.New()
		config.SetConfigName("lvsConfig")
		config.SetConfigType("yaml")
		config.AddConfigPath("$HOME")
		config.AddConfigPath(".")
		if err := config.ReadInConfig(); err == nil {
			baseURL = strings.TrimSpace(config.GetString("apiBaseURL"))
		} else if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("read API configuration: %w", err)
		}
		if baseURL == "" {
			baseURL = DefaultAPIBaseURL
		}
	}
	return NewAPIClient(baseURL, nil)
}

func (client *APIClient) Get(ctx context.Context, endpoint string, query url.Values, target interface{}) error {
	requestURL := client.endpointURL(endpoint, query)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return fmt.Errorf("create GET request: %w", err)
	}
	return client.do(request, target)
}

func (client *APIClient) Post(ctx context.Context, endpoint string, body interface{}, target interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode API request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.endpointURL(endpoint, nil), bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("create POST request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	return client.do(request, target)
}

func (client *APIClient) endpointURL(endpoint string, query url.Values) string {
	path, _ := url.JoinPath(client.baseURL.String(), endpoint)
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return path
}

func (client *APIClient) do(request *http.Request, target interface{}) error {
	request.Header.Set("Accept", "application/json")
	response, err := client.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("API request %s %s failed: %w", request.Method, request.URL, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read API response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := strings.TrimSpace(string(data))
		if message == "" {
			message = http.StatusText(response.StatusCode)
		}
		return fmt.Errorf("API request %s %s returned %d: %s", request.Method, request.URL, response.StatusCode, message)
	}
	if target == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode API response from %s: %w", request.URL, err)
	}
	return nil
}

func (client *APIClient) GetStock(ctx context.Context, productID string, filters url.Values) ([]StockProduct, error) {
	endpoint := "stock/"
	if productID != "" && productID != "all" {
		endpoint = "stock/" + url.PathEscape(productID)
	}
	var response []StockProduct
	if err := client.GetList(ctx, endpoint, filters, &response); err != nil {
		return nil, err
	}
	return response, nil
}

func (client *APIClient) GetProducts(ctx context.Context, productID string) ([]ProductCatalogItem, error) {
	endpoint := "product/"
	if productID != "" && productID != "all" {
		endpoint += url.PathEscape(productID)
	}
	var response []ProductCatalogItem
	if err := client.GetList(ctx, endpoint, nil, &response); err != nil {
		return nil, err
	}
	return response, nil
}

func (client *APIClient) GetMovements(ctx context.Context, direction, key string, filters url.Values) ([]Movement, error) {
	if direction != "in" && direction != "out" {
		return nil, fmt.Errorf("movement direction must be in or out")
	}
	endpoint := direction + "/"
	if key != "" && key != "all" {
		endpoint += url.PathEscape(key)
	}
	var response []Movement
	if err := client.GetList(ctx, endpoint, filters, &response); err != nil {
		return nil, err
	}
	return response, nil
}

func (client *APIClient) GetCustomers(ctx context.Context, key string, filters url.Values) ([]Customers, error) {
	endpoint := "customers/"
	if key != "" && key != "all" {
		endpoint += url.PathEscape(key)
	}
	var response []Customers
	if err := client.GetList(ctx, endpoint, filters, &response); err != nil {
		return nil, err
	}
	return response, nil
}

func (client *APIClient) GetInvoices(ctx context.Context, key string, filters url.Values) ([]Invoice, error) {
	endpoint := "invoices/"
	if key != "" && key != "all" {
		endpoint += url.PathEscape(key)
	}
	var response []Invoice
	if err := client.GetList(ctx, endpoint, filters, &response); err != nil {
		return nil, err
	}
	return response, nil
}

func (client *APIClient) GetTransactions(ctx context.Context, account, month string, filters url.Values) ([]Transactions, error) {
	endpoint := "transactions/"
	if account != "" && account != "all" {
		endpoint += url.PathEscape(account)
	}
	if month != "" {
		if !strings.HasSuffix(endpoint, "/") {
			endpoint += "/"
		}
		endpoint += url.PathEscape(month)
	}
	var data json.RawMessage
	if err := client.Get(ctx, endpoint, filters, &data); err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return []Transactions{}, nil
	}
	if trimmed[0] == '[' {
		var transactions []Transactions
		if err := json.Unmarshal(trimmed, &transactions); err != nil {
			return nil, fmt.Errorf("decode transactions: %w", err)
		}
		return transactions, nil
	}
	var accounts TransactionAccounts
	if err := json.Unmarshal(trimmed, &accounts); err != nil {
		return nil, fmt.Errorf("decode account transaction data: %w", err)
	}
	if account != "" && account != "all" {
		transactions, ok := accounts[account]
		if !ok {
			return nil, fmt.Errorf("API transaction response does not include account %q", account)
		}
		return transactions, nil
	}
	var all []Transactions
	for _, accountTransactions := range accounts {
		all = append(all, accountTransactions...)
	}
	return all, nil
}

func (client *APIClient) GetList(ctx context.Context, endpoint string, query url.Values, target interface{}) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, client.endpointURL(endpoint, query), nil)
	if err != nil {
		return fmt.Errorf("create GET request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("API request GET %s failed: %w", request.URL, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read API response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := strings.TrimSpace(string(data))
		if message == "" {
			message = http.StatusText(response.StatusCode)
		}
		return fmt.Errorf("API request GET %s returned %d: %s", request.URL, response.StatusCode, message)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil
	}
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, target); err != nil {
			return fmt.Errorf("decode API response from %s: %w", request.URL, err)
		}
		return nil
	}
	var envelope struct {
		Items json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(trimmed, &envelope); err == nil && len(envelope.Items) > 0 {
		if err := json.Unmarshal(envelope.Items, target); err != nil {
			return fmt.Errorf("decode API items from %s: %w", request.URL, err)
		}
		return nil
	}
	var single interface{}
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return fmt.Errorf("decode API response from %s: %w", request.URL, err)
	}
	if _, ok := single.(map[string]interface{}); ok {
		wrapped := make([]byte, 0, len(trimmed)+2)
		wrapped = append(wrapped, '[')
		wrapped = append(wrapped, trimmed...)
		wrapped = append(wrapped, ']')
		return json.Unmarshal(wrapped, target)
	}
	return fmt.Errorf("unexpected list response from %s", request.URL)
}

func (client *APIClient) CreateTransaction(ctx context.Context, account string, transaction Transactions) error {
	if strings.TrimSpace(account) == "" {
		return fmt.Errorf("transaction account is required")
	}
	return client.Post(ctx, "transactions/"+url.PathEscape(account), transaction, nil)
}

func (client *APIClient) CreateCustomer(ctx context.Context, customer Customers) error {
	endpoint := "customers"
	if customer.CustomerID != "" {
		endpoint += "/" + url.PathEscape(customer.CustomerID)
	}
	return client.Post(ctx, endpoint, customer, nil)
}

func (client *APIClient) CreateInvoice(ctx context.Context, invoice Invoice) error {
	endpoint := "invoices"
	if invoice.InvoiceID != "" {
		endpoint += "/" + url.PathEscape(invoice.InvoiceID)
	}
	return client.Post(ctx, endpoint, invoice, nil)
}
