package pkg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Decimal is an exact JSON decimal. It accepts JSON strings and JSON numbers.
type Decimal string

func (d *Decimal) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return fmt.Errorf("empty decimal")
	}
	var value string
	if data[0] == '"' {
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
	} else {
		value = string(data)
	}
	if _, err := ParseDecimal(value); err != nil {
		return err
	}
	*d = Decimal(value)
	return nil
}

func (d Decimal) MarshalJSON() ([]byte, error) {
	value := strings.TrimSpace(string(d))
	if _, err := ParseDecimal(value); err != nil {
		return nil, fmt.Errorf("invalid decimal %q: %w", value, err)
	}
	return json.Marshal(value)
}

func ParseDecimal(value string) (*big.Rat, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, fmt.Errorf("decimal value is empty")
	}
	result, ok := new(big.Rat).SetString(value)
	if !ok {
		return nil, fmt.Errorf("invalid decimal value %q", value)
	}
	return result, nil
}

func FormatDecimal(value *big.Rat) string {
	if value == nil {
		return ""
	}
	if value.IsInt() {
		return value.Num().String()
	}
	denominator := value.Denom()
	// A decimal representation is expected to be finite for inventory factors.
	if denominator.BitLen() > 0 && denominator.BitLen() < 0 {
		return value.RatString()
	}
	return value.FloatString(12)
}

type Unit struct {
	ID           string  `json:"-"`
	Dimension    string  `json:"dimension"`
	Symbol       string  `json:"symbol"`
	BaseUnit     bool    `json:"base_unit"`
	FactorToBase Decimal `json:"factor_to_base"`
}

type UnitsDocument struct {
	Units map[string]Unit `json:"units"`
}

type UnitRegistry struct {
	units map[string]Unit
}

func NewUnitRegistry(units map[string]Unit) (*UnitRegistry, error) {
	if len(units) == 0 {
		return nil, fmt.Errorf("unit registry is empty")
	}
	copied := make(map[string]Unit, len(units))
	for id, unit := range units {
		id = strings.TrimSpace(strings.ToLower(id))
		if id == "" {
			return nil, fmt.Errorf("unit ID is empty")
		}
		unit.ID = id
		unit.Dimension = strings.TrimSpace(strings.ToLower(unit.Dimension))
		if unit.Dimension == "" {
			return nil, fmt.Errorf("unit %q has no dimension", id)
		}
		factor, err := ParseDecimal(string(unit.FactorToBase))
		if err != nil || factor.Sign() <= 0 {
			return nil, fmt.Errorf("unit %q has invalid factor_to_base", id)
		}
		copied[id] = unit
	}
	return &UnitRegistry{units: copied}, nil
}

func (r *UnitRegistry) Lookup(id string) (Unit, bool) {
	unit, ok := r.units[strings.TrimSpace(strings.ToLower(id))]
	return unit, ok
}

func (r *UnitRegistry) Convert(value string, fromUnit, toUnit string) (*big.Rat, error) {
	from, ok := r.Lookup(fromUnit)
	if !ok {
		return nil, fmt.Errorf("unknown unit %q", fromUnit)
	}
	to, ok := r.Lookup(toUnit)
	if !ok {
		return nil, fmt.Errorf("unknown unit %q", toUnit)
	}
	if from.Dimension != to.Dimension {
		return nil, fmt.Errorf("cannot convert %q (%s) to %q (%s): incompatible dimensions",
			fromUnit, from.Dimension, toUnit, to.Dimension)
	}
	valueRat, err := ParseDecimal(value)
	if err != nil {
		return nil, err
	}
	fromFactor, _ := ParseDecimal(string(from.FactorToBase))
	toFactor, _ := ParseDecimal(string(to.FactorToBase))
	base := new(big.Rat).Mul(valueRat, fromFactor)
	return new(big.Rat).Quo(base, toFactor), nil
}

