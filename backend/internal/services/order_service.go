package services

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/istanbulvitamin/backend/internal/models"
	"github.com/istanbulvitamin/backend/internal/pricing"
	"github.com/istanbulvitamin/backend/internal/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type OrderService struct {
	db             *gorm.DB
	invoiceTrigger func(orderID uint64)
}

func NewOrderService(db *gorm.DB) *OrderService {
	return &OrderService{db: db}
}

// SetInvoiceTrigger shipped geçişinde arka planda çalıştırılacak callback'i bağlar.
// main.go içinde Bizimhesap orchestrator'a yönlendirmek için kullanılır.
func (s *OrderService) SetInvoiceTrigger(fn func(orderID uint64)) {
	s.invoiceTrigger = fn
}

// ErrTotalChanged müşteri ödeme ekranındayken fiyat, kargo ya da kupon değiştiğinde döner.
var ErrTotalChanged = errors.New("sepetinizdeki fiyatlar güncellendi, lütfen yeni toplamı kontrol edip tekrar deneyin")

// Create yeni siparis olusturur. Sepet ogelerini siparis kalemlerine kopyalar, stok duser, sepet temizlenir.
// Fiyatlar KDV dahildir: toplam = ürünler - indirim + kargo; TaxAmount bu toplamın
// içindeki ürün KDV'sidir, üstüne eklenmez.
func (s *OrderService) Create(order *models.Order, cartID uint64) error {
	if order.UserID == nil {
		return errors.New("sepet bulunamadı")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		// Sepeti kilitle: çift tıklama aynı sepetten iki sipariş çıkarmasın.
		// Primary image yoksa snapshot boş kalmasın diye sort_order'a göre ilk kaydı
		// alıyoruz; primary varsa zaten sort_order=0 olur.
		var cart models.Cart
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ?", *order.UserID).First(&cart, cartID).Error; err != nil {
			return errors.New("sepet bulunamadı")
		}
		err := tx.
			Preload("Product").
			Preload("Product.Images", func(db *gorm.DB) *gorm.DB {
				return db.Order("is_primary DESC, sort_order ASC, id ASC")
			}).
			Preload("Variant").
			Where("cart_id = ?", cart.ID).Order("id ASC").Find(&cart.Items).Error
		if err != nil {
			return errors.New("sepet bulunamadı")
		}

		if len(cart.Items) == 0 {
			return errors.New("sepet boş, sipariş oluşturulamaz")
		}

		lines := make([]pricing.Line, len(cart.Items))
		var subtotal int64
		for i, item := range cart.Items {
			if item.Product == nil || !item.Product.IsActive || item.Quantity <= 0 {
				return errors.New("sepetinizde artık satışta olmayan bir ürün var")
			}
			if item.VariantID != nil && (item.Variant == nil || !item.Variant.IsActive || item.Variant.ProductID != item.ProductID) {
				return fmt.Errorf("%s için seçilen seçenek artık satışta değil", item.Product.Name)
			}
			lines[i] = pricing.Line{Gross: pricing.Cents(cartItemPrice(item)) * int64(item.Quantity), Rate: item.Product.TaxRate}
			subtotal += lines[i].Gross
		}

		var discount int64
		if order.CouponCode != "" {
			coupons := NewCouponService(tx)
			coupon, amount, err := coupons.Validate(order.CouponCode, pricing.Lira(subtotal), order.UserID)
			if err != nil {
				return err
			}
			if err := coupons.claim(coupon.ID); err != nil {
				return err
			}
			order.CouponCode, discount = coupon.Code, pricing.Cents(amount)
		}

		var rows []models.Setting
		if err := tx.Where("`key` IN ?", pricing.ShippingKeys).Find(&rows).Error; err != nil {
			return errors.New("kargo ücreti hesaplanamadı")
		}
		settings := make(map[string]string, len(rows))
		for _, row := range rows {
			settings[row.Key] = row.Value
		}
		shipping := pricing.ShippingFrom(settings).Cost(order.ShippingMethod, subtotal)

		var tax int64
		for _, split := range pricing.SplitLines(lines, discount) {
			tax += split.Tax
		}
		total := subtotal - discount + shipping
		if order.ExpectedTotal != nil && pricing.Cents(*order.ExpectedTotal) != total {
			return ErrTotalChanged
		}
		order.PricesIncludeTax = true
		order.Subtotal = pricing.Lira(subtotal)
		order.DiscountAmount = 0
		order.CouponDiscount = pricing.Lira(discount)
		order.ShippingCost = pricing.Lira(shipping)
		order.TaxAmount = pricing.Lira(tax)
		order.Total = pricing.Lira(total)

		if order.Status == "" {
			order.Status = "pending"
		}
		if order.Source == "" {
			order.Source = "web"
		}

		// Numara satırın kendi ID'sinden türetilir; aynı anda gelen siparişler çakışmaz.
		order.OrderNumber = "T" + rand.Text()[:19]
		if err := tx.Create(order).Error; err != nil {
			return errors.New("sipariş oluşturulurken bir hata oluştu")
		}
		order.OrderNumber = utils.GenerateOrderNumber(uint(order.ID))
		if err := tx.Model(order).UpdateColumn("order_number", order.OrderNumber).Error; err != nil {
			return errors.New("sipariş oluşturulurken bir hata oluştu")
		}

		// Siparis kalemlerini olustur
		for i, item := range cart.Items {
			productImage := ""
			if len(item.Product.Images) > 0 {
				productImage = item.Product.Images[0].ImageURL
			}

			orderItem := models.OrderItem{
				OrderID:      order.ID,
				ProductID:    &item.ProductID,
				VariantID:    item.VariantID,
				ProductName:  item.Product.Name,
				ProductSKU:   item.Product.SKU,
				ProductImage: productImage,
				Quantity:     item.Quantity,
				UnitPrice:    cartItemPrice(item),
				TotalPrice:   pricing.Lira(lines[i].Gross),
				TaxRate:      &item.Product.TaxRate,
			}
			if err := tx.Create(&orderItem).Error; err != nil {
				return errors.New("sipariş kalemleri oluşturulurken bir hata oluştu")
			}
		}

		if err := reserveStock(tx, cart.Items); err != nil {
			return err
		}

		// Durum gecmisini olustur
		history := models.OrderStatusHistory{
			OrderID:   order.ID,
			OldStatus: "",
			NewStatus: order.Status,
			Note:      "Sipariş oluşturuldu",
			ChangedBy: "system",
		}
		if err := tx.Create(&history).Error; err != nil {
			return errors.New("sipariş durumu kaydedilirken bir hata oluştu")
		}

		// Sepeti temizle
		if err := tx.Where("cart_id = ?", cart.ID).Delete(&models.CartItem{}).Error; err != nil {
			return errors.New("sepet temizlenirken bir hata oluştu")
		}

		return nil
	})
}

