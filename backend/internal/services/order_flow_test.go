package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/istanbulvitamin/backend/internal/config"
	"github.com/istanbulvitamin/backend/internal/models"
	"github.com/istanbulvitamin/backend/internal/testdb"
	"gorm.io/gorm"
)

var fixtureSeq atomic.Int64

type orderFixture struct {
	t  *testing.T
	db *gorm.DB
}

func newOrderFixture(t *testing.T) orderFixture { return orderFixture{t, testdb.Open(t)} }

func (f orderFixture) ok(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f orderFixture) user() models.User {
	f.t.Helper()
	u := models.User{Email: fmt.Sprintf("u%d@example.test", fixtureSeq.Add(1)), PasswordHash: "x", FirstName: "Test", LastName: "User", IsActive: true}
	f.ok(f.db.Create(&u).Error)
	return u
}

func (f orderFixture) product(price, rate float64, stock int) models.Product {
	f.t.Helper()
	n := fixtureSeq.Add(1)
	p := models.Product{Name: fmt.Sprintf("Ürün %d", n), Slug: fmt.Sprintf("urun-%d", n), SKU: fmt.Sprintf("S%d", n), Price: price, Stock: stock, IsActive: true, TaxRate: rate}
	f.ok(f.db.Create(&p).Error)
	f.ok(f.db.Model(&p).UpdateColumn("tax_rate", rate).Error)
	return p
}

func (f orderFixture) cart(u models.User, p models.Product, qty int) models.Cart {
	f.t.Helper()
	var c models.Cart
	if f.db.Where("user_id = ?", u.ID).First(&c).Error != nil {
		c = models.Cart{UserID: &u.ID}
		f.ok(f.db.Create(&c).Error)
	}
	f.ok(f.db.Create(&models.CartItem{CartID: c.ID, ProductID: p.ID, Quantity: qty}).Error)
	return c
}

func (f orderFixture) order(u models.User, p models.Product, qty int, method string) models.Order {
	f.t.Helper()
	o := models.Order{UserID: &u.ID, PaymentMethod: method, ShippingFirstName: "Test", ShippingLastName: "User"}
	f.ok(NewOrderService(f.db).Create(&o, f.cart(u, p, qty).ID))
	return o
}

func (f orderFixture) stock(p models.Product) int {
	f.t.Helper()
	var got models.Product
	f.ok(f.db.First(&got, p.ID).Error)
	return got.Stock
}

func (f orderFixture) reload(o models.Order) models.Order {
	f.t.Helper()
	var got models.Order
	f.ok(f.db.First(&got, o.ID).Error)
	return got
}

func (f orderFixture) cartItems(u models.User) int64 {
	var n int64
	f.db.Model(&models.CartItem{}).Where("cart_id IN (SELECT id FROM carts WHERE user_id = ?)", u.ID).Count(&n)
	return n
}

func same(a, b float64) bool { return math.Abs(a-b) < 0.001 }

// Fiyatlar KDV dahildir: müşterinin gördüğü tutar siparişe yazılan tutardır.
func TestOrderTotalsMatchCheckout(t *testing.T) {
	f := newOrderFixture(t)
	for _, tc := range []struct {
		name            string
		price, rate     float64
		qty             int
		method          string
		ship, tax, want float64
	}{
		{"500 TL altı standart", 400, 20, 1, "standard", 39.90, 66.67, 439.90},
		{"500 TL üstü standart ücretsiz", 500, 20, 1, "standard", 0, 83.33, 500},
		{"hızlı kargo her zaman ücretli", 1000, 20, 1, "express", 59.90, 166.67, 1059.90},
		{"yüzde 10 KDV", 110, 10, 2, "standard", 39.90, 20, 259.90},
		{"KDV'siz ürün", 600, 0, 1, "standard", 0, 0, 600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, p := f.user(), f.product(tc.price, tc.rate, 5)
			o := models.Order{UserID: &u.ID, PaymentMethod: "bank_transfer", ShippingMethod: tc.method}
			f.ok(NewOrderService(f.db).Create(&o, f.cart(u, p, tc.qty).ID))
			got := f.reload(o)
			if !same(got.ShippingCost, tc.ship) || !same(got.TaxAmount, tc.tax) || !same(got.Total, tc.want) {
				t.Fatalf("kargo=%.2f kdv=%.2f toplam=%.2f; beklenen %.2f %.2f %.2f", got.ShippingCost, got.TaxAmount, got.Total, tc.ship, tc.tax, tc.want)
			}
		})
	}
}

