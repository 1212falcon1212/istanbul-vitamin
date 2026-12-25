package services

import (
	"testing"

	"github.com/istanbulvitamin/backend/internal/models"
	"github.com/istanbulvitamin/backend/internal/testdb"
)

func TestCreateKeepsZeroTaxAndInactive(t *testing.T) {
	db := testdb.Open(t)
	p := models.Product{Name: "KDV'siz", SKU: "Z1", Price: 10, TaxRate: 0, IsActive: false}
	if err := NewProductService(db).Create(&p, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	var got models.Product
	if err := db.First(&got, p.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TaxRate != 0 || got.IsActive {
		t.Fatalf("kdv=%v aktif=%v", got.TaxRate, got.IsActive)
	}
}