func cartItemPrice(item models.CartItem) float64 {
	if item.Variant != nil {
		return item.Variant.Price
	}
	return item.Product.Price
}

// reserveStock stoğu koşullu düşer: WHERE stock >= qty + rows affected kontrolü.
// Aynı anda gelen iki sipariş varsa biri başarısız olur ve TX rollback edilir.
// Satırlar hep aynı sırayla kilitlenir ki kesişen sepetler birbirini beklemesin.
func reserveStock(tx *gorm.DB, items []models.CartItem) error {
	items = slices.Clone(items)
	slices.SortFunc(items, func(a, b models.CartItem) int { return cmp.Compare(a.ProductID, b.ProductID) })
	for _, item := range items {
		q := tx.Model(&models.Product{}).Where("id = ? AND stock >= ?", item.ProductID, item.Quantity)
		if item.VariantID != nil {
			q = tx.Model(&models.ProductVariant{}).Where("id = ? AND stock >= ?", *item.VariantID, item.Quantity)
		}
		res := q.UpdateColumn("stock", gorm.Expr("stock - ?", item.Quantity))
		if res.Error != nil {
			return errors.New("stok güncellenirken bir hata oluştu")
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("%s için yeterli stok yok", item.Product.Name)
		}
		if err := tx.Model(&models.Product{}).Where("id = ?", item.ProductID).
			UpdateColumn("sold_count", gorm.Expr("sold_count + ?", item.Quantity)).Error; err != nil {
			return errors.New("satış sayısı güncellenirken bir hata oluştu")
		}
	}
	return nil
}