func TestOrderShippingUsesAdminSettings(t *testing.T) {
	f := newOrderFixture(t)
	f.ok(f.db.Create(&[]models.Setting{{Key: "min_free_shipping", Value: "300", Group: "shipping"}, {Key: "default_cargo_fee", Value: "49,50", Group: "shipping"}, {Key: "express_cargo_fee", Value: "75", Group: "shipping"}}).Error)
	for _, tc := range []struct {
		price  float64
		method string
		want   float64
	}{{299, "standard", 348.50}, {300, "standard", 300}, {300, "express", 375}} {
		u, p := f.user(), f.product(tc.price, 20, 1)
		o := models.Order{UserID: &u.ID, PaymentMethod: "bank_transfer", ShippingMethod: tc.method}
		f.ok(NewOrderService(f.db).Create(&o, f.cart(u, p, 1).ID))
		if !same(o.Total, tc.want) {
			t.Errorf("%.0f %s: %.2f, beklenen %.2f", tc.price, tc.method, o.Total, tc.want)
		}
	}
}

func TestOrderCouponIsDeductedOnceAndCounted(t *testing.T) {
	f := newOrderFixture(t)
	limit := 1
	coupon := models.Coupon{Code: "YIRMI", DiscountType: "percentage", DiscountValue: 20, UsageLimit: &limit, IsActive: true}
	f.ok(f.db.Create(&coupon).Error)
	usage := func() int { var c models.Coupon; f.ok(f.db.First(&c, coupon.ID).Error); return c.UsageCount }

	empty := f.product(1000, 20, 0)
	u := f.user()
	o := models.Order{UserID: &u.ID, PaymentMethod: "bank_transfer", CouponCode: "yirmi"}
	if NewOrderService(f.db).Create(&o, f.cart(u, empty, 1).ID) == nil {
		t.Fatal("stoksuz sipariş kabul edildi")
	}
	if usage() != 0 {
		t.Fatal("başarısız sipariş kupon hakkını harcadı")
	}

	u, p := f.user(), f.product(1000, 20, 5)
	o = models.Order{UserID: &u.ID, PaymentMethod: "bank_transfer", CouponCode: "yirmi"}
	f.ok(NewOrderService(f.db).Create(&o, f.cart(u, p, 1).ID))
	if !same(o.Total, 800) || !same(o.DiscountAmount+o.CouponDiscount, 200) || !same(o.TaxAmount, 133.33) || o.CouponCode != "YIRMI" || usage() != 1 {
		t.Fatalf("toplam=%.2f indirim=%.2f+%.2f kdv=%.2f kullanım=%d", o.Total, o.DiscountAmount, o.CouponDiscount, o.TaxAmount, usage())
	}
	u2 := f.user()
	o2 := models.Order{UserID: &u2.ID, PaymentMethod: "bank_transfer", CouponCode: "YIRMI"}
	if NewOrderService(f.db).Create(&o2, f.cart(u2, p, 1).ID) == nil {
		t.Fatal("limiti dolan kupon kabul edildi")
	}
	f.ok(NewOrderService(f.db).CancelByCustomer(o.ID, "test"))
	if usage() != 0 {
		t.Fatal("iptal kupon hakkını geri vermedi")
	}
}

func TestOrderRejectsForeignCartAndInactiveProduct(t *testing.T) {
	f := newOrderFixture(t)
	owner, thief, p := f.user(), f.user(), f.product(100, 20, 5)
	c := f.cart(owner, p, 1)
	o := models.Order{UserID: &thief.ID, PaymentMethod: "bank_transfer"}
	if NewOrderService(f.db).Create(&o, c.ID) == nil || f.cartItems(owner) != 1 {
		t.Fatal("başkasının sepeti sipariş edildi")
	}
	f.ok(f.db.Model(&p).Update("is_active", false).Error)
	o = models.Order{UserID: &owner.ID, PaymentMethod: "bank_transfer"}
	if NewOrderService(f.db).Create(&o, c.ID) == nil {
		t.Fatal("satışta olmayan ürün sipariş edildi")
	}
}