// ApplyCompletedMovements returns updated exact stock and rejects stock-impacting
// movements that would produce a negative balance.
func ApplyCompletedMovements(
	registry *UnitRegistry,
	current map[string]*big.Rat,
	movement Movement,
) (map[string]*big.Rat, error) {
	updated := make(map[string]*big.Rat, len(current))
	for sku, quantity := range current {
		updated[sku] = new(big.Rat).Set(quantity)
	}
	if !movement.Status.IsComplete() {
		return updated, nil
	}
	canonicalUnit := strings.TrimSpace(movement.Quantity.Canonical.CanonicalUnit)
	if canonicalUnit == "" {
		canonicalUnit = strings.TrimSpace(movement.Quantity.Canonical.Unit)
	}
	valueText := strings.TrimSpace(string(movement.Quantity.Canonical.Value))
	if valueText == "" {
		return nil, fmt.Errorf("movement %q has no canonical quantity", movement.ID)
	}
	value, err := ParseDecimal(valueText)
	if err != nil {
		return nil, fmt.Errorf("movement %q has invalid canonical quantity: %w", movement.ID, err)
	}

	sku := NormalizeSKU(movement.SKU)
	balance := new(big.Rat)
	if existing, ok := updated[sku]; ok {
		balance.Set(existing)
	}
	balance.Add(balance, value)
	if balance.Sign() < 0 {
		if _, ok := registry.Lookup(canonicalUnit); !ok {
			return nil, fmt.Errorf("movement %q uses unknown canonical unit %q", movement.ID, canonicalUnit)
		}
		return nil, fmt.Errorf("insufficient stock for SKU %q: balance %s %s", sku, FormatDecimal(balance), canonicalUnit)
	}
	updated[sku] = balance
	return updated, nil
}

// ExecuteService validates every BOM input before changing any stock.
func ExecuteService(
	service ServiceDefinition,
	stock map[string]*big.Rat,
) (map[string]*big.Rat, error) {
	if err := ValidateService(service); err != nil {
		return nil, err
	}
	updated := make(map[string]*big.Rat, len(stock))
	for sku, quantity := range stock {
		updated[sku] = new(big.Rat).Set(quantity)
	}
	for _, input := range service.Inputs {
		required, err := ParseDecimal(string(input.Quantity))
		if err != nil || required.Sign() <= 0 {
			return nil, fmt.Errorf("service %q has invalid input quantity for %q", service.ServiceID, input.ProductID)
		}
		available := updated[input.ProductID]
		if available == nil {
			available = new(big.Rat)
		}
		if available.Cmp(required) < 0 {
			return nil, fmt.Errorf("service %q has insufficient stock for %q: available %s, required %s",
				service.ServiceID, input.ProductID, FormatDecimal(available), FormatDecimal(required))
		}
	}
	for _, input := range service.Inputs {
		required, _ := ParseDecimal(string(input.Quantity))
		updated[input.ProductID].Sub(updated[input.ProductID], required)
	}
	for _, output := range service.Outputs {
		produced, _ := ParseDecimal(string(output.Quantity))
		if updated[output.ProductID] == nil {
			updated[output.ProductID] = new(big.Rat)
		}
		updated[output.ProductID].Add(updated[output.ProductID], produced)
	}
	return updated, nil
}

type VariantDimension struct {
	Type          string   `json:"type"`
	CanonicalUnit string   `json:"canonical_unit,omitempty"`
	Required      bool     `json:"required,omitempty"`
	Allowed       []string `json:"allowed_values,omitempty"`
	Minimum       Decimal  `json:"minimum,omitempty"`
}

type StockUnit struct {
	CanonicalUnit string `json:"canonical_unit"`
}

type ProductVariant struct {
	SKU        string                 `json:"sku"`
	Attributes map[string]interface{} `json:"attributes"`
}

type ProductCatalogItem struct {
	ProductID         string                      `json:"product_id"`
	Name              string                      `json:"name"`
	StockUnit         StockUnit                   `json:"stock_unit"`
	VariantDimensions map[string]VariantDimension `json:"variant_dimensions"`
	Variants          []ProductVariant            `json:"variants"`
	Extra             map[string]interface{}      `json:"-"`
}

type ProductCatalogDocument struct {
	Items []ProductCatalogItem `json:"items"`
}

func ValidateCatalog(products []ProductCatalogItem) error {
	seen := make(map[string]bool)
	for _, product := range products {
		if strings.TrimSpace(product.ProductID) == "" {
			return fmt.Errorf("catalog product_id is required")
		}
		if strings.TrimSpace(product.StockUnit.CanonicalUnit) == "" {
			return fmt.Errorf("product %q has no canonical stock unit", product.ProductID)
		}
		for _, variant := range product.Variants {
			if err := ValidateVariant(product, variant); err != nil {
				return err
			}
			key := product.ProductID + "|" + CanonicalVariantKey(variant.Attributes)
			if seen[key] {
				return fmt.Errorf("product %q contains duplicate variant attributes %s", product.ProductID, CanonicalVariantKey(variant.Attributes))
			}
			seen[key] = true
		}
	}
	return nil
}