// releaseReservation gönderilmeyen siparişin stoğunu, satış sayısını ve kupon hakkını geri verir.
func releaseReservation(tx *gorm.DB, order models.Order) error {
	var items []models.OrderItem
	if err := tx.Where("order_id = ?", order.ID).Order("product_id ASC").Find(&items).Error; err != nil {
		return err
	}
	for _, it := range items {
		if it.VariantID != nil {
			if err := tx.Model(&models.ProductVariant{}).Where("id = ?", *it.VariantID).
				UpdateColumn("stock", gorm.Expr("stock + ?", it.Quantity)).Error; err != nil {
				return err
			}
		} else if it.ProductID != nil {
			if err := tx.Model(&models.Product{}).Where("id = ?", *it.ProductID).
				UpdateColumn("stock", gorm.Expr("stock + ?", it.Quantity)).Error; err != nil {
				return err
			}
		}
		if it.ProductID != nil {
			if err := tx.Model(&models.Product{}).Where("id = ? AND sold_count >= ?", *it.ProductID, it.Quantity).
				UpdateColumn("sold_count", gorm.Expr("sold_count - ?", it.Quantity)).Error; err != nil {
				return err
			}
		}
	}
	if order.CouponCode != "" {
		return tx.Model(&models.Coupon{}).Where("code = ? AND usage_count > 0", order.CouponCode).
			UpdateColumn("usage_count", gorm.Expr("usage_count - 1")).Error
	}
	return nil
}

// restoreCart ödemesi tamamlanmayan siparişin ürünlerini müşterinin sepetine geri koyar.
func restoreCart(tx *gorm.DB, order models.Order) error {
	if order.UserID == nil {
		return nil
	}
	cart := models.Cart{UserID: order.UserID}
	if err := tx.Where("user_id = ?", *order.UserID).Order("id ASC").FirstOrCreate(&cart).Error; err != nil {
		return err
	}
	var items []models.OrderItem
	if err := tx.Where("order_id = ? AND product_id IS NOT NULL", order.ID).Order("id ASC").Find(&items).Error; err != nil {
		return err
	}
	for _, it := range items {
		q := tx.Model(&models.CartItem{}).Where("cart_id = ? AND product_id = ?", cart.ID, *it.ProductID)
		if it.VariantID != nil {
			q = q.Where("variant_id = ?", *it.VariantID)
		} else {
			q = q.Where("variant_id IS NULL")
		}
		var n int64
		if err := q.Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			continue // müşteri ürünü bu arada yeniden eklemiş
		}
		if err := tx.Create(&models.CartItem{CartID: cart.ID, ProductID: *it.ProductID, VariantID: it.VariantID, Quantity: it.Quantity}).Error; err != nil {
			return err
		}
	}
	return nil
}

// GetByID siparis detayini getirir. userID verilmisse sahiplik kontrolu yapar.
func (s *OrderService) GetByID(id uint64, userID *uint64) (*models.Order, error) {
	var order models.Order

	query := s.db.
		Preload("Items").
		Preload("Items.Product").
		Preload("StatusHistory", func(db *gorm.DB) *gorm.DB {
			return db.Order("order_status_history.created_at DESC")
		})

	if userID != nil {
		query = query.Where("user_id = ?", *userID)
	}

	if err := query.First(&order, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("sipariş bulunamadı")
		}
		return nil, errors.New("sipariş getirilirken bir hata oluştu")
	}

	s.backfillItemImages([]models.Order{order})
	return &order, nil
}

