package services

import (
	"fmt"
	"github.com/istanbulvitamin/backend/internal/models"
	"github.com/istanbulvitamin/backend/internal/testdb"
	"testing"
	"time"
)

func TestLocalAddressUpdate(t *testing.T) {
	db := testdb.Open(t)
	tx := db.Begin()
	defer tx.Rollback()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	user := models.User{Email: fmt.Sprintf("return-%d@example.test", time.Now().UnixNano()), PasswordHash: "test-only", FirstName: "Test", LastName: "Return", IsActive: true}
	check(tx.Create(&user).Error)
	svc := NewAddressService(tx)
	initial := models.Address{UserID: user.ID, Title: "Ev", FirstName: "Test", LastName: "Kullanıcı", Phone: "5550000000", City: "İstanbul", District: "Fatih", AddressLine: "İlk adres", IsDefault: true}
	check(svc.Create(&initial))
	createdAt := initial.CreatedAt
	edited := models.Address{ID: initial.ID, UserID: user.ID, Title: "İş", FirstName: "Test", LastName: "Kullanıcı", Phone: "5550000000", City: "İstanbul", District: "Fatih", AddressLine: "Yeni adres"}
	check(svc.Update(&edited))
	var stored models.Address
	check(tx.First(&stored, initial.ID).Error)
	if stored.AddressLine != "Yeni adres" || stored.IsDefault || !stored.CreatedAt.Equal(createdAt) {
		t.Fatal("address edit or creation timestamp not preserved")
	}
	edited.UserID++
	if svc.Update(&edited) == nil {
		t.Fatal("accepted foreign address")
	}
}