func TestParallelOrdersAllSucceed(t *testing.T) {
	f := newOrderFixture(t)
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		u := f.user()
		c := f.cart(u, f.product(100, 20, 5), 1)
		wg.Go(func() {
			o := models.Order{UserID: &u.ID, PaymentMethod: "bank_transfer"}
			errs[i] = NewOrderService(f.db).Create(&o, c.ID)
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	var numbers int64
	f.db.Model(&models.Order{}).Where("order_number LIKE 'DE-%'").Distinct("order_number").Count(&numbers)
	if numbers != n {
		t.Fatalf("%d farklı sipariş numarası, beklenen %d", numbers, n)
	}
}

func TestOrderRejectsChangedTotal(t *testing.T) {
	f := newOrderFixture(t)
	u, p := f.user(), f.product(400, 20, 5)
	c, seen := f.cart(u, p, 1), 400.0
	o := models.Order{UserID: &u.ID, PaymentMethod: "bank_transfer", ExpectedTotal: &seen}
	if err := NewOrderService(f.db).Create(&o, c.ID); err != ErrTotalChanged {
		t.Fatalf("değişen tutar: %v", err)
	}
	seen = 439.90
	o = models.Order{UserID: &u.ID, PaymentMethod: "bank_transfer", ExpectedTotal: &seen}
	f.ok(NewOrderService(f.db).Create(&o, c.ID))
}

func TestAdminCancelRestoresStockOnce(t *testing.T) {
	f := newOrderFixture(t)
	u, p := f.user(), f.product(100, 20, 10)
	o := f.order(u, p, 3, "bank_transfer")
	f.ok(NewOrderService(f.db).UpdateStatus(o.ID, "cancelled", "", "admin"))
	if f.stock(p) != 10 {
		t.Fatalf("stok %d, beklenen 10", f.stock(p))
	}
	if NewOrderService(f.db).UpdateStatus(o.ID, "cancelled", "", "admin") == nil || f.stock(p) != 10 {
		t.Fatal("ikinci iptal stoğu yeniden artırdı")
	}
}

func TestUnpaidOrderCannotShipOrCountAsRevenue(t *testing.T) {
	f := newOrderFixture(t)
	svc := NewOrderService(f.db)
	unpaid := f.order(f.user(), f.product(1000, 20, 5), 1, "bank_transfer")
	if svc.UpdateStatus(unpaid.ID, "shipped", "", "admin") == nil {
		t.Fatal("ödenmemiş sipariş kargolandı")
	}
	paid := f.order(f.user(), f.product(700, 20, 5), 1, "bank_transfer")
	f.ok(f.db.Model(&paid).Update("payment_status", "paid").Error)
	stats, err := svc.GetDashboardStats()
	f.ok(err)
	chart, err := svc.GetSalesChart()
	f.ok(err)
	if !same(stats["today_revenue"].(float64), 700) || !same(stats["month_revenue"].(float64), 700) || len(chart) != 1 || !same(chart[0]["revenue"].(float64), 700) {
		t.Fatal(stats, chart)
	}
	f.ok(svc.UpdateStatus(paid.ID, "shipped", "", "admin"))
}

func TestPaidTransferCancellationWaitsForManualRefund(t *testing.T) {
	f := newOrderFixture(t)
	u, p := f.user(), f.product(600, 20, 5)
	o := f.order(u, p, 1, "bank_transfer")
	f.ok(f.db.Model(&o).Update("payment_status", "paid").Error)
	svc := NewCancellationService(f.db, NewOrderService(f.db), nil, nil)
	c, err := svc.RequestByCustomer(u.ID, o.ID, "cancel", "other", "")
	f.ok(err)
	queued := func() int64 { _, n, err := svc.ListPending("", 1, 20); f.ok(err); return n }
	if f.reload(o).Status != "cancelled" || f.stock(p) != 5 || queued() != 1 {
		t.Fatalf("iade bekleyen havale kuyrukta değil: %d", queued())
	}
	f.ok(svc.CompleteRefund(7, c.ID))
	var got models.OrderCancellation
	f.ok(f.db.First(&got, c.ID).Error)
	if got.RefundStatus != "completed" || queued() != 0 {
		t.Fatal("iade tamamlanınca kuyruktan çıkmadı")
	}
	if svc.CompleteRefund(7, c.ID) == nil {
		t.Fatal("aynı iade iki kez tamamlandı")
	}

	unpaid := f.order(u, p, 1, "bank_transfer")
	_, err = svc.RequestByCustomer(u.ID, unpaid.ID, "cancel", "other", "")
	f.ok(err)
	if queued() != 0 {
		t.Fatal("ödenmemiş siparişin iptali iade kuyruğuna girdi")
	}
}

func TestAdminCancelOfPaidOrderQueuesRefund(t *testing.T) {
	f := newOrderFixture(t)
	o := f.order(f.user(), f.product(600, 20, 5), 1, "bank_transfer")
	f.ok(f.db.Model(&o).Update("payment_status", "paid").Error)
	f.ok(NewOrderService(f.db).UpdateStatus(o.ID, "cancelled", "", "admin"))
	rows, n, err := NewCancellationService(f.db, NewOrderService(f.db), nil, nil).ListPending("", 1, 20)
	f.ok(err)
	if n != 1 || rows[0].OrderID != o.ID || rows[0].RefundAmount == nil || !same(*rows[0].RefundAmount, 600) {
		t.Fatalf("ödenmiş siparişin iadesi kuyruğa girmedi (%d)", n)
	}
}

func TestParallelCancellationRestoresStockOnce(t *testing.T) {
	f := newOrderFixture(t)
	u, p := f.user(), f.product(100, 20, 10)
	o := f.order(u, p, 2, "bank_transfer")
	svc := NewCancellationService(f.db, NewOrderService(f.db), nil, nil)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _, _ = svc.RequestByCustomer(u.ID, o.ID, "cancel", "other", "") })
	}
	wg.Wait()
	var n int64
	f.db.Model(&models.OrderCancellation{}).Where("order_id = ?", o.ID).Count(&n)
	if f.stock(p) != 10 || n != 1 {
		t.Fatalf("stok=%d talep=%d", f.stock(p), n)
	}
}

