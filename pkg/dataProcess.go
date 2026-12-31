package pkg

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

//func TestInterface(pf processFile) []TshirtStruct {
//	demo, _ := pf.processProductData()
//	return demo
//}

func (file *FileData) GetStockUpdate() (ProductSlice, error) {
	dataFile, err := os.Open(file.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to open data file: %w", err)
	}
	defer dataFile.Close()

	dataValue, err := csv.NewReader(dataFile).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to read csv data: %w", err)
	}
	var productData []TshirtStruct
	if len(dataValue) == 0 {
		return nil, fmt.Errorf("empty csv data")
	}
	headers := make(map[string]int)
	for index, header := range dataValue[0] {
		header = strings.TrimPrefix(strings.TrimSpace(header), "\ufeff")
		headers[strings.ToLower(strings.TrimSpace(header))] = index
	}
	typeColumn, exists := headers["type"]
	if !exists {
		return nil, fmt.Errorf("missing csv column %q", "type")
	}

	for i, row := range dataValue {
		if i == 0 { // Skip header row
			continue
		}
		rowType := strings.TrimSpace(row[typeColumn])
		if rowType != "proforma" && rowType != "purchase-invoice" {
			return nil, fmt.Errorf("invalid row type %s at row %d", rowType, i+1)
		}
		field := func(column string) (string, error) {
			position, exists := headers[column]
			if !exists {
				return "", fmt.Errorf("missing csv column %q", column)
			}
			if position >= len(row) {
				return "", fmt.Errorf("missing value for csv column %q at row %d", column, i+1)
			}
			return strings.TrimSpace(row[position]), nil
		}

		for _, column := range []string{"invoice", "product_id", "date", "gen", "color", "xs", "s", "m", "l", "xl", "2xl", "3xl", "4xl", "quantity"} {
			if _, exists := headers[column]; !exists {
				return nil, fmt.Errorf("missing csv column %q", column)
			}
		}
		requiredPartyColumn := "from"
		if rowType == "proforma" {
			requiredPartyColumn = "for"
		}
		if _, exists := headers[requiredPartyColumn]; !exists {
			return nil, fmt.Errorf("missing csv column %q", requiredPartyColumn)
		}

		quantities := make([]int, 8)
		for j, column := range []string{"xs", "s", "m", "l", "xl", "2xl", "3xl", "4xl"} {
			value, err := field(column)
			if err != nil {
				return nil, err
			}
			if value != "" {
				quantities[j], err = strconv.Atoi(value)
				if err != nil {
					return nil, fmt.Errorf("invalid %s value %q at row %d", column, value, i+1)
				}
			}
		}

		quantityValue, err := field("quantity")
		if err != nil {
			return nil, err
		}
		quantity, err := strconv.Atoi(quantityValue)
		if err != nil {
			return nil, fmt.Errorf("invalid quantity value %q at row %d", quantityValue, i+1)
		}
		if quantity == 0 {
			for _, sizeQuantity := range quantities {
				quantity += sizeQuantity
			}
		}

		priceInt, gstInt := 0, 0
		if position, exists := headers["price"]; exists {
			priceValue := strings.TrimSpace(row[position])
			if priceValue != "" {
				priceInt, err = strconv.Atoi(priceValue)
				if err != nil {
					return nil, fmt.Errorf("invalid price value %q at row %d", priceValue, i+1)
				}
			}
		}
		if position, exists := headers["gst"]; exists {
			gstValue := strings.TrimSpace(row[position])
			if gstValue != "" {
				gstInt, err = strconv.Atoi(gstValue)
				if err != nil {
					return nil, fmt.Errorf("invalid gst value %q at row %d", gstValue, i+1)
				}
			}
		}

		printName := "plain"
		if position, exists := headers["print"]; exists {
			printName = NormalizePrint(row[position])
		}
		invoice, _ := field("invoice")
		productID, _ := field("product_id")
		date, _ := field("date")
		gen, _ := field("gen")
		color, _ := field("color")
		party, _ := field(requiredPartyColumn)

		entry := TshirtStruct{
			UUID:     uuid.New().String(),
			Type:     rowType,
			Invoice:  invoice,
			Date:     date,
			IsPaid:   false,
			Rejected: false,
			Product: []ProductStruct{{
				ProductID:   productID,
				Name:        "",
				Print:       printName,
				Gen:         gen,
				GST:         gstInt,
				Color:       map[string][]int{color: quantities},
				Total:       quantity * priceInt,
				Price:       priceInt,
				Description: "",
				Quantity:    quantity,
			}},
		}
		if rowType == "proforma" {
			entry.For = party
		} else {
			entry.From = party
		}
		productData = append(productData, entry)
	}
	return productData, nil

}

func (data *JsLocalDB) getExistingStock() ([]In_stockTshirtStruct, map[string]map[string][]int, error) {
	inventoryDB, err := os.Open(data.InventoryFile)
	if err != nil {
		return []In_stockTshirtStruct{}, nil, err
	}
	defer inventoryDB.Close()
	var allEntries []In_stockTshirtStruct
	if err := json.NewDecoder(inventoryDB).Decode(&allEntries); err != nil {
		return []In_stockTshirtStruct{}, nil, err
	}
	// Collect current stock state and apply subtractions
	currentStock := make(map[string]map[string][]int) // productUID -> color -> quantities

	// First, collect all existing in_stock data
	for _, item := range allEntries {
		if item.Type == "in_stock" {
			for _, prod := range item.Product {
				stockKey := StockKey(prod.ProductID, prod.Print)
				if currentStock[stockKey] == nil {
					currentStock[stockKey] = make(map[string][]int)
				}
				for color, quantities := range prod.Color {
					color = strings.ToLower(strings.TrimSpace(color))
					existing := currentStock[stockKey][color]
					sizeCount := max(8, len(quantities))
					if len(existing) < sizeCount {
						padded := make([]int, sizeCount)
						copy(padded, existing)
						existing = padded
					}
					for index, quantity := range quantities {
						existing[index] += quantity
					}
					currentStock[stockKey][color] = existing
				}
			}
		}
	}
	return allEntries, currentStock, nil
}
