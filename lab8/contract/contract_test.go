package contract

import (
	"os"
	"testing"
)

func TestProviderContract(t *testing.T) {
	base := os.Getenv("PROVIDER_URL")
	if base == "" {
		t.Skip("PROVIDER_URL is not set")
	}
	p := Provider{BaseURL: base, ShopID: os.Getenv("PROVIDER_SHOP_ID"), SecretKey: os.Getenv("PROVIDER_SECRET_KEY")}
	if p.ShopID == "" || p.SecretKey == "" {
		t.Log("shop credentials are not set: checking the part of the contract available without a shop")
		RunPublic(t, p)
		return
	}
	Run(t, p)
}
