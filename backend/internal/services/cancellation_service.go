package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/istanbulvitamin/backend/internal/integrations/aras"
	"github.com/istanbulvitamin/backend/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CancellationService müşteri-tetiklenen iptal/iade taleplerinin orchestrator'ı.
//
// Akış:
//   - pending sipariş + type=cancel → otomatik onay (Aras çağrısı yok), refund tetikle, stok iade.
//   - shipped sipariş + type=cancel → "requested" durumda admin kuyruğuna gir; onayda Aras CancelDispatch dene.
//   - delivered sipariş + type=return → "requested" durumda admin kuyruğuna gir; onayda iade kargosu oluştur.
type CancellationService struct {
	db       *gorm.DB
	orderSvc *OrderService
	arasSvc  cargoService
	payment  *PaymentService
}

// cargoService aras.Service'in bu akışta kullanılan kısmıdır.
type cargoService interface {
	CancelShipment(ctx context.Context, orderID uint64) error
	CreateReturnShipment(ctx context.Context, cancellationID uint64) error
}

// NewCancellationService yeni bir cancellation orchestrator'ı oluşturur.
func NewCancellationService(db *gorm.DB, orderSvc *OrderService, arasSvc cargoService, payment *PaymentService) *CancellationService {
	return &CancellationService{db: db, orderSvc: orderSvc, arasSvc: arasSvc, payment: payment}
}

// validReasons müşteri formundan kabul edilen neden kodları.
var validReasons = map[string]bool{
	"wrong_item":       true,
	"damaged":          true,
	"no_longer_needed": true,
	"size_color":       true,
	"late_delivery":    true,
	"other":            true,
}

// RequestByCustomer müşterinin yeni iptal/iade talebi açar.
//
// Otomatik onay: pending + cancel (Aras'a gidilmedi → güvenli geri al).
// Admin onayı şart: shipped/delivered için her şey.
func (s *CancellationService) RequestByCustomer(userID, orderID uint64, ctype, reason, note string) (*models.OrderCancellation, error) {
	if ctype != "cancel" && ctype != "return" {
		return nil, errors.New("geçersiz talep tipi")
	}
	if !validReasons[reason] {
		return nil, errors.New("geçersiz iptal/iade nedeni")
	}

	var order models.Order
	var cancellation *models.OrderCancellation
	// Sipariş satırı kilitlenir; aynı anda gelen istekler ikinci bir talep açamaz.
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, orderID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("sipariş bulunamadı")
			}
			return errors.New("sipariş bilgisi alınamadı")
		}
		if order.UserID == nil || *order.UserID != userID {
			return errors.New("bu sipariş size ait değil")
		}

		// Mevcut açık talep var mı?
		var openCount int64
		if err := tx.Model(&models.OrderCancellation{}).
			Where("order_id = ? AND status IN ?", orderID, []string{"requested", "approved"}).
			Count(&openCount).Error; err != nil {
			return errors.New("sipariş bilgisi alınamadı")
		}
		if openCount > 0 {
			return errors.New("bu sipariş için açık bir iptal/iade talebi zaten var")
		}

		// İş kuralları:
		// - cancel sadece pending veya shipped iken anlamlı
		// - return sadece delivered iken anlamlı
		switch order.Status {
		case "pending":
			if ctype != "cancel" {
				return errors.New("bekleyen sipariş için sadece iptal talebi açılabilir")
			}
		case "shipped":
			if ctype != "cancel" {
				return errors.New("kargolanmış sipariş için iptal talebi açılabilir; teslim sonrası iade için 'iade' kullanın")
			}
		case "delivered":
			if ctype != "return" {
				return errors.New("teslim edilmiş sipariş için iade talebi açılabilir")
			}
		default:
			return errors.New("bu siparişin mevcut durumu için iptal/iade açılamaz")
		}

		cancellation = &models.OrderCancellation{
			OrderID:           orderID,
			Type:              ctype,
			Status:            "requested",
			RefundStatus:      "pending",
			Reason:            reason,
			Note:              strings.TrimSpace(note),
			RequestedByUserID: &userID,
		}
		if order.PaymentStatus == "paid" {
			cancellation.RefundAmount = &order.Total
		}
		if err := tx.Create(cancellation).Error; err != nil {
			return errors.New("talep kaydedilemedi")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Pending + cancel → otomatik onay yolu (Aras yok, refund tetikle, stok iade et).
	if order.Status == "pending" && ctype == "cancel" && order.ArasIntegrationCode == "" {
		if err := s.autoApprovePendingCancel(cancellation, &order); err != nil {
			// hata: talep "requested" kalır, admin manuel kapatabilir
			return cancellation, fmt.Errorf("otomatik iptal akışı başarısız (talep oluşturuldu): %w", err)
		}
	}

	return cancellation, nil
}

