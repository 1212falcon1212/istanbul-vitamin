package handlers

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/istanbulvitamin/backend/internal/database"
	"github.com/istanbulvitamin/backend/internal/models"
	"github.com/istanbulvitamin/backend/internal/services"
	"github.com/istanbulvitamin/backend/internal/utils"
	"gorm.io/gorm"
)

type ProductHandler struct {
	service *services.ProductService
}

func NewProductHandler() *ProductHandler {
	return &ProductHandler{
		service: services.NewProductService(database.DB),
	}
}

// ---------- Request structs ----------

type createProductRequest struct {
	Name              string                    `json:"name"`
	SKU               string                    `json:"sku"`
	Barcode           string                    `json:"barcode"`
	BrandID           *uint64                   `json:"brand_id"`
	ShortDescription  string                    `json:"short_description"`
	Description       string                    `json:"description"`
	Price             float64                   `json:"price"`
	ComparePrice      *float64                  `json:"compare_price"`
	CostPrice         *float64                  `json:"cost_price"`
	Stock             int                       `json:"stock"`
	LowStockThreshold int                       `json:"low_stock_threshold"`
	Weight            *float64                  `json:"weight"`
	IsActive          *bool                     `json:"is_active"`
	IsFeatured        bool                      `json:"is_featured"`
	IsCampaign        bool                      `json:"is_campaign"`
	TaxRate           *float64                  `json:"tax_rate"`
	MetaTitle         string                    `json:"meta_title"`
	MetaDescription   string                    `json:"meta_description"`
	CategoryIDs       []uint64                  `json:"category_ids"`
	PrimaryCategoryID *uint64                   `json:"primary_category_id"`
	Tags              []string                  `json:"tags"`
	Images            []createProductImageInput `json:"images"`
	Variants          []createProductVariant    `json:"variants"`
}

type createProductImageInput struct {
	ImageURL  string `json:"image_url"`
	AltText   string `json:"alt_text"`
	SortOrder int    `json:"sort_order"`
	IsPrimary bool   `json:"is_primary"`
}

type createProductVariant struct {
	Name         string   `json:"name"`
	SKU          string   `json:"sku"`
	Barcode      string   `json:"barcode"`
	Price        float64  `json:"price"`
	ComparePrice *float64 `json:"compare_price"`
	Stock        int      `json:"stock"`
	IsActive     bool     `json:"is_active"`
	SortOrder    int      `json:"sort_order"`
}

type updateStockRequest struct {
	Stock int `json:"stock"`
}

// ---------- Public endpoints ----------

// List halka acik urun listesi dondurur.
func (h *ProductHandler) List(c *fiber.Ctx) error {
	page, perPage := utils.GetPagination(c)
	params := services.ProductListParams{
		Page:    page,
		PerPage: perPage,
		SortBy:  c.Query("sort"),
		Search:  strings.TrimSpace(c.Query("search")),
	}

	isActive := true
	params.IsActive = &isActive

	for key, target := range map[string]**uint64{"category_id": &params.CategoryID, "brand_id": &params.BrandID, "campaign_id": &params.CampaignID} {
		if raw := c.Query(key); raw != "" {
			id, err := strconv.ParseUint(raw, 10, 64)
			if err != nil || id == 0 {
				return utils.BadRequest(c, "Geçersiz "+key)
			}
			*target = &id
		}
	}
	if raw := c.Query("brand_ids"); raw != "" {
		for _, value := range strings.Split(raw, ",") {
			id, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
			if err != nil || id == 0 || len(params.BrandIDs) >= 100 {
				return utils.BadRequest(c, "Geçersiz marka listesi")
			}
			params.BrandIDs = append(params.BrandIDs, id)
		}
	}
	for key, target := range map[string]**float64{"min_price": &params.MinPrice, "max_price": &params.MaxPrice} {
		if raw := c.Query(key); raw != "" {
			value, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
				return utils.BadRequest(c, "Geçersiz fiyat")
			}
			*target = &value
		}
	}
	if params.MinPrice != nil && params.MaxPrice != nil && *params.MinPrice > *params.MaxPrice {
		return utils.BadRequest(c, "Minimum fiyat maksimum fiyatı aşamaz")
	}
	if raw := c.Query("in_stock"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return utils.BadRequest(c, "Geçersiz stok filtresi")
		}
		params.InStock = value
	}
	if v := strings.TrimSpace(c.Query("concern")); v != "" {
		params.ConcernKeywords = ConcernKeywords(v)
	}

	if raw := c.Query("ids"); raw != "" {
		for _, v := range strings.Split(raw, ",") {
			id, e := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
			if e != nil || id == 0 || len(params.IDs) >= 30 {
				return utils.BadRequest(c, "Geçersiz ürün ID listesi")
			}
			params.IDs = append(params.IDs, id)
		}
	}
	products, total, err := h.service.List(params)
	if err != nil {
		return utils.InternalError(c)
	}

	attachProductReviews(products)
	pagination := &utils.Pagination{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	}
	pagination.Calculate()

	return utils.PaginatedSuccessResponse(c, fiber.Map{
		"products": products,
	}, pagination)
}