// backfillItemImages eski siparişlerde snapshot ProductImage boş kalmış olabilir
// (ürünün primary image'i işaretlenmemişse Create sırasında "" yazılıyordu).
// Görüntülemede boş olanları, ürünün mevcut ilk image'ı ile dolduruyoruz —
// DB'ye kalıcı yazmıyoruz; yeni siparişler zaten Create yolunda doluyor.
func (s *OrderService) backfillItemImages(orders []models.Order) {
	missing := map[uint64]struct{}{}
	for i := range orders {
		for _, it := range orders[i].Items {
			if it.ProductImage == "" && it.ProductID != nil {
				missing[*it.ProductID] = struct{}{}
			}
		}
	}
	if len(missing) == 0 {
		return
	}
	ids := make([]uint64, 0, len(missing))
	for id := range missing {
		ids = append(ids, id)
	}
	type imgRow struct {
		ProductID uint64
		ImageURL  string
	}
	var rows []imgRow
	// Her product_id için (is_primary DESC, sort_order ASC) sıralamasındaki ilk
	// image'i döndüren bir alt-sorgu kullanmak yerine, hepsini çekip Go'da seçiyoruz —
	// MySQL ANY_VALUE/JOIN'siz, basit ve indexli bir sorgu.
	if err := s.db.
		Table("product_images").
		Select("product_id, image_url").
		Where("product_id IN ?", ids).
		Order("product_id ASC, is_primary DESC, sort_order ASC, id ASC").
		Find(&rows).Error; err != nil || len(rows) == 0 {
		return
	}
	first := map[uint64]string{}
	for _, r := range rows {
		if _, ok := first[r.ProductID]; !ok {
			first[r.ProductID] = r.ImageURL
		}
	}
	for i := range orders {
		for j := range orders[i].Items {
			it := &orders[i].Items[j]
			if it.ProductImage == "" && it.ProductID != nil {
				if url, ok := first[*it.ProductID]; ok {
					it.ProductImage = url
				}
			}
		}
	}
}

// List kullanicinin siparislerini sayfalanmis olarak dondurur.
func (s *OrderService) List(userID uint64, page, perPage int) ([]models.Order, int64, error) {
	var orders []models.Order
	var total int64

	query := s.db.Model(&models.Order{}).Where("user_id = ?", userID)

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, errors.New("siparişler sayılırken bir hata oluştu")
	}

	offset := utils.GetOffset(page, perPage)

	err := query.
		Preload("Items").
		Order("created_at DESC").
		Offset(offset).
		Limit(perPage).
		Find(&orders).Error
	if err != nil {
		return nil, 0, errors.New("siparişler listelenirken bir hata oluştu")
	}

	s.backfillItemImages(orders)
	return orders, total, nil
}

// AdminList tum siparisleri sayfalanmis ve filtrelenmis olarak dondurur.
// invoiced nil değilse Bizimhesap fatura durumuna göre filtreler:
//
//	true  -> bizim_hesap_invoice_id dolu
//	false -> bizim_hesap_invoice_id boş
func (s *OrderService) AdminList(page, perPage int, status, source string, invoiced *bool) ([]models.Order, int64, error) {
	var orders []models.Order
	var total int64

	query := s.db.Model(&models.Order{})

	if status != "" {
		query = query.Where("status = ?", status)
	}
	if source != "" {
		query = query.Where("source = ?", source)
	}
	if invoiced != nil {
		if *invoiced {
			query = query.Where("bizim_hesap_invoice_id IS NOT NULL AND bizim_hesap_invoice_id <> ''")
		} else {
			query = query.Where("bizim_hesap_invoice_id IS NULL OR bizim_hesap_invoice_id = ''")
		}
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, errors.New("siparişler sayılırken bir hata oluştu")
	}

	offset := utils.GetOffset(page, perPage)

	err := query.
		Preload("User").
		Preload("Items").
		Order("created_at DESC").
		Offset(offset).
		Limit(perPage).
		Find(&orders).Error
	if err != nil {
		return nil, 0, errors.New("siparişler listelenirken bir hata oluştu")
	}

	return orders, total, nil
}

// AdminGetByID admin icin herhangi bir siparisi tum iliskileriyle getirir.
func (s *OrderService) AdminGetByID(id uint64) (*models.Order, error) {
	var order models.Order

	err := s.db.
		Preload("User").
		Preload("Items").
		Preload("Items.Product").
		Preload("StatusHistory", func(db *gorm.DB) *gorm.DB {
			return db.Order("order_status_history.created_at DESC")
		}).
		First(&order, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("sipariş bulunamadı")
		}
		return nil, errors.New("sipariş getirilirken bir hata oluştu")
	}

	return &order, nil
}

