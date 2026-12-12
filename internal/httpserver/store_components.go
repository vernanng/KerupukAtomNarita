package httpserver

// storeNumberFieldView supplies the native ReUI Number Field template.
type storeNumberFieldView struct {
	Name        string
	VariantKey  string
	VariantID   string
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

func storeNumberField(item product, index int, checkout *quickOrderPage) storeNumberFieldView {
	field := storeNumberFieldView{
		Name:        item.Name,
		VariantKey:  item.Key,
		VariantID:   item.ShopifyVariant,
		Description: "quick-stock-" + item.Key,
		Value:       "0",
		Decrement:   storeNumberFieldButton{-1, "decrement", "Kurangi " + item.Name + " 1 kg", "−"},
		Increment:   storeNumberFieldButton{1, "increment", "Tambah " + item.Name + " 1 kg", "+"},
	}
	if checkout == nil {
		return field
	}
	field.Value = checkout.Cart.Lines[index].Quantity
	if checkout.ErrorField == "products" {
		field.Description += " quick-order-error"
		field.Invalid = true
	}
	return field
}
