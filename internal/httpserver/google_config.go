package httpserver

import (
	"errors"
	"os"
	"regexp"
	"strings"
)

// Default Google tag destinations shared with the Narita Shopify storefront.
const (
	defaultMeasurementID    = "G-WFMQGQ7MTS"
	defaultAdsID            = "AW-18162754374"
	defaultAdsPageViewLabel = "ZXQcCOCewskdEMbG1tRD"
	defaultAdsViewItemLabel = "u6KPCOOewskdEMbG1tRD"
	defaultMerchantTag      = "MC-EHZ6ZQGRFJ"

	shopGeoLatitude  = 0.752988
	shopGeoLongitude = 103.709734
	shopFullPlusCode = "6PG5QP35+5VX"
)

var (
	validSiteVerificationMeta = regexp.MustCompile(`^[A-Za-z0-9_-]{10,128}$`)
	validSiteVerificationFile = regexp.MustCompile(`^google[0-9a-fA-F]{16}\.html$`)
	validGA4MeasurementID     = regexp.MustCompile(`^G-[A-Z0-9]{4,20}$`)
	validGoogleAdsID          = regexp.MustCompile(`^AW-[0-9]{6,20}$`)
	validGoogleAdsLabel       = regexp.MustCompile(`^[A-Za-z0-9_-]{6,64}$`)
	validMerchantTagID        = regexp.MustCompile(`^MC-[A-Z0-9]{4,20}$`)
	validBusinessPlaceID      = regexp.MustCompile(`^[A-Za-z0-9_-]{10,128}$`)
	validGoogleStoreCode      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

type googleConfig struct {
	SiteVerificationMeta string
	SiteVerificationFile string
	MeasurementID        string
	GA4APISecret         string
	AdsID                string
	AdsPageViewLabel     string
	AdsViewItemLabel     string
	AdsPurchaseLabel     string
	MerchantTagID        string
	BusinessPlaceID      string
	StoreCode            string
}

func (c googleConfig) AdsPageViewTarget() string {
	return c.AdsID + "/" + c.AdsPageViewLabel
}

func (c googleConfig) AdsViewItemTarget() string {
	return c.AdsID + "/" + c.AdsViewItemLabel
}

func (c googleConfig) AdsPurchaseTarget() string {
	if c.AdsPurchaseLabel == "" {
		return ""
	}
	return c.AdsID + "/" + c.AdsPurchaseLabel
}

func mustDefaultGoogleConfig() googleConfig {
	return googleConfig{
		MeasurementID:    defaultMeasurementID,
		AdsID:            defaultAdsID,
		AdsPageViewLabel: defaultAdsPageViewLabel,
		AdsViewItemLabel: defaultAdsViewItemLabel,
		MerchantTagID:    defaultMerchantTag,
	}
}

func loadGoogleConfig() (googleConfig, error) {
	cfg := mustDefaultGoogleConfig()
	cfg.SiteVerificationMeta = strings.TrimSpace(os.Getenv("NARITA_GOOGLE_SITE_VERIFICATION"))
	if cfg.SiteVerificationMeta != "" && !validSiteVerificationMeta.MatchString(cfg.SiteVerificationMeta) {
		return googleConfig{}, errors.New("NARITA_GOOGLE_SITE_VERIFICATION must be 10-128 alphanumeric, '_' or '-' characters")
	}
	cfg.SiteVerificationFile = strings.TrimSpace(os.Getenv("NARITA_GOOGLE_SITE_VERIFICATION_FILE"))
	if cfg.SiteVerificationFile != "" && !validSiteVerificationFile.MatchString(cfg.SiteVerificationFile) {
		return googleConfig{}, errors.New("NARITA_GOOGLE_SITE_VERIFICATION_FILE must match google<16-hex-chars>.html")
	}
	if v := strings.TrimSpace(os.Getenv("NARITA_GA4_MEASUREMENT_ID")); v != "" {
		if !validGA4MeasurementID.MatchString(v) {
			return googleConfig{}, errors.New("NARITA_GA4_MEASUREMENT_ID must match G-XXXXXXXX")
		}
		cfg.MeasurementID = v
	}
	cfg.GA4APISecret = strings.TrimSpace(os.Getenv("NARITA_GA4_API_SECRET"))
	if v := strings.TrimSpace(os.Getenv("NARITA_GOOGLE_ADS_ID")); v != "" {
		if !validGoogleAdsID.MatchString(v) {
			return googleConfig{}, errors.New("NARITA_GOOGLE_ADS_ID must match AW-XXXXXXXX")
		}
		cfg.AdsID = v
	}
	if v := strings.TrimSpace(os.Getenv("NARITA_GOOGLE_ADS_PAGE_VIEW_LABEL")); v != "" {
		if !validGoogleAdsLabel.MatchString(v) {
			return googleConfig{}, errors.New("NARITA_GOOGLE_ADS_PAGE_VIEW_LABEL is invalid")
		}
		cfg.AdsPageViewLabel = v
	}
	if v := strings.TrimSpace(os.Getenv("NARITA_GOOGLE_ADS_VIEW_ITEM_LABEL")); v != "" {
		if !validGoogleAdsLabel.MatchString(v) {
			return googleConfig{}, errors.New("NARITA_GOOGLE_ADS_VIEW_ITEM_LABEL is invalid")
		}
		cfg.AdsViewItemLabel = v
	}
	if v := strings.TrimSpace(os.Getenv("NARITA_GOOGLE_ADS_PURCHASE_LABEL")); v != "" {
		if !validGoogleAdsLabel.MatchString(v) {
			return googleConfig{}, errors.New("NARITA_GOOGLE_ADS_PURCHASE_LABEL is invalid")
		}
		cfg.AdsPurchaseLabel = v
	}
	if v := strings.TrimSpace(os.Getenv("NARITA_GOOGLE_MERCHANT_TAG_ID")); v != "" {
		if !validMerchantTagID.MatchString(v) {
			return googleConfig{}, errors.New("NARITA_GOOGLE_MERCHANT_TAG_ID must match MC-XXXXXXXX")
		}
		cfg.MerchantTagID = v
	}
	if v := strings.TrimSpace(os.Getenv("NARITA_GOOGLE_BUSINESS_PLACE_ID")); v != "" {
		if !validBusinessPlaceID.MatchString(v) {
			return googleConfig{}, errors.New("NARITA_GOOGLE_BUSINESS_PLACE_ID is invalid")
		}
		cfg.BusinessPlaceID = v
	}
	if v := strings.TrimSpace(os.Getenv("NARITA_GOOGLE_STORE_CODE")); v != "" {
		if !validGoogleStoreCode.MatchString(v) {
			return googleConfig{}, errors.New("NARITA_GOOGLE_STORE_CODE must be 1-64 alphanumeric, '_' or '-' characters")
		}
		cfg.StoreCode = v
	}
	return cfg, nil
}
