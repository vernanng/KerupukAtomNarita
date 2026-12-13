package httpserver

import "example.com/go-web-app/internal/catalog"

// storeNumberFieldView supplies the native ReUI Number Field template.
type storeNumberFieldView struct {
	InputID     string
	Name        string
	VarietyKey  string
	VariantKey  string
	VariantID   string
	PackGrams   int64
	PackLabel   string
	UnitPrice   int64
	Description string
	Value       string
	Invalid     bool
	Decrement   storeNumberFieldButton
	Increment   storeNumberFieldButton
}

type storeNumberFieldButton struct {
	Delta  int
	Action string
	Label  string
	Glyph  string
}

func storeNumberField(item product, packGrams int64, checkout *quickOrderPage) storeNumberFieldView {
	packLabel := item.PackLabel(packGrams)
	cartKey := catalog.PackKey(item.Key, packGrams)
	field := storeNumberFieldView{
		InputID:     "qty-" + cartKey,
		Name:        item.Name + " " + packLabel,
		VarietyKey:  item.Key,
		VariantKey:  cartKey,
		VariantID:   item.PackID(packGrams),
		PackGrams:   packGrams,
		PackLabel:   packLabel,
		UnitPrice:   item.PackPrice(packGrams),
		Description: "quick-stock-" + item.Key,
		Value:       "0",
		Decrement:   storeNumberFieldButton{-1, "decrement", "Kurangi " + item.Name + " " + packLabel, "−"},
		Increment:   storeNumberFieldButton{1, "increment", "Tambah " + item.Name + " " + packLabel, "+"},
	}
	if checkout == nil {
		return field
	}
	field.Value = checkout.Cart.LineFor(item.Key, packGrams).Quantity
	if checkout.ErrorField == "products" {
		field.Description += " quick-order-error"
		field.Invalid = true
	}
	return field
}