// Featured one cikan urunleri dondurur.
func (h *ProductHandler) Featured(c *fiber.Ctx) error {
	limit := 8
	if v := c.Query("limit"); v != "" {
		if l, err := strconv.Atoi(v); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	products, err := h.service.Featured(limit)
	if err != nil {
		return utils.InternalError(c)
	}

	attachProductReviews(products)
	return utils.SuccessResponse(c, fiber.Map{
		"products": products,
	})
}

func (h *ProductHandler) LookupBarcode(c *fiber.Ctx) error {
	code := strings.TrimSpace(c.Query("code"))
	if code == "" || len(code) > 50 {
		return utils.BadRequest(c, "Geçersiz ürün barkodu")
	}
	slugs, err := h.service.ActiveSlugsByBarcode(code)
	if err != nil {
		return utils.InternalError(c)
	}
	switch len(slugs) {
	case 0:
		return utils.NotFound(c, "Ürün")
	case 1:
		return utils.SuccessResponse(c, fiber.Map{"slug": slugs[0]})
	default:
		return utils.ErrorResponse(c, fiber.StatusConflict, "Bu barkod birden fazla ürüne kayıtlı.")
	}
}

// Sitemap arama motorları için bütün aktif ürün adreslerini hafif biçimde döner.
func (h *ProductHandler) Sitemap(c *fiber.Ctx) error {
	const perPage = 5000
	page := max(1, c.QueryInt("page", 1))
	rows, total, err := h.service.SitemapEntries(page, perPage)
	if err != nil {
		return utils.InternalError(c)
	}
	pagination := &utils.Pagination{Page: page, PerPage: perPage, Total: total}
	pagination.Calculate()
	return utils.PaginatedSuccessResponse(c, rows, pagination)
}

// GetBySlug slug ile urun detayi dondurur.
func (h *ProductHandler) GetBySlug(c *fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return utils.BadRequest(c, "Ürün slug'ı zorunludur")
	}

	product, err := h.service.GetBySlug(slug)
	if err != nil {
		return utils.NotFound(c, "Ürün")
	}

	return utils.SuccessResponse(c, fiber.Map{
		"product": product,
	})
}

// ---------- Admin endpoints ----------

type adminProductFields models.Product

type adminProduct struct {
	*adminProductFields
	CostPrice *float64 `json:"cost_price,omitempty"`
}

func productForAdmin(p *models.Product) adminProduct {
	return adminProduct{(*adminProductFields)(p), p.CostPrice}
}

// AdminGetByID admin düzenleme sayfası için numeric ID ile ürün detayı döner
// (inaktif ürünler dahil, tüm ilişkiler preload).
func (h *ProductHandler) AdminGetByID(c *fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil {
		return utils.BadRequest(c, "Geçersiz ürün ID'si")
	}

	product, err := h.service.GetByID(id)
	if err != nil {
		return utils.NotFound(c, "Ürün")
	}

	return utils.SuccessResponse(c, fiber.Map{
		"product": productForAdmin(product),
	})
}