func ValidateVariant(product ProductCatalogItem, variant ProductVariant) error {
	if strings.TrimSpace(variant.SKU) == "" {
		return fmt.Errorf("product %q has a variant with an empty SKU", product.ProductID)
	}
	for name, dimension := range product.VariantDimensions {
		value, exists := variant.Attributes[name]
		if dimension.Required && (!exists || fmt.Sprint(value) == "") {
			return fmt.Errorf("product %q variant %q is missing required dimension %q", product.ProductID, variant.SKU, name)
		}
		if !exists {
			continue
		}
		text := strings.TrimSpace(fmt.Sprint(value))
		switch strings.ToLower(dimension.Type) {
		case "string":
			if len(dimension.Allowed) > 0 {
				allowed := false
				for _, candidate := range dimension.Allowed {
					if strings.EqualFold(text, candidate) {
						allowed = true
						break
					}
				}
				if !allowed {
					return fmt.Errorf("product %q variant %q has invalid %s %q", product.ProductID, variant.SKU, name, text)
				}
			}
		case "decimal":
			decimal, err := ParseDecimal(text)
			if err != nil {
				return fmt.Errorf("product %q variant %q has invalid decimal %s %q", product.ProductID, variant.SKU, name, text)
			}
			if strings.TrimSpace(string(dimension.Minimum)) != "" {
				minimum, err := ParseDecimal(string(dimension.Minimum))
				if err != nil || decimal.Cmp(minimum) < 0 {
					return fmt.Errorf("product %q variant %q %s %q is below minimum", product.ProductID, variant.SKU, name, text)
				}
			}
		}
	}
	return nil
}

func NormalizeVariantToken(value interface{}) string {
	text := strings.ToLower(strings.TrimSpace(fmt.Sprint(value)))
	switch text {
	case "blk", "black":
		return "black"
	case "wht", "white":
		return "white"
	case "gry", "gray", "grey":
		return "grey"
	default:
		return text
	}
}

func CanonicalVariantKey(attributes map[string]interface{}) string {
	keys := make([]string, 0, len(attributes))
	for key := range attributes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, strings.ToLower(key)+"="+NormalizeVariantToken(attributes[key]))
	}
	return strings.Join(parts, "|")
}

func NormalizeSKU(sku string) string {
	sku = strings.ToUpper(strings.TrimSpace(sku))
	sku = strings.NewReplacer("_", "-", " ", "-").Replace(sku)
	tokens := strings.Split(sku, "-")
	for index, token := range tokens {
		switch token {
		case "BLK":
			tokens[index] = "BLACK"
		case "WHT":
			tokens[index] = "WHITE"
		case "GRY":
			tokens[index] = "GREY"
		}
	}
	return strings.Join(tokens, "-")
}

