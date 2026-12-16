package httpserver

import "example.com/go-web-app/internal/catalog"

// Each detail page describes the displayed Product and links the other variants.
func productGroupSchema(origin string, item product, packGrams, availableGrams int64) map[string]any {
	availability := "OutOfStock"
	if availableGrams >= packGrams {
		availability = "InStock"
	}
	packKey := catalog.PackKey(item.Key, packGrams)
	landing := origin + "/produk/" + packKey
	weightVal := any(1)
	weightUnit := "KGM"
	if packGrams == catalog.Pack500g {
		weightVal = 500
		weightUnit = "GRM"
	}
	variants := []map[string]any{{
		"@type":                "Product",
		"inProductGroupWithID": storefrontProductGroup,
		"name":                 item.PackTitle(packGrams),
		"description":          item.Description(),
		"sku":                  packKey,
		"mpn":                  packKey,
		"productID":            item.PackID(packGrams),
		"url":                  landing,
		"image":                []string{origin + "/static/" + item.FeedImage, origin + "/static/" + item.Image},
		"color":                item.Color,
		"size":                 item.PackLabel(packGrams),
		"brand":                map[string]string{"@type": "Brand", "name": "Narita"},
		"category":             storeCategory,
		"weight": map[string]any{
			"@type":    "QuantitativeValue",
			"value":    weightVal,
			"unitCode": weightUnit,
		},
		"countryOfOrigin": map[string]string{
			"@type": "Country",
			"name":  "Indonesia",
		},
		"offers": map[string]any{
			"@type":         "Offer",
			"url":           landing,
			"priceCurrency": "IDR",
			"price":         item.PackPrice(packGrams),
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
		for _, otherPack := range []int64{catalog.Pack500g, catalog.Pack1Kg} {
			otherKey := catalog.PackKey(other.Key, otherPack)
			if otherKey != packKey {
				variants = append(variants, map[string]any{"url": origin + "/produk/" + otherKey})
			}
		}
	}
	return map[string]any{
		"@context":       "https://schema.org",
		"@type":          "ProductGroup",
		"name":           "Kerupuk Atom Narita",
		"description":    "Empat varian Kerupuk Atom ikan tenggiri asli buatan Narita di Pulau Moro, Kabupaten Karimun, Kepulauan Riau dalam kemasan 500 g dan 1 kg.",
		"url":            origin + "/#produk",
		"productGroupID": storefrontProductGroup,
		"brand":          map[string]string{"@type": "Brand", "name": "Narita"},
		"category":       storeCategory,
		"material":       "Ikan Tenggiri Asli",
		"variesBy":       []string{"https://schema.org/color", "https://schema.org/size"},
		"hasVariant":     variants,
	}
}