func payTRFixture(f orderFixture) (*PaymentService, func(o models.Order, status string) error) {
	svc := NewPaymentService(f.db, &config.Config{AppEnv: "production", PayTRMerchantID: "1", PayTRMerchantKey: "k", PayTRMerchantSalt: "s"})
	return svc, func(o models.Order, status string) error {
		oid, amount := fmt.Sprintf("IVP%d", o.ID), fmt.Sprintf("%.0f", o.Total*100)
		m := hmac.New(sha256.New, []byte("k"))
		m.Write([]byte(oid + "s" + status + amount))
		return svc.HandleCallback(map[string]string{"merchant_oid": oid, "status": status, "total_amount": amount, "hash": base64.StdEncoding.EncodeToString(m.Sum(nil))})
	}
}

func TestFailedCardPaymentGivesCartBack(t *testing.T) {
	f := newOrderFixture(t)
	u, p := f.user(), f.product(100, 20, 10)
	o := f.order(u, p, 2, "credit_card")
	_, callback := payTRFixture(f)
	f.ok(callback(o, "failed"))
	f.ok(callback(o, "failed"))
	var item models.CartItem
	f.ok(f.db.Where("product_id = ?", p.ID).First(&item).Error)
	if f.cartItems(u) != 1 || item.Quantity != 2 || f.stock(p) != 10 || f.reload(o).PaymentStatus != "failed" {
		t.Fatalf("sepet=%d adet=%d stok=%d", f.cartItems(u), item.Quantity, f.stock(p))
	}
}

func TestPaymentForCancelledOrderIsRecordedForRefund(t *testing.T) {
	f := newOrderFixture(t)
	o := f.order(f.user(), f.product(600, 20, 10), 1, "credit_card")
	pay, callback := payTRFixture(f)
	f.ok(NewOrderService(f.db).UpdateStatus(o.ID, "cancelled", "", "admin"))
	f.ok(callback(o, "success"))
	f.ok(callback(o, "success"))
	got := f.reload(o)
	_, n, err := NewCancellationService(f.db, NewOrderService(f.db), nil, pay).ListPending("", 1, 20)
	f.ok(err)
	if got.Status != "cancelled" || got.PaymentStatus != "paid" || !strings.HasPrefix(got.PaymentID, "IVP") || n != 1 {
		t.Fatalf("%s %s %q kuyruk=%d", got.Status, got.PaymentStatus, got.PaymentID, n)
	}
}

func TestAbandonedCardOrdersExpire(t *testing.T) {
	f := newOrderFixture(t)
	svc := NewOrderService(f.db)
	age := func(o models.Order, d time.Duration) {
		f.ok(f.db.Model(&o).UpdateColumn("created_at", time.Now().Add(-d)).Error)
	}
	u, p := f.user(), f.product(100, 20, 100)
	abandoned := f.order(u, p, 1, "credit_card")
	age(abandoned, 3*time.Hour)
	fresh := f.order(f.user(), p, 1, "credit_card")
	ancient := f.order(f.user(), p, 1, "credit_card")
	age(ancient, 30*24*time.Hour)
	transfer := f.order(f.user(), p, 1, "bank_transfer")
	age(transfer, 3*time.Hour)
	n, err := svc.ExpireAbandonedCardOrders(time.Now())
	f.ok(err)
	if n != 1 || f.reload(abandoned).Status != "cancelled" || f.stock(p) != 97 || f.cartItems(u) != 1 {
		t.Fatalf("n=%d stok=%d", n, f.stock(p))
	}
	for _, o := range []models.Order{fresh, ancient, transfer} {
		if f.reload(o).Status != "pending" {
			t.Fatal("yanlış sipariş iptal edildi")
		}
	}
}