// AdminList admin icin urun listesi dondurur (inaktif urunler dahil).
func (h *ProductHandler) AdminList(c *fiber.Ctx) error {
	page, perPage := utils.GetPagination(c)
	params := services.ProductListParams{
		Page:    page,
		PerPage: perPage,
		SortBy:  c.Query("sort"),
		Search:  strings.TrimSpace(c.Query("search")),
	}

	// Admin is_active filtresini opsiyonel kullanir
	if v := c.Query("is_active"); v != "" {
		isActive := v == "true" || v == "1"
		params.IsActive = &isActive
	}

	if v := c.Query("category_id"); v != "" {
		if id, err := strconv.ParseUint(v, 10, 64); err == nil {
			params.CategoryID = &id
		}
	}
	if v := c.Query("brand_id"); v != "" {
		if id, err := strconv.ParseUint(v, 10, 64); err == nil {
			params.BrandID = &id
		}
	}
	if v := c.Query("min_price"); v != "" {
		if p, err := strconv.ParseFloat(v, 64); err == nil {
			params.MinPrice = &p
		}
	}
	if v := c.Query("max_price"); v != "" {
		if p, err := strconv.ParseFloat(v, 64); err == nil {
			params.MaxPrice = &p
		}
	}

	products, total, err := h.service.AdminList(params)
	if err != nil {
		return utils.InternalError(c)
	}

	pagination := &utils.Pagination{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	}
	pagination.Calculate()

	items := make([]adminProduct, len(products))
	for i := range products {
		items[i] = productForAdmin(&products[i])
	}
	return utils.PaginatedSuccessResponse(c, fiber.Map{
		"products": items,
	}, pagination)
}

// Create yeni urun olusturur.
func (h *ProductHandler) Create(c *fiber.Ctx) error {
	var req createProductRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.BadRequest(c, "Geçersiz istek formatı")
	}

	req.Name = strings.TrimSpace(req.Name)
	req.SKU = strings.TrimSpace(req.SKU)

	if req.Name == "" {
		return utils.BadRequest(c, "Ürün adı zorunludur")
	}
	if req.SKU == "" {
		return utils.BadRequest(c, "SKU zorunludur")
	}
	if req.Price <= 0 {
		return utils.BadRequest(c, "Fiyat sıfırdan büyük olmalıdır")
	}

	taxRate := 20.0
	if req.TaxRate != nil {
		taxRate = *req.TaxRate
	}
	if taxRate < 0 || taxRate > 100 {
		return utils.BadRequest(c, "KDV oranı 0 ile 100 arasında olmalıdır")
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	product := &models.Product{
		Name:              req.Name,
		SKU:               req.SKU,
		Barcode:           strings.TrimSpace(req.Barcode),
		BrandID:           req.BrandID,
		ShortDescription:  strings.TrimSpace(req.ShortDescription),
		Description:       req.Description,
		Price:             req.Price,
		ComparePrice:      req.ComparePrice,
		CostPrice:         req.CostPrice,
		Stock:             req.Stock,
		LowStockThreshold: req.LowStockThreshold,
		Weight:            req.Weight,
		IsActive:          isActive,
		IsFeatured:        req.IsFeatured,
		IsCampaign:        req.IsCampaign,
		TaxRate:           taxRate,
		MetaTitle:         strings.TrimSpace(req.MetaTitle),
		MetaDescription:   strings.TrimSpace(req.MetaDescription),
	}

	if err := h.service.Create(product, req.CategoryIDs, req.PrimaryCategoryID, req.Tags); err != nil {
		return utils.BadRequest(c, err.Error())
	}

	// Gorselleri ekle
	if len(req.Images) > 0 {
		var images []models.ProductImage
		for _, img := range req.Images {
			images = append(images, models.ProductImage{
				ProductID: product.ID,
				ImageURL:  strings.TrimSpace(img.ImageURL),
				AltText:   strings.TrimSpace(img.AltText),
				SortOrder: img.SortOrder,
				IsPrimary: img.IsPrimary,
			})
		}
		if err := h.service.UpdateImages(product.ID, images); err != nil {
			return utils.BadRequest(c, err.Error())
		}
	}

	// Varyantlari ekle
	if len(req.Variants) > 0 {
		for _, v := range req.Variants {
			variant := models.ProductVariant{
				ProductID:    product.ID,
				Name:         strings.TrimSpace(v.Name),
				SKU:          strings.TrimSpace(v.SKU),
				Barcode:      strings.TrimSpace(v.Barcode),
				Price:        v.Price,
				ComparePrice: v.ComparePrice,
				Stock:        v.Stock,
				IsActive:     v.IsActive,
				SortOrder:    v.SortOrder,
			}
			if err := database.DB.Create(&variant).Error; err != nil {
				return utils.BadRequest(c, "Varyant oluşturulurken bir hata oluştu")
			}
		}
	}

	// Tam urun bilgilerini getir
	fullProduct, err := h.service.GetByID(product.ID)
	if err != nil {
		return utils.InternalError(c)
	}

	return utils.CreatedResponse(c, fiber.Map{
		"product": productForAdmin(fullProduct),
	})
}

