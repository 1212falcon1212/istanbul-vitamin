package services

import (
	"context"
	"errors"
	"testing"

	"github.com/istanbulvitamin/backend/internal/integrations/aras"
	"github.com/istanbulvitamin/backend/internal/models"
)

type fakeCargo struct {
	cancelErr, returnErr error
	cancels, returns     int
}

func (c *fakeCargo) CancelShipment(context.Context, uint64) error { c.cancels++; return c.cancelErr }
func (c *fakeCargo) CreateReturnShipment(context.Context, uint64) error {
	c.returns++
	return c.returnErr
}

func TestApproveCancellationOfShippedOrder(t *testing.T) {
	f := newOrderFixture(t)
	for _, tc := range []struct {
		name          string
		first, second error
		status        string
		stock         int
	}{
		{"kargo iptal edildi", nil, nil, "cancelled", 5},
		{"Aras hatasından sonra yeniden denendi", errors.New("servis kapalı"), nil, "cancelled", 5},
		{"irsaliye kesilmiş", aras.ErrCannotCancel, nil, "refunded", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, p := f.user(), f.product(600, 20, 5)
			o := f.order(u, p, 1, "bank_transfer")
			f.ok(f.db.Model(&o).Updates(map[string]any{"payment_status": "paid", "status": "shipped"}).Error)
			cargo := &fakeCargo{cancelErr: tc.first}
			svc := NewCancellationService(f.db, NewOrderService(f.db), cargo, nil)
			c, err := svc.RequestByCustomer(u.ID, o.ID, "cancel", "other", "")
			f.ok(err)
			err = svc.ApproveByAdmin(1, c.ID)
			if tc.first != nil && !errors.Is(tc.first, aras.ErrCannotCancel) {
				var stuck models.OrderCancellation
				f.ok(f.db.First(&stuck, c.ID).Error)
				if err == nil || stuck.Status != "requested" || f.reload(o).Status != "shipped" {
					t.Fatalf("talep yeniden denenemez durumda: %s %v", stuck.Status, err)
				}
				cargo.cancelErr = tc.second
				err = svc.ApproveByAdmin(1, c.ID)
			}
			f.ok(err)
			if got := f.reload(o).Status; got != tc.status || f.stock(p) != tc.stock {
				t.Fatalf("durum=%s stok=%d", got, f.stock(p))
			}
			if svc.ApproveByAdmin(1, c.ID) == nil {
				t.Fatal("tamamlanan talep yeniden onaylandı")
			}
		})
	}
}

// Yönetici, müşterinin açık talebi varken siparişi elle iptal ederse para iki kez iade edilmemeli.
func TestCancelWithOpenRequestQueuesOneRefund(t *testing.T) {
	f := newOrderFixture(t)
	u := f.user()
	o := f.order(u, f.product(600, 20, 5), 1, "bank_transfer")
	f.ok(f.db.Model(&o).Updates(map[string]any{"payment_status": "paid", "aras_integration_code": "IV-1"}).Error)
	cargo := &fakeCargo{}
	svc := NewCancellationService(f.db, NewOrderService(f.db), cargo, nil)
	c, err := svc.RequestByCustomer(u.ID, o.ID, "cancel", "other", "")
	f.ok(err)
	f.ok(NewOrderService(f.db).UpdateStatus(o.ID, "cancelled", "", "admin"))
	f.ok(svc.ApproveByAdmin(1, c.ID))
	rows, n, err := svc.ListPending("", 1, 20)
	f.ok(err)
	if n != 1 || rows[0].ID != c.ID {
		t.Fatalf("iade kuyruğunda %d kayıt", n)
	}
}
