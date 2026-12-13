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
		"description":          item.Description,
		"sku":                  item.Key,
		"mpn":                  item.Key,
		"productID":            item.ShopifyVariant,
		"url":                  landing,
		"image":                []string{origin + "/static/" + item.FeedImage, origin + "/static/" + item.Image},
		"color":                item.Color,
		"brand":                map[string]string{"@type": "Brand", "name": "Narita"},
		"category":             storeCategory,
		"weight": map[string]any{
			"@type":    "QuantitativeValue",
			"value":    1,
			"unitCode": "KGM",
		},
		"countryOfOrigin": map[string]string{
			"@type": "Country",
			"name":  "Indonesia",
		},
		"offers": map[string]any{
			"@type":         "Offer",
			"url":           landing,
			"priceCurrency": "IDR",
			"price":         pricePerKg,
			"availability":  "https://schema.org/" + availability,
			"itemCondition": "https://schema.org/NewCondition",
			"seller": map[string]any{
				"@type": "Organization",
				"name":  "Kerupuk Atom Narita",
				"url":   origin + "/",
			},
			"shippingDetails": []map[string]any{
				{
					"@type": "OfferShippingDetails",
					"shippingRate": map[string]any{
						"@type":    "MonetaryAmount",
						"value":    0,
						"currency": "IDR",
					},
					"shippingDestination": map[string]any{
						"@type":          "DefinedRegion",
						"addressCountry": "ID",
						"postalCode":     kantorPosOriginPostalCode,
					},
					"deliveryTime": map[string]any{
						"@type": "ShippingDeliveryTime",
						"handlingTime": map[string]any{
							"@type":    "QuantitativeValue",
							"minValue": 0,
							"maxValue": 1,
							"unitCode": "DAY",
						},
						"transitTime": map[string]any{
							"@type":    "QuantitativeValue",
							"minValue": 0,
							"maxValue": 1,
							"unitCode": "DAY",
						},
					},
				},
				{
					"@type": "OfferShippingDetails",
					"shippingRate": map[string]any{
						"@type":    "MonetaryAmount",
						"value":    kantorPosMaxRatePerKg(),
						"currency": "IDR",
					},
					"shippingDestination": map[string]any{
						"@type":          "DefinedRegion",
						"addressCountry": "ID",
					},
					"deliveryTime": map[string]any{
						"@type": "ShippingDeliveryTime",
						"handlingTime": map[string]any{
							"@type":    "QuantitativeValue",
							"minValue": 0,
							"maxValue": 1,
							"unitCode": "DAY",
						},
						"transitTime": map[string]any{
							"@type":    "QuantitativeValue",
							"minValue": 4,
							"maxValue": 14,
							"unitCode": "DAY",
						},
					},
				},
			},
			"hasMerchantReturnPolicy": map[string]any{
				"@type":                "MerchantReturnPolicy",
				"applicableCountry":    "ID",
				"returnPolicyCategory": "https://schema.org/MerchantReturnNotPermitted",
				"merchantReturnLink":   origin + "/policies/refund-policy",
			},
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
		"description":    "Empat varian Kerupuk Atom ikan tenggiri asli buatan Narita di Pulau Moro, Kabupaten Karimun, Kepulauan Riau.",
		"url":            origin + "/#produk",
		"productGroupID": storefrontProductGroup,
		"brand":          map[string]string{"@type": "Brand", "name": "Narita"},
		"category":       storeCategory,
		"material":       "Ikan Tenggiri Asli",
		"variesBy":       []string{"https://schema.org/color"},
		"hasVariant":     variants,
	}
}
