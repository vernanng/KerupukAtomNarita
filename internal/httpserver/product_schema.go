package httpserver

// Each detail page describes the displayed Product and links the other variants.
func productGroupSchema(origin string, item product, available int64) map[string]any {
	availability := "OutOfStock"
	if available > 0 {
		availability = "InStock"
	}
	landing := origin + "/produk/" + item.Key
	variants := []map[string]any{{
		"@type":                "Product",
		"inProductGroupWithID": storefrontProductGroup,
		"name":                 "Kerupuk Atom Narita " + item.Name + " 1 kg",
		"description":          item.Alt,
		"sku":                  item.Key,
		"url":                  landing,
		"image":                origin + "/static/" + item.Image,
		"color":                item.Color,
		"offers": map[string]any{
			"@type":         "Offer",
			"url":           landing,
			"priceCurrency": "IDR",
			"price":         pricePerKg,
			"availability":  "https://schema.org/" + availability,
		},
	}}
	for _, other := range products {
		if other.Key != item.Key {
			variants = append(variants, map[string]any{"url": origin + "/produk/" + other.Key})
		}
	}
	return map[string]any{
		"@context":       "https://schema.org",
		"@type":          "ProductGroup",
		"name":           "Kerupuk Atom Narita 1 kg",
		"productGroupID": storefrontProductGroup,
		"brand":          map[string]string{"@type": "Brand", "name": "Narita"},
		"variesBy":       []string{"https://schema.org/color"},
		"hasVariant":     variants,
	}
}