// UpdateStatus siparis durumunu gunceller ve gecmis kaydini olusturur.
// Shipped'e geçişte Bizimhesap fatura orchestrator'ı tx commit sonrası arka plan goroutine'inde
// tetiklenir; ayarlar kapalıysa veya firmId yoksa no-op davranır.
func (s *OrderService) UpdateStatus(id uint64, newStatus string, note string, changedBy string) error {
	validStatuses := map[string]bool{
		"pending":   true,
		"shipped":   true,
		"delivered": true,
		"cancelled": true,
		"refunded":  true,
	}

	if !validStatuses[newStatus] {
		return errors.New("geçersiz sipariş durumu")
	}

	// tx içinden dışarıya sinyal: commit başarılıysa shipped fatura tetikleyicisine gir.
	shouldGenerateInvoice := false

	txErr := s.db.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("sipariş bulunamadı")
			}
			return errors.New("sipariş getirilirken bir hata oluştu")
		}

		// Durum geçiş kuralları: iptal sadece pending'de, iade yalnızca
		// kargolandı/teslim edildi aşamasında.
		validTransitions := map[string][]string{
			"pending":   {"shipped", "cancelled"},
			"shipped":   {"delivered", "refunded"},
			"delivered": {"refunded"},
			"cancelled": {},
			"refunded":  {},
		}

		allowed := validTransitions[order.Status]
		isValid := false
		for _, s := range allowed {
			if s == newStatus {
				isValid = true
				break
			}
		}
		if !isValid {
			return fmt.Errorf("sipariş durumu '%s' -> '%s' geçişi geçerli değil", order.Status, newStatus)
		}

		// Pazaryeri siparişlerinin tahsilatını pazaryeri yapar; sitedekiler ödenmeden çıkmaz.
		// Aras kaydı ödeme onayıyla açıldığından o gönderinin takip numarası reddedilmez.
		if newStatus == "shipped" && order.Source == "web" && order.PaymentStatus != "paid" && order.ArasIntegrationCode == "" {
			return errors.New("ödemesi onaylanmamış sipariş kargoya verilemez")
		}

		oldStatus := order.Status

		// Durumu guncelle
		updates := map[string]interface{}{
			"status": newStatus,
		}

		now := time.Now()
		if newStatus == "shipped" {
			updates["shipped_at"] = &now
		}
		if newStatus == "delivered" {
			updates["delivered_at"] = &now
		}

		if err := tx.Model(&order).Updates(updates).Error; err != nil {
			return errors.New("sipariş durumu güncellenirken bir hata oluştu")
		}

		// Durum gecmisi kaydi
		history := models.OrderStatusHistory{
			OrderID:   id,
			OldStatus: oldStatus,
			NewStatus: newStatus,
			Note:      note,
			ChangedBy: changedBy,
		}
		if err := tx.Create(&history).Error; err != nil {
			return errors.New("durum geçmişi kaydedilirken bir hata oluştu")
		}

		if newStatus == "cancelled" {
			if err := releaseReservation(tx, order); err != nil {
				return errors.New("stok geri yüklenirken bir hata oluştu")
			}
			if order.PaymentStatus == "paid" {
				if err := queueRefund(tx, order, note); err != nil {
					return errors.New("iade kaydı oluşturulamadı")
				}
			}
		}

		if newStatus == "shipped" && order.BizimHesapInvoiceID == "" {
			shouldGenerateInvoice = true
		}

		return nil
	})

	if txErr != nil {
		return txErr
	}

	// tx dışında — fatura oluşturma çağrısı arka planda.
	if shouldGenerateInvoice && s.invoiceTrigger != nil {
		go s.invoiceTrigger(id)
	}
	return nil
}