// Ödeme formu hazırlanamazsa müşteri ürünlerini yeniden toplamak zorunda kalmamalı.
func TestAbandonCardOrderOnlyTouchesUnpaidCards(t *testing.T) {
	f := newOrderFixture(t)
	svc := NewOrderService(f.db)
	u, p := f.user(), f.product(100, 20, 10)
	o := f.order(u, p, 2, "credit_card")
	done, err := svc.AbandonCardOrder(o.ID, "Ödeme başlatılamadı", "system")
	f.ok(err)
	if !done || f.reload(o).Status != "cancelled" || f.stock(p) != 10 || f.cartItems(u) != 1 {
		t.Fatalf("durum=%s stok=%d", f.reload(o).Status, f.stock(p))
	}
	paid := f.order(f.user(), p, 1, "credit_card")
	f.ok(f.db.Model(&paid).Updates(map[string]any{"payment_status": "paid", "payment_id": "IV1"}).Error)
	transfer := f.order(f.user(), p, 1, "bank_transfer")
	for _, x := range []models.Order{paid, transfer} {
		done, err := svc.AbandonCardOrder(x.ID, "", "system")
		f.ok(err)
		if done || f.reload(x).Status != "pending" {
			t.Fatal("ödenmiş ya da havaleli sipariş iptal edildi")
		}
	}
}

// Ödenmemiş siparişin iptalinde iade tutarı görünmemeli; para sonradan gelirse aynı kayıt iade kuyruğuna girmeli.
func TestUnpaidCancellationOwesNothingUntilPaid(t *testing.T) {
	f := newOrderFixture(t)
	u := f.user()
	o := f.order(u, f.product(100, 20, 10), 1, "bank_transfer")
	svc := NewCancellationService(f.db, NewOrderService(f.db), nil, nil)
	c, err := svc.RequestByCustomer(u.ID, o.ID, "cancel", "other", "")
	f.ok(err)
	if c.RefundAmount != nil {
		t.Fatalf("ödenmemiş sipariş için iade tutarı: %v", *c.RefundAmount)
	}
	f.ok(f.db.Model(&o).Update("payment_status", "paid").Error)
	f.ok(f.db.Transaction(func(tx *gorm.DB) error { return queueRefund(tx, f.reload(o), "geç ödeme") }))
	rows, n, err := svc.ListPending("", 1, 20)
	f.ok(err)
	if n != 1 || rows[0].ID != c.ID || rows[0].RefundAmount == nil || *rows[0].RefundAmount != o.Total {
		t.Fatalf("kuyruk: %d %+v", n, rows)
	}
}

// PayTR bağlı değilken iade "tamamlandı" görünmemeli; sahte iade yalnızca açıkça izin verilen deneme ortamında olur.
func TestCardRefundNeedsPayTROrExplicitMock(t *testing.T) {
	f := newOrderFixture(t)
	for _, tc := range []struct{ name, env, mock, paymentID, want string }{
		{"geliştirme, izin yok", "development", "false", "IVPLOCAL", "failed"},
		{"canlı, izin açık kalmış", "production", "true", "DEV-1", "failed"},
		{"deneme ortamı", "development", "true", "DEV-1", "completed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PAYMENT_MOCK_ENABLED", tc.mock)
			o := f.order(f.user(), f.product(600, 20, 5), 1, "credit_card")
			f.ok(f.db.Model(&o).Updates(map[string]any{"payment_status": "paid", "status": "cancelled", "payment_id": tc.paymentID}).Error)
			amount := o.Total
			c := models.OrderCancellation{OrderID: o.ID, Type: "cancel", Status: "completed", Reason: "other", RefundAmount: &amount, RefundStatus: "pending"}
			f.ok(f.db.Create(&c).Error)
			svc := NewCancellationService(f.db, NewOrderService(f.db), nil, NewPaymentService(f.db, &config.Config{AppEnv: tc.env}))
			err := svc.CompleteRefund(1, c.ID)
			f.ok(f.db.First(&c, c.ID).Error)
			if c.RefundStatus != tc.want || (err == nil) != (tc.want == "completed") {
				t.Fatalf("iade=%s hata=%v", c.RefundStatus, err)
			}
		})
	}
}