func ResolveVariantSKU(product ProductCatalogItem, sku string, attributes map[string]interface{}) (ProductVariant, error) {
	normalizedSKU := NormalizeSKU(sku)
	var exact []ProductVariant
	var attributeMatches []ProductVariant
	for _, variant := range product.Variants {
		if NormalizeSKU(variant.SKU) == normalizedSKU {
			exact = append(exact, variant)
		}
		if len(attributes) > 0 {
			match := true
			for key, value := range attributes {
				if NormalizeVariantToken(variant.Attributes[key]) != NormalizeVariantToken(value) {
					match = false
					break
				}
			}
			if match {
				attributeMatches = append(attributeMatches, variant)
			}
		}
	}
	candidates := exact
	if len(candidates) == 0 {
		candidates = attributeMatches
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	valid := make([]string, 0, len(product.Variants))
	for _, variant := range product.Variants {
		valid = append(valid, variant.SKU)
	}
	sort.Strings(valid)
	if len(candidates) == 0 {
		return ProductVariant{}, fmt.Errorf("cannot resolve SKU %q for product %q; valid candidates: %s",
			sku, product.ProductID, strings.Join(valid, ", "))
	}
	names := make([]string, 0, len(candidates))
	for _, variant := range candidates {
		names = append(names, variant.SKU)
	}
	return ProductVariant{}, fmt.Errorf("SKU %q is ambiguous for product %q; candidates: %s",
		sku, product.ProductID, strings.Join(names, ", "))
}

type Quantity struct {
	Value         Decimal `json:"value"`
	CanonicalUnit string  `json:"canonical_unit,omitempty"`
	Unit          string  `json:"unit,omitempty"`
}

type NormalizedMoney struct {
	Currency string  `json:"currency"`
	Cost     Decimal `json:"cost"`
	Price    Decimal `json:"price"`
}

type StockVariant struct {
	SKU        string                 `json:"sku"`
	Attributes map[string]interface{} `json:"attributes"`
	Location   string                 `json:"location,omitempty"`
	Quantity   Quantity               `json:"quantity"`
	Pricing    NormalizedMoney        `json:"pricing"`
}

type StockProduct struct {
	ProductID string         `json:"product_id"`
	Variants  []StockVariant `json:"variants"`
}

type StockDocument struct {
	Items []StockProduct `json:"items"`
}

type MovementQuantity struct {
	Original  Quantity `json:"original"`
	Canonical Quantity `json:"canonical"`
}

type MovementStatus string

const (
	MovementComplete   MovementStatus = "complete"
	MovementCompleted  MovementStatus = "completed"
	MovementInProgress MovementStatus = "in_progress"
	MovementCreated    MovementStatus = "created"
	MovementBlocked    MovementStatus = "blocked"
	MovementHold       MovementStatus = "hold"
)

func (status MovementStatus) IsComplete() bool {
	return status == MovementComplete || status == MovementCompleted
}

type Movement struct {
	ID            string                 `json:"id"`
	Type          string                 `json:"type"`
	Status        MovementStatus         `json:"status"`
	SKU           string                 `json:"sku"`
	ProductID     string                 `json:"product_id,omitempty"`
	Attributes    map[string]interface{} `json:"attributes,omitempty"`
	LocationID    string                 `json:"location_id"`
	Quantity      MovementQuantity       `json:"quantity"`
	ReferenceType string                 `json:"reference_type"`
	ReferenceID   string                 `json:"reference_id"`
	Timestamp     string                 `json:"timestamp"`
	CreatedBy     string                 `json:"created_by"`
}

type MovementDocument []Movement

func (registry *UnitRegistry) ValidateMovement(movement Movement) error {
	originalUnit := strings.TrimSpace(movement.Quantity.Original.Unit)
	canonicalUnit := strings.TrimSpace(movement.Quantity.Canonical.CanonicalUnit)
	if canonicalUnit == "" {
		canonicalUnit = strings.TrimSpace(movement.Quantity.Canonical.Unit)
	}
	if originalUnit == "" || canonicalUnit == "" {
		return fmt.Errorf("movement %q must preserve original and canonical units", movement.ID)
	}
	converted, err := registry.Convert(
		string(movement.Quantity.Original.Value),
		originalUnit,
		canonicalUnit,
	)
	if err != nil {
		return fmt.Errorf("movement %q: %w", movement.ID, err)
	}
	canonical, err := ParseDecimal(string(movement.Quantity.Canonical.Value))
	if err != nil {
		return fmt.Errorf("movement %q has invalid canonical quantity: %w", movement.ID, err)
	}
	if converted.Cmp(canonical) != 0 {
		return fmt.Errorf("movement %q canonical quantity %s %s does not match converted original quantity %s %s",
			movement.ID, movement.Quantity.Canonical.Value, canonicalUnit,
			FormatDecimal(converted), canonicalUnit)
	}
	return nil
}

type ServiceQuantity struct {
	ProductID string  `json:"product_id"`
	Quantity  Decimal `json:"quantity"`
}

type AdditionalCost struct {
	Name   string  `json:"name"`
	Amount Decimal `json:"amount"`
}

type ServiceDefinition struct {
	ServiceID       string            `json:"service_id"`
	Name            string            `json:"name"`
	Inputs          []ServiceQuantity `json:"inputs"`
	Outputs         []ServiceQuantity `json:"outputs"`
	AdditionalCosts []AdditionalCost  `json:"additional_costs"`
	Currency        string            `json:"currency"`
	CostAllocation  string            `json:"cost_allocation"`
}

type ServiceDocument struct {
	Services []ServiceDefinition `json:"services"`
}

func ValidateService(service ServiceDefinition) error {
	if strings.TrimSpace(service.ServiceID) == "" {
		return fmt.Errorf("service_id is required")
	}
	for _, quantity := range append(append([]ServiceQuantity{}, service.Inputs...), service.Outputs...) {
		if strings.TrimSpace(quantity.ProductID) == "" {
			return fmt.Errorf("service %q has an input/output without product_id", service.ServiceID)
		}
		value, err := ParseDecimal(string(quantity.Quantity))
		if err != nil || value.Sign() <= 0 {
			return fmt.Errorf("service %q has invalid quantity for product %q", service.ServiceID, quantity.ProductID)
		}
	}
	return nil
}

// AtomicWriteFile replaces path only after successful encoding and fsync/close.
func AtomicWriteFile(path string, data []byte, mode os.FileMode) (err error) {
	directory := filepath.Dir(path)
	temp, err := os.CreateTemp(directory, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer func() {
		if temp != nil {
			_ = temp.Close()
		}
		if err != nil {
			_ = os.Remove(tempName)
		}
	}()
	if err = temp.Chmod(mode); err != nil {
		return err
	}
	if _, err = temp.Write(data); err != nil {
		return err
	}
	if err = temp.Sync(); err != nil {
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	temp = nil
	if err = os.Rename(tempName, path); err != nil {
		return err
	}
	return nil
}