// ApplyArasShipment Aras SetOrder başarılı olduktan sonra siparişi "shipped" durumuna taşır
// ve aras_* alanlarını set eder. UpdateStatus akışını kullandığımız için status_history,
// shipped_at ve (varsa) Bizimhesap fatura tetikleyicisi de doğal olarak çalışır.
func (s *OrderService) ApplyArasShipment(orderID uint64, integrationCode, trackingNo, cargoCompany string, parcelCount int) error {
	if integrationCode == "" {
		return errors.New("integration code boş olamaz")
	}
	updates := map[string]interface{}{
		"aras_integration_code": integrationCode,
		"cargo_company":         cargoCompany,
	}
	if parcelCount > 0 {
		updates["aras_parcel_count"] = parcelCount
	}
	if trackingNo != "" {
		return s.recordArasTracking(orderID, integrationCode, trackingNo, updates)
	}
	if err := s.db.Model(&models.Order{}).Where("id = ?", orderID).Updates(updates).Error; err != nil {
		return errors.New("aras kargo bilgileri kaydedilemedi")
	}
	// status pending iken çağrıldı; shipped'e geçmek için UpdateStatus kullan.
	var current models.Order
	if err := s.db.Select("status").First(&current, orderID).Error; err != nil {
		return err
	}
	if current.Status != "shipped" && current.Status != "delivered" {
		note := fmt.Sprintf("Aras Kargo'ya verildi — takip: %s", trackingNo)
		if trackingNo == "" {
			note = "Aras Kargo'ya verildi (takip no bekleniyor)"
		}
		if err := s.UpdateStatus(orderID, "shipped", note, "system:aras"); err != nil {
			return err
		}
	}
	return nil
}

// Serialize the first tracking number with its notification so a retry or
// simultaneous manual refresh cannot enqueue a second customer message.
func (s *OrderService) recordArasTracking(id uint64, integrationCode, tracking string, updates map[string]interface{}) error {
	var triggerInvoice bool
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, id).Error; err != nil {
			return err
		}
		if order.Status != "pending" && order.Status != "shipped" {
			return nil
		}
		if order.ArasCancelSucceeded != nil && *order.ArasCancelSucceeded {
			return nil
		}
		if order.ArasIntegrationCode != "" && order.ArasIntegrationCode != integrationCode {
			return errors.New("Aras entegrasyon kodu değişmiş")
		}
		if order.TrackingNumber == tracking {
			return nil
		}
		if order.TrackingNumber != "" {
			return errors.New("Aras takip numarası kayıtla uyuşmuyor")
		}
		updates["tracking_number"] = tracking
		if err := tx.Model(&order).Updates(updates).Error; err != nil {
			return err
		}
		if order.Status == "pending" {
			triggerInvoice = order.BizimHesapInvoiceID == ""
			return NewOrderService(tx).UpdateStatus(id, "shipped", fmt.Sprintf("Aras Kargo takip numarası oluştu: %s", tracking), "system:aras")
		}
		return models.QueueNotification(tx, fmt.Sprintf("order:%d:tracking_available", id), "tracking_available", id, 0)
	})
	if err == nil && triggerInvoice && s.invoiceTrigger != nil {
		go s.invoiceTrigger(id)
	}
	return err
}

// ApplyArasStatus Aras tracking sorgusunun döndürdüğü 1..7 durum kodunu siparişe yazar.
// 6 (Teslim Edildi) durumunda sipariş "delivered"'a geçer.
func (s *OrderService) ApplyArasStatus(orderID uint64, code int, text string) error {
	now := time.Now()
	updates := map[string]interface{}{
		"aras_status_code":       code,
		"aras_status_text":       text,
		"aras_status_checked_at": &now,
	}
	if err := s.db.Model(&models.Order{}).Where("id = ?", orderID).Updates(updates).Error; err != nil {
		return errors.New("aras durumu kaydedilemedi")
	}
	if code == 6 {
		var current models.Order
		if err := s.db.Select("status").First(&current, orderID).Error; err == nil && current.Status == "shipped" {
			_ = s.UpdateStatus(orderID, "delivered", "Aras Kargo: Teslim Edildi", "system:aras")
		}
	}
	return nil
}

// MarkCancelAttempt Aras CancelDispatch sonucunu siparişe yazar.
// 999 (irsaliye kesildi) → succeeded=false; 0 → succeeded=true.
func (s *OrderService) MarkCancelAttempt(orderID uint64, succeeded bool) error {
	now := time.Now()
	flag := succeeded
	updates := map[string]interface{}{
		"aras_cancel_attempted_at": &now,
		"aras_cancel_succeeded":    &flag,
	}
	if err := s.db.Model(&models.Order{}).Where("id = ?", orderID).Updates(updates).Error; err != nil {
		return errors.New("aras iptal denemesi kaydedilemedi")
	}
	return nil
}

