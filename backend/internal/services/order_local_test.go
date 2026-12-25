package services

import (
	"fmt"
	"github.com/istanbulvitamin/backend/internal/models"
	"github.com/istanbulvitamin/backend/internal/testdb"
	"testing"
	"time"
)

func TestLocalBankTransferOrderCreation(t *testing.T) {
	db := testdb.Open(t)
	tx := db.Begin()
	defer tx.Rollback()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	product := models.Product{Name: "Test", Slug: "test", SKU: "T1", Price: 100, Stock: 10, IsActive: true, TaxRate: 20}
	check(tx.Create(&product).Error)
	user := models.User{Email: fmt.Sprintf("order-check-%d@example.test", time.Now().UnixNano()), PasswordHash: "test-only", FirstName: "Test", LastName: "Order", IsActive: true}
	check(tx.Create(&user).Error)
	for i := 0; i < 2; i++ {
		cart := models.Cart{UserID: &user.ID}
		check(tx.Create(&cart).Error)
		check(tx.Create(&models.CartItem{CartID: cart.ID, ProductID: product.ID, Quantity: 1}).Error)
		order := models.Order{UserID: &user.ID, PaymentMethod: "bank_transfer", ShippingFirstName: "Test", ShippingLastName: "Order"}
		check(NewOrderService(tx).Create(&order, cart.ID))
		if order.Status != "pending" || order.PaymentID != "" {
			t.Fatal("transfer order must remain unpaid and pending")
		}
		var count int64
		check(tx.Model(&models.Order{}).Where("id = ? AND aras_integration_code IS NULL", order.ID).Count(&count).Error)
		if count != 1 {
			t.Fatal("missing cargo code must be NULL")
		}
		check(tx.Model(&models.CartItem{}).Where("cart_id = ?", cart.ID).Count(&count).Error)
		if count != 0 {
			t.Fatal("ordered cart was not cleared")
		}
	}
}