// autoApprovePendingCancel pending bir sipariş için tam akışı çalıştırır.
func (s *CancellationService) autoApprovePendingCancel(cancellation *models.OrderCancellation, order *models.Order) error {
	if err := s.orderSvc.CancelByCustomer(order.ID, "Müşteri talebi: "+cancellation.Reason); err != nil {
		return err
	}
	if err := s.db.Model(cancellation).Updates(map[string]interface{}{"status": "completed", "decided_at": time.Now()}).Error; err != nil {
		return err
	}
	// Kart iadesi başarısız olsa da sipariş iptal edilmiştir; talep iade kuyruğunda kalır.
	if hasCardPayment(order) {
		if err := s.refundCard(cancellation, order); err != nil {
			log.Printf("[iptal] kart iadesi başarısız: talep=%d err=%v", cancellation.ID, err)
		}
	}
	return nil
}

func hasCardPayment(order *models.Order) bool { return strings.TrimSpace(order.PaymentID) != "" }

// refundCard PayTR iadesini tek çağrıyla sınırlar: önce kaydı "processing" yapar,
// bunu başaramayan ikinci istek PayTR'ye hiç gitmez.
func (s *CancellationService) refundCard(cancellation *models.OrderCancellation, order *models.Order) error {
	if cancellation.RefundAmount == nil || *cancellation.RefundAmount <= 0 {
		return nil
	}
	claim := s.db.Model(&models.OrderCancellation{}).
		Where("id = ? AND refund_status IN ?", cancellation.ID, []string{"pending", "failed"}).
		UpdateColumn("refund_status", "processing")
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected == 0 {
		return errors.New("bu iade tamamlanmış ya da işleniyor; PayTR panelinden kontrol edin")
	}
	res, err := s.payment.RefundPayment(order.ID, *cancellation.RefundAmount, fmt.Sprintf("CANCEL-%d", cancellation.ID))
	if err != nil {
		if dbErr := s.db.Model(cancellation).Update("refund_status", "failed").Error; dbErr != nil {
			return errors.Join(err, dbErr)
		}
		return err
	}
	return s.db.Model(cancellation).Updates(map[string]interface{}{"refund_status": "completed", "paytr_refund_id": res.ReferenceNo}).Error
}

// CompleteRefund kuyrukta bekleyen iadeyi bitirir: kart ödemesini PayTR'den iade eder,
// havalede ise yöneticinin parayı gönderdiğini kaydeder.
func (s *CancellationService) CompleteRefund(adminID, cancellationID uint64) error {
	var cancellation models.OrderCancellation
	if err := s.db.Preload("Order").First(&cancellation, cancellationID).Error; err != nil {
		return errors.New("talep bulunamadı")
	}
	order := cancellation.Order
	if order == nil || cancellation.Status != "completed" || order.PaymentStatus != "paid" {
		return errors.New("bu talep için bekleyen iade yok")
	}
	if hasCardPayment(order) {
		return s.refundCard(&cancellation, order)
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&cancellation).Where("refund_status IN ?", []string{"pending", "failed"}).
			Updates(map[string]interface{}{"refund_status": "completed", "paytr_refund_id": fmt.Sprintf("HAVALE-%d", cancellation.ID)})
		if res.Error != nil {
			return errors.New("iade kaydedilemedi")
		}
		if res.RowsAffected == 0 {
			return errors.New("bu iade zaten tamamlanmış")
		}
		return tx.Create(&models.OrderStatusHistory{OrderID: order.ID, OldStatus: order.Status, NewStatus: order.Status,
			Note: "Havale iadesi yönetici tarafından gönderildi", ChangedBy: fmt.Sprintf("admin:%d", adminID)}).Error
	})
}

// approvalStaleAfter "approved" durumunda yarım kalmış talebin yeniden denenebileceği süredir;
// Aras çağrılarının zaman aşımından uzundur.
const approvalStaleAfter = 5 * time.Minute