// CancelByCustomer pending durumdaki siparişi iptal eder + stok geri yükler.
// CancellationService tarafından otomatik onaylı pending iptaller için çağrılır.
func (s *OrderService) CancelByCustomer(orderID uint64, note string) error {
	return s.cancelPending(orderID, note, "customer")
}

func (s *OrderService) cancelPending(orderID uint64, note, actor string) error {
	return s.cancelUnshipped(orderID, []string{"pending"}, note, actor)
}

// cancelUnshipped mal depodan çıkmadan biten siparişi iptal eder ve stoğu geri verir.
// Aras'ın iptalini kabul ettiği "shipped" siparişler de buraya düşer.
func (s *OrderService) cancelUnshipped(orderID uint64, from []string, note, actor string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, orderID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("sipariş bulunamadı")
			}
			return err
		}
		if !slices.Contains(from, order.Status) {
			return errors.New("sadece beklemedeki siparişler iptal edilebilir")
		}
		if err := releaseReservation(tx, order); err != nil {
			return err
		}
		oldStatus := order.Status
		if err := tx.Model(&order).Update("status", "cancelled").Error; err != nil {
			return err
		}
		return tx.Create(&models.OrderStatusHistory{
			OrderID:   order.ID,
			OldStatus: oldStatus,
			NewStatus: "cancelled",
			Note:      note,
			ChangedBy: actor,
		}).Error
	})
}

// queueRefund parası alınmış ama iptal edilmiş siparişi yönetimin iade kuyruğuna koyar.
// İadesi süren bir talep varsa ikincisini açmaz; aynı para iki kez iade edilmemeli.
func queueRefund(tx *gorm.DB, order models.Order, note string) error {
	var open []models.OrderCancellation
	if err := tx.Where("order_id = ? AND status <> 'rejected' AND refund_status <> 'completed'", order.ID).
		Order("id DESC").Limit(1).Find(&open).Error; err != nil {
		return err
	}
	if len(open) > 0 {
		if open[0].RefundAmount != nil {
			return nil
		}
		return tx.Model(&open[0]).Update("refund_amount", order.Total).Error
	}
	now := time.Now()
	return tx.Create(&models.OrderCancellation{
		OrderID: order.ID, Type: "cancel", Status: "completed", Reason: "other", Note: note,
		RefundAmount: &order.Total, RefundStatus: "pending", DecidedAt: &now,
	}).Error
}

// Terk edilen kart ödemelerinin iptal penceresi. Üst sınır, bu iş ilk kez çalıştığında
// aylar önceki siparişleri iptal edip müşterilere bildirim göndermesini önler.
const (
	abandonedAfter  = 2 * time.Hour
	abandonedWithin = 48 * time.Hour
)

// ExpireAbandonedCardOrders 3D ekranında bırakılan siparişlerin ayırdığı stoğu serbest bırakır.
// Ödeme sonradan gelirse PayTR bildirimi siparişi iade kuyruğuna koyar.
func (s *OrderService) ExpireAbandonedCardOrders(now time.Time) (int, error) {
	var ids []uint64
	if err := unpaidCardOrders(s.db).
		Where("created_at BETWEEN ? AND ?", now.Add(-abandonedWithin), now.Add(-abandonedAfter)).
		Order("id ASC").Pluck("id", &ids).Error; err != nil {
		return 0, err
	}
	done := 0
	for _, id := range ids {
		expired, err := s.AbandonCardOrder(id, "Kart ödemesi tamamlanmadı", "system:timeout")
		if err != nil {
			return done, err
		}
		if expired {
			done++
		}
	}
	return done, nil
}

func unpaidCardOrders(db *gorm.DB) *gorm.DB {
	return db.Model(&models.Order{}).
		Where("source = 'web' AND status = 'pending' AND payment_method = 'credit_card' AND payment_status = 'pending'").
		Where("payment_id IS NULL OR payment_id = ''")
}

