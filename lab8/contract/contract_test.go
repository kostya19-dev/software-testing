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
	Run(t, Provider{BaseURL: base, ShopID: os.Getenv("PROVIDER_SHOP_ID"), SecretKey: os.Getenv("PROVIDER_SECRET_KEY")})
}