// ApproveByAdmin admin onayı ile akışı tamamlar.
//   - cancel, kargo iptal edilebildi → sipariş iptal, stok geri, refund.
//   - cancel, irsaliye kesilmiş (999) → iade kargosu, sipariş refunded, refund.
//   - return + delivered            → iade kargosu, sipariş refunded, refund.
//
// Aras hata verirse talep "requested" durumuna döner ve yeniden onaylanabilir.
func (s *CancellationService) ApproveByAdmin(adminID, cancellationID uint64) error {
	var cancellation models.OrderCancellation
	if err := s.db.Preload("Order").First(&cancellation, cancellationID).Error; err != nil {
		return errors.New("talep bulunamadı")
	}
	if cancellation.Order == nil {
		return errors.New("sipariş bağlantısı bozuk")
	}
	order := cancellation.Order
	registered := order.Status == "pending" && order.ArasIntegrationCode != ""
	isCancel := cancellation.Type == "cancel" && (order.Status == "shipped" || order.Status == "pending")
	isReturn := cancellation.Type == "return" && order.Status == "delivered"
	// Önceki denemede sipariş kapanmış, yalnızca talep kaydı yarım kalmış olabilir.
	closed := order.Status == "cancelled" || order.Status == "refunded"
	if !isCancel && !isReturn && !closed {
		return errors.New("talep tipi/sipariş durumu uyumsuz")
	}

	now := time.Now()
	claim := s.db.Model(&cancellation).
		Where("(status = 'requested' OR (status = 'approved' AND updated_at < ?))", now.Add(-approvalStaleAfter)).
		Updates(map[string]interface{}{"status": "approved", "decided_by_admin_id": &adminID, "decided_at": &now})
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected == 0 {
		return errors.New("sadece bekleyen talepler onaylanabilir")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if !closed {
		if err := s.closeOrder(ctx, &cancellation, order, registered, isReturn, fmt.Sprintf("admin:%d", adminID)); err != nil {
			if dbErr := s.db.Model(&cancellation).Update("status", "requested").Error; dbErr != nil {
				return errors.Join(err, dbErr)
			}
			return err
		}
	}
	if err := s.db.Model(&cancellation).Update("status", "completed").Error; err != nil {
		return err
	}
	if hasCardPayment(order) {
		if err := s.refundCard(&cancellation, order); err != nil {
			return fmt.Errorf("sipariş kapatıldı ancak kart iadesi başarısız, listeden yeniden deneyin: %w", err)
		}
	}
	return nil
}

// closeOrder kargo tarafını kapatır ve sipariş durumunu buna göre değiştirir.
func (s *CancellationService) closeOrder(ctx context.Context, cancellation *models.OrderCancellation, order *models.Order, registered, isReturn bool, actor string) error {
	needsReturn := isReturn
	alreadyCancelled := order.ArasCancelSucceeded != nil && *order.ArasCancelSucceeded
	if !isReturn && (order.Status == "shipped" || registered) && !alreadyCancelled {
		if err := s.arasSvc.CancelShipment(ctx, order.ID); errors.Is(err, aras.ErrCannotCancel) {
			needsReturn = true // irsaliye kesilmiş, mal yolda
		} else if err != nil {
			return fmt.Errorf("aras iptal hatası, talep beklemede: %w", err)
		}
	}
	if !needsReturn {
		return s.orderSvc.cancelUnshipped(order.ID, []string{"pending", "shipped"}, "İptal: "+cancellation.Reason, actor)
	}
	if err := s.arasSvc.CreateReturnShipment(ctx, cancellation.ID); err != nil {
		return fmt.Errorf("aras iade kargosu oluşturulamadı, talep beklemede: %w", err)
	}
	return s.orderSvc.closeAsReturned(order.ID, "İade: "+cancellation.Reason, actor)
}

// RejectByAdmin admin talebi reddeder.
func (s *CancellationService) RejectByAdmin(adminID, cancellationID uint64, reason string) error {
	var cancellation models.OrderCancellation
	if err := s.db.First(&cancellation, cancellationID).Error; err != nil {
		return errors.New("talep bulunamadı")
	}
	if cancellation.Status != "requested" {
		return errors.New("sadece bekleyen talepler reddedilebilir")
	}
	now := time.Now()
	return s.db.Model(&cancellation).Updates(map[string]interface{}{
		"status":              "rejected",
		"decided_by_admin_id": &adminID,
		"decided_at":          &now,
		"note":                strings.TrimSpace(cancellation.Note + "\n\nRed nedeni: " + reason),
	}).Error
}

// ListByCustomer müşterinin tüm iptal/iade taleplerini döner.
func (s *CancellationService) ListByCustomer(userID uint64) ([]models.OrderCancellation, error) {
	var rows []models.OrderCancellation
	err := s.db.
		Preload("Order", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, order_number, status, total, created_at")
		}).
		Where("requested_by_user_id = ?", userID).
		Order("created_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, errors.New("talepler getirilemedi")
	}
	return rows, nil
}

// ListPending admin kuyruğu — açık talepleri ve iadesi bekleyenleri döndürür.
// statusFilter "all" ise tümü; aksi halde tek status.
func (s *CancellationService) ListPending(statusFilter string, page, perPage int) ([]models.OrderCancellation, int64, error) {
	if perPage <= 0 || perPage > 100 {
		perPage = 20
	}
	if page <= 0 {
		page = 1
	}
	q := s.db.Model(&models.OrderCancellation{})
	if statusFilter != "" && statusFilter != "all" {
		q = q.Where("status = ?", statusFilter)
	} else {
		// Tamamlanmış görünse de parası geri gönderilmemiş talepler kuyrukta kalır.
		q = q.Where(`(status IN ('requested', 'approved') OR (status = 'completed' AND refund_status <> 'completed'
			AND order_id IN (SELECT id FROM orders WHERE payment_status = 'paid')))`)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, errors.New("talepler sayılamadı")
	}
	var rows []models.OrderCancellation
	err := q.
		Preload("Order", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, order_number, user_id, status, total, payment_status, payment_method, shipping_first_name, shipping_last_name, created_at")
		}).
		Order("created_at DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&rows).Error
	if err != nil {
		return nil, 0, errors.New("talepler getirilemedi")
	}
	return rows, total, nil
}