// AbandonCardOrder ödemesi alınmamış kart siparişini iptal eder, ürünleri sepete geri koyar.
// Ödeme bu arada tamamlandıysa hiçbir şey yapmaz ve false döner.
func (s *OrderService) AbandonCardOrder(id uint64, note, actor string) (bool, error) {
	abandoned := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		err := unpaidCardOrders(tx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := NewOrderService(tx).cancelPending(id, note, actor); err != nil {
			return err
		}
		abandoned = true
		return restoreCart(tx, order)
	})
	return abandoned && err == nil, err
}

// closeAsReturned iade kargosu açılan siparişi "refunded" yapar. İade kaydı olmadan
// bekleyen (irsaliyesi kesilmiş) sipariş de buraya düşer.
func (s *OrderService) closeAsReturned(orderID uint64, note, changedBy string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, orderID).Error; err != nil {
			return errors.New("sipariş bulunamadı")
		}
		if order.Status == "refunded" || order.Status == "cancelled" {
			return nil
		}
		oldStatus := order.Status
		if err := tx.Model(&order).Update("status", "refunded").Error; err != nil {
			return err
		}
		return tx.Create(&models.OrderStatusHistory{OrderID: order.ID, OldStatus: oldStatus, NewStatus: "refunded", Note: note, ChangedBy: changedBy}).Error
	})
}

// collectedRevenue ciroya yalnızca tahsil edilmiş siparişleri alır.
const collectedRevenue = "status NOT IN ('cancelled', 'refunded') AND (payment_status = 'paid' OR source <> 'web')"

// GetDashboardStats dashboard istatistiklerini dondurur.
func (s *OrderService) GetDashboardStats() (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	// Bugunun geliri
	var todayRevenue float64
	today := time.Now().Format("2006-01-02")
	s.db.Model(&models.Order{}).
		Where("DATE(created_at) = ? AND "+collectedRevenue, today).
		Select("COALESCE(SUM(total), 0)").
		Scan(&todayRevenue)
	stats["today_revenue"] = todayRevenue

	// Toplam siparis sayisi
	var totalOrders int64
	s.db.Model(&models.Order{}).Count(&totalOrders)
	stats["total_orders"] = totalOrders

	// Toplam urun sayisi
	var totalProducts int64
	s.db.Model(&models.Product{}).Where("is_active = ?", true).Count(&totalProducts)
	stats["total_products"] = totalProducts

	// Toplam musteri sayisi
	var totalCustomers int64
	s.db.Model(&models.User{}).Count(&totalCustomers)
	stats["total_customers"] = totalCustomers

	// Bekleyen siparis sayisi
	var pendingOrders int64
	s.db.Model(&models.Order{}).Where("status = ?", "pending").Count(&pendingOrders)
	stats["pending_orders"] = pendingOrders

	// Bu ayin geliri
	monthStart := time.Now().Format("2006-01") + "-01"
	var monthRevenue float64
	s.db.Model(&models.Order{}).
		Where("created_at >= ? AND "+collectedRevenue, monthStart).
		Select("COALESCE(SUM(total), 0)").
		Scan(&monthRevenue)
	stats["month_revenue"] = monthRevenue

	return stats, nil
}

// GetSalesChart son 30 gunluk gunluk gelir verilerini dondurur.
func (s *OrderService) GetSalesChart() ([]map[string]interface{}, error) {
	type DailySale struct {
		Date    string  `json:"date"`
		Revenue float64 `json:"revenue"`
		Count   int64   `json:"count"`
	}

	var results []DailySale
	thirtyDaysAgo := time.Now().AddDate(0, 0, -30).Format("2006-01-02")

	err := s.db.Model(&models.Order{}).
		Where("created_at >= ? AND "+collectedRevenue, thirtyDaysAgo).
		Select("DATE(created_at) as date, COALESCE(SUM(total), 0) as revenue, COUNT(*) as count").
		Group("DATE(created_at)").
		Order("date ASC").
		Scan(&results).Error
	if err != nil {
		return nil, errors.New("satış verileri getirilirken bir hata oluştu")
	}

	// Sonuclari map olarak dondur
	chart := make([]map[string]interface{}, len(results))
	for i, r := range results {
		chart[i] = map[string]interface{}{
			"date":    r.Date,
			"revenue": r.Revenue,
			"count":   r.Count,
		}
	}

	return chart, nil
}
