package aras

import (
	"context"
	"strings"
	"testing"

	"github.com/istanbulvitamin/backend/internal/models"
	"github.com/istanbulvitamin/backend/internal/testdb"
)

type fixedConfig struct{ ConfigProvider }

func (fixedConfig) ArasConfig() (Config, error) { return testConfig(), nil }

// Telefon bilerek boş: ödeme kontrolü kalkarsa akış telefon hatasında durur, dışarıya istek gitmez.
func TestUnpaidOrderIsNotSentToCarrier(t *testing.T) {
	db := testdb.Open(t)
	user := models.User{Email: "aras@example.test", FirstName: "A", LastName: "B"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	order := models.Order{UserID: &user.ID, OrderNumber: "IV-UNPAID", Status: "pending", PaymentStatus: "pending", Source: "web"}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	err := NewService(db, fixedConfig{}, nil).CreateShipment(context.Background(), order.ID)
	if err == nil || !strings.Contains(err.Error(), "ödeme onaylanmadan") {
		t.Fatalf("ödenmemiş sipariş engellenmedi: %v", err)
	}
}