func (h *ProductHandler) QuickUpdate(c *fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil || id == 0 {
		return utils.BadRequest(c, "Geçersiz ürün ID'si")
	}
	var req struct {
		Price   *float64 `json:"price"`
		Pricing *struct {
			Retail     float64  `json:"retail"`
			Discounted *float64 `json:"discounted"`
		} `json:"pricing"`
		Stock      *int    `json:"stock"`
		ExpiryDate *string `json:"expiry_date"`
		IsActive   *bool   `json:"is_active"`
	}
	if err := c.BodyParser(&req); err != nil {
		return utils.BadRequest(c, "Geçersiz istek")
	}
	validPrice := func(p float64) bool { return p > 0 && p <= 99999999.99 && math.Round(p*100)/100 == p }
	fields := map[string]interface{}{}
	if req.Price != nil {
		if !validPrice(*req.Price) || req.Pricing != nil {
			return utils.BadRequest(c, "Geçerli bir satış fiyatı girin")
		}
		fields["price"] = *req.Price
	}
	if pricing := req.Pricing; pricing != nil {
		if !validPrice(pricing.Retail) {
			return utils.BadRequest(c, "Geçerli bir perakende fiyatı girin")
		}
		fields["price"], fields["compare_price"] = pricing.Retail, nil
		if discount := pricing.Discounted; discount != nil {
			if !validPrice(*discount) || *discount >= pricing.Retail {
				return utils.BadRequest(c, "İndirimli fiyat pozitif ve perakende fiyatından düşük olmalıdır")
			}
			fields["price"], fields["compare_price"] = *discount, pricing.Retail
		}
	}
	if req.Stock != nil {
		if *req.Stock < 0 || *req.Stock > math.MaxInt32 {
			return utils.BadRequest(c, "Geçerli bir stok adedi girin")
		}
		fields["stock"] = *req.Stock
	}
	if req.ExpiryDate != nil {
		fields["expiry_date"] = nil
		if *req.ExpiryDate != "" {
			if _, err := time.Parse(time.DateOnly, *req.ExpiryDate); err != nil || *req.ExpiryDate < "1000-01-01" {
				return utils.BadRequest(c, "Geçerli bir miat tarihi girin")
			}
			fields["expiry_date"] = *req.ExpiryDate
		}
	}
	if req.IsActive != nil {
		fields["is_active"] = *req.IsActive
	}
	if len(fields) == 0 {
		return utils.BadRequest(c, "Güncellenecek alan bulunamadı")
	}
	if err := h.service.UpdateListingFields(id, fields); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return utils.NotFound(c, "Ürün")
		}
		return utils.InternalError(c)
	}
	return utils.SuccessResponse(c, nil)
}

// Update mevcut urunu gunceller.
func (h *ProductHandler) Update(c *fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil {
		return utils.BadRequest(c, "Geçersiz ürün ID'si")
	}

	existing, err := h.service.GetByID(id)
	if err != nil {
		return utils.NotFound(c, "Ürün")
	}

	var req createProductRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.BadRequest(c, "Geçersiz istek formatı")
	}

	req.Name = strings.TrimSpace(req.Name)
	req.SKU = strings.TrimSpace(req.SKU)

	if req.Name == "" {
		return utils.BadRequest(c, "Ürün adı zorunludur")
	}
	if req.SKU == "" {
		return utils.BadRequest(c, "SKU zorunludur")
	}
	if req.Price <= 0 {
		return utils.BadRequest(c, "Fiyat sıfırdan büyük olmalıdır")
	}

	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	existing.Name = req.Name
	existing.SKU = req.SKU
	existing.Barcode = strings.TrimSpace(req.Barcode)
	existing.BrandID = req.BrandID
	existing.ShortDescription = strings.TrimSpace(req.ShortDescription)
	existing.Description = req.Description
	existing.Price = req.Price
	existing.ComparePrice = req.ComparePrice
	existing.CostPrice = req.CostPrice
	existing.Stock = req.Stock
	existing.LowStockThreshold = req.LowStockThreshold
	existing.Weight = req.Weight
	existing.IsActive = isActive
	existing.IsFeatured = req.IsFeatured
	existing.IsCampaign = req.IsCampaign
	if req.TaxRate != nil {
		if *req.TaxRate < 0 || *req.TaxRate > 100 {
			return utils.BadRequest(c, "KDV oranı 0 ile 100 arasında olmalıdır")
		}
		existing.TaxRate = *req.TaxRate
	}
	existing.MetaTitle = strings.TrimSpace(req.MetaTitle)
	existing.MetaDescription = strings.TrimSpace(req.MetaDescription)

	if err := h.service.Update(existing, req.CategoryIDs, req.PrimaryCategoryID, req.Tags); err != nil {
		return utils.BadRequest(c, err.Error())
	}

	// Gorselleri guncelle
	if req.Images != nil {
		var images []models.ProductImage
		for _, img := range req.Images {
			images = append(images, models.ProductImage{
				ProductID: id,
				ImageURL:  strings.TrimSpace(img.ImageURL),
				AltText:   strings.TrimSpace(img.AltText),
				SortOrder: img.SortOrder,
				IsPrimary: img.IsPrimary,
			})
		}
		if err := h.service.UpdateImages(id, images); err != nil {
			return utils.BadRequest(c, err.Error())
		}
	}

	// Varyantlari guncelle (sil + yeniden olustur)
	if req.Variants != nil {
		if err := database.DB.Where("product_id = ?", id).Delete(&models.ProductVariant{}).Error; err != nil {
			return utils.BadRequest(c, "Varyantlar güncellenirken bir hata oluştu")
		}
		for _, v := range req.Variants {
			variant := models.ProductVariant{
				ProductID:    id,
				Name:         strings.TrimSpace(v.Name),
				SKU:          strings.TrimSpace(v.SKU),
				Barcode:      strings.TrimSpace(v.Barcode),
				Price:        v.Price,
				ComparePrice: v.ComparePrice,
				Stock:        v.Stock,
				IsActive:     v.IsActive,
				SortOrder:    v.SortOrder,
			}
			if err := database.DB.Create(&variant).Error; err != nil {
				return utils.BadRequest(c, "Varyant oluşturulurken bir hata oluştu")
			}
		}
	}

	// Tam urun bilgilerini getir
	fullProduct, err := h.service.GetByID(id)
	if err != nil {
		return utils.InternalError(c)
	}

	return utils.SuccessResponse(c, fiber.Map{
		"product": productForAdmin(fullProduct),
	})
}

// Delete urunu siler.
func (h *ProductHandler) Delete(c *fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil {
		return utils.BadRequest(c, "Geçersiz ürün ID'si")
	}

	if err := h.service.Delete(id); err != nil {
		return utils.BadRequest(c, err.Error())
	}

	return utils.SuccessMessageResponse(c, "Ürün başarıyla silindi")
}
