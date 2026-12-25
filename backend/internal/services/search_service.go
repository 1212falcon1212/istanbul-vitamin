package services

import (
	"cmp"
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/istanbulvitamin/backend/internal/models"
	"github.com/istanbulvitamin/backend/internal/utils"
	"github.com/meilisearch/meilisearch-go"
	"gorm.io/gorm"
)

// MySQL FULLTEXT varsayılan minimum kelime uzunluğu (ft_min_word_len = 4 / innodb_ft_min_token_size = 3).
// Bu değerden kısa sorgular için LIKE fallback'ine düşeriz.
const fulltextMinLen = 3

type SearchService struct {
	db    *gorm.DB
	meili meilisearch.ServiceManager
}

func NewSearchService(db *gorm.DB) *SearchService {
	host := os.Getenv("MEILISEARCH_HOST")
	if host == "" {
		host = "http://localhost:7700"
	}
	key := os.Getenv("MEILISEARCH_KEY")
	client := meilisearch.New(host, meilisearch.WithAPIKey(key))
	return &SearchService{db: db, meili: client}
}

const meiliIndex = "istanbulvitamin_products"

// SearchParams arama sayfasının filtreleridir. SortBy boşsa alaka sırası korunur.
type SearchParams struct {
	Query         string
	Page, PerPage int
	BrandID       uint64
	SortBy        string
}

// SearchBrand eşleşen ürünlerin markasıdır; sayı marka filtresinden önceki sonuçlara aittir.
type SearchBrand struct {
	ID    uint64 `json:"id"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

type SearchResult struct {
	Products []models.Product
	Brands   []SearchBrand
	Total    int64
}

// searchMaxHits Meilisearch'ün varsayılan maxTotalHits sınırıdır.
const searchMaxHits = 1000

// Search Meilisearch üzerinden tam metin arama yapar, başarısız olursa DB LIKE'a düşer.
//
// Önemli: Meili erişilebilir ama index boşsa (prod'da hiç indexlenmemişse)
// 0 sonuç dönüyor ve eskiden DB fallback'i çalışmıyordu — ürünler DB'de var
// olduğu halde site "sonuç yok" gösteriyordu. Sonuç yoksa DB'ye düşüyoruz.
func (s *SearchService) Search(params SearchParams) (SearchResult, error) {
	params.Query = strings.TrimSpace(params.Query)
	if params.Query == "" {
		return SearchResult{Products: []models.Product{}, Brands: []SearchBrand{}}, nil
	}
	if hits, ok := s.meiliMatches(params.Query); ok && len(hits) > 0 {
		return s.pageOfHits(hits, params)
	}
	return s.searchDB(params)
}

// pageOfHits bütün eşleşmeleri filtreleyip sıralar, yalnız istenen sayfayı DB'den okur.
// Fiyat ve stok böylece index'ten değil güncel kayıttan gelir.
func (s *SearchService) pageOfHits(hits []meiliDoc, params SearchParams) (SearchResult, error) {
	res := SearchResult{Products: []models.Product{}, Brands: []SearchBrand{}}
	position := map[uint64]int{}
	matched := make([]meiliDoc, 0, len(hits))
	for _, hit := range hits {
		if hit.BrandID > 0 {
			i, ok := position[hit.BrandID]
			if !ok {
				i = len(res.Brands)
				position[hit.BrandID] = i
				res.Brands = append(res.Brands, SearchBrand{ID: hit.BrandID, Name: hit.BrandName})
			}
			res.Brands[i].Count++
		}
		if params.BrandID == 0 || hit.BrandID == params.BrandID {
			matched = append(matched, hit)
		}
	}
	slices.SortFunc(res.Brands, func(a, b SearchBrand) int { return cmp.Compare(a.Name, b.Name) })
	switch params.SortBy {
	case "price_asc":
		slices.SortStableFunc(matched, func(a, b meiliDoc) int { return cmp.Compare(a.Price, b.Price) })
	case "price_desc":
		slices.SortStableFunc(matched, func(a, b meiliDoc) int { return cmp.Compare(b.Price, a.Price) })
	}
	res.Total = int64(len(matched))
	from := min(utils.GetOffset(params.Page, params.PerPage), len(matched))
	page := matched[from:min(from+params.PerPage, len(matched))]
	if len(page) == 0 {
		return res, nil
	}
	ids := make([]uint64, len(page))
	for i, hit := range page {
		ids[i] = hit.ID
	}
	var rows []models.Product
	if err := withCardData(s.db).Where("is_active = ? AND id IN ?", true, ids).Find(&rows).Error; err != nil {
		return res, errors.New("arama yapılırken bir hata oluştu")
	}
	byID := make(map[uint64]models.Product, len(rows))
	for _, p := range rows {
		byID[p.ID] = p
	}
	for _, id := range ids {
		if p, ok := byID[id]; ok {
			res.Products = append(res.Products, p)
		}
	}
	return res, nil
}

func withCardData(db *gorm.DB) *gorm.DB {
	return db.Preload("Brand").Preload("Images", func(db *gorm.DB) *gorm.DB {
		return db.Order("product_images.sort_order ASC")
	})
}

// Autocomplete hızlı öneri — Meili kullanır, yoksa DB'ye düşer.
// Meili belgelerinde image_url boş olabiliyor (eski indexler), bu yüzden
// dönen ürünler arasında resmi olmayanlar varsa DB'den backfill ediyoruz.
func (s *SearchService) Autocomplete(query string, limit int) ([]models.Product, error) {
	if query == "" {
		return []models.Product{}, nil
	}
	if limit <= 0 || limit > 10 {
		limit = 5
	}

	if products, ok := s.autocompleteMeili(query, limit); ok && len(products) > 0 {
		s.backfillProductImages(products)
		return products, nil
	}
	return s.autocompleteDB(query, limit)
}

// backfillProductImages, dönen ürünlerden Images slice'ı boş olanlara DB'den
// ilk görseli yapıştırır. is_primary varsa onu, yoksa sort_order/id sıralamasıyla
// ilkini seçer.
func (s *SearchService) backfillProductImages(products []models.Product) {
	missing := make([]uint64, 0)
	for _, p := range products {
		if len(p.Images) == 0 {
			missing = append(missing, p.ID)
		}
	}
	if len(missing) == 0 {
		return
	}
	var rows []models.ProductImage
	if err := s.db.
		Where("product_id IN ?", missing).
		Order("product_id ASC, is_primary DESC, sort_order ASC, id ASC").
		Find(&rows).Error; err != nil || len(rows) == 0 {
		return
	}
	first := make(map[uint64]models.ProductImage, len(missing))
	for _, r := range rows {
		if _, ok := first[r.ProductID]; !ok {
			first[r.ProductID] = r
		}
	}
	for i := range products {
		if len(products[i].Images) == 0 {
			if img, ok := first[products[i].ID]; ok {
				products[i].Images = []models.ProductImage{img}
			}
		}
	}
}

// -----------------------------------------------------
// Meilisearch
// -----------------------------------------------------

type meiliDoc struct {
	ID               uint64  `json:"id"`
	Name             string  `json:"name"`
	Slug             string  `json:"slug"`
	SKU              string  `json:"sku"`
	Barcode          string  `json:"barcode"`
	ShortDescription string  `json:"short_description"`
	BrandID          uint64  `json:"brand_id"`
	BrandName        string  `json:"brand_name"`
	BrandSlug        string  `json:"brand_slug"`
	Price            float64 `json:"price"`
	ComparePrice     float64 `json:"compare_price"`
	Stock            int     `json:"stock"`
	IsActive         bool    `json:"is_active"`
	IsFeatured       bool    `json:"is_featured"`
	IsCampaign       bool    `json:"is_campaign"`
	ImageURL         string  `json:"image_url"`
}

// meiliMatches eşleşen bütün ürünleri alaka sırasıyla, yalnız filtre alanlarıyla döner.
func (s *SearchService) meiliMatches(query string) ([]meiliDoc, bool) {
	if s.meili == nil {
		return nil, false
	}
	res, err := s.meili.Index(meiliIndex).Search(query, &meilisearch.SearchRequest{
		Limit:                searchMaxHits,
		Filter:               "is_active = true AND stock > 0 AND price > 1",
		AttributesToRetrieve: []string{"id", "price", "brand_id", "brand_name"},
	})
	if err != nil {
		return nil, false
	}
	out := make([]meiliDoc, 0, len(res.Hits))
	for _, hit := range res.Hits {
		var doc meiliDoc
		if hit.DecodeInto(&doc) == nil && doc.ID > 0 {
			out = append(out, doc)
		}
	}
	return out, true
}

func (s *SearchService) autocompleteMeili(query string, limit int) ([]models.Product, bool) {
	if s.meili == nil {
		return nil, false
	}
	idx := s.meili.Index(meiliIndex)
	res, err := idx.Search(query, &meilisearch.SearchRequest{
		Limit:  int64(limit),
		Filter: "is_active = true AND stock > 0 AND price > 1",
	})
	if err != nil {
		return nil, false
	}
	return meiliHitsToProducts(res.Hits), true
}

func meiliHitsToProducts(hits meilisearch.Hits) []models.Product {
	out := make([]models.Product, 0, len(hits))
	for _, h := range hits {
		var d meiliDoc
		if err := h.DecodeInto(&d); err != nil {
			continue
		}
		p := models.Product{
			ID:               d.ID,
			Name:             d.Name,
			Slug:             d.Slug,
			SKU:              d.SKU,
			Barcode:          d.Barcode,
			ShortDescription: d.ShortDescription,
			Price:            d.Price,
			Stock:            d.Stock,
			IsActive:         d.IsActive,
			IsFeatured:       d.IsFeatured,
			IsCampaign:       d.IsCampaign,
		}
		if d.ComparePrice > 0 {
			cp := d.ComparePrice
			p.ComparePrice = &cp
		}
		if d.BrandID > 0 {
			p.Brand = &models.Brand{
				ID:   d.BrandID,
				Name: d.BrandName,
				Slug: d.BrandSlug,
			}
		}
		if d.ImageURL != "" {
			p.Images = []models.ProductImage{
				{ProductID: p.ID, ImageURL: d.ImageURL, IsPrimary: true},
			}
		}
		out = append(out, p)
	}
	return out
}

// -----------------------------------------------------
// DB fallback
// -----------------------------------------------------

// searchDB, FULLTEXT'in kısa sorgularda (<3 karakter) ya da index yokken
// çalışmadığı durumlarda LIKE'a düşer.
func (s *SearchService) searchDB(params SearchParams) (SearchResult, error) {
	const match = "MATCH(name, short_description) AGAINST(? IN NATURAL LANGUAGE MODE)"
	if len([]rune(params.Query)) >= fulltextMinLen {
		res, err := s.runDBSearch(params, func(db *gorm.DB) *gorm.DB { return db.Where(match, params.Query) },
			gorm.Expr(match+" DESC, sold_count DESC, id DESC", params.Query))
		if err == nil && res.Total > 0 {
			return res, nil
		}
	}
	term := "%" + params.Query + "%"
	res, err := s.runDBSearch(params, func(db *gorm.DB) *gorm.DB {
		return db.Where("(products.name LIKE ? OR products.short_description LIKE ?)", term, term)
	}, "sold_count DESC, products.name ASC, products.id DESC")
	if err != nil {
		return res, errors.New("arama yapılırken bir hata oluştu")
	}
	return res, nil
}

func (s *SearchService) runDBSearch(params SearchParams, match func(*gorm.DB) *gorm.DB, relevance interface{}) (SearchResult, error) {
	res := SearchResult{Products: []models.Product{}, Brands: []SearchBrand{}}
	matching := func() *gorm.DB {
		return match(s.db.Model(&models.Product{}).Where("products.is_active = ?", true))
	}
	if err := s.db.Model(&models.Brand{}).
		Select("brands.id, brands.name, COUNT(*) AS count").
		Joins("JOIN (?) AS hits ON hits.brand_id = brands.id", matching().Select("products.brand_id")).
		Group("brands.id, brands.name").Order("brands.name ASC").Scan(&res.Brands).Error; err != nil {
		return res, err
	}
	filtered := func() *gorm.DB {
		if params.BrandID > 0 {
			return matching().Where("products.brand_id = ?", params.BrandID)
		}
		return matching()
	}
	if err := filtered().Count(&res.Total).Error; err != nil {
		return res, err
	}
	order := relevance
	switch params.SortBy {
	case "price_asc":
		order = "products.price ASC, products.id DESC"
	case "price_desc":
		order = "products.price DESC, products.id DESC"
	}
	err := withCardData(filtered()).Order(order).
		Offset(utils.GetOffset(params.Page, params.PerPage)).Limit(params.PerPage).
		Find(&res.Products).Error
	return res, err
}

func (s *SearchService) autocompleteDB(query string, limit int) ([]models.Product, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []models.Product{}, nil
	}

	// Kısa sorgular için LIKE fallback.
	if len([]rune(query)) < fulltextMinLen {
		return s.autocompleteDBLike(query, limit)
	}

	var products []models.Product
	// BOOLEAN MODE ile prefix/wildcard desteği — kullanıcı girdisini sanitize edip trailing '*' ekliyoruz.
	booleanTerm := sanitizeBooleanTerm(query) + "*"

	err := s.db.Model(&models.Product{}).
		Select("id, name, slug, price, compare_price").
		Where("is_active = ?", true).
		Where("MATCH(name, short_description) AGAINST(? IN BOOLEAN MODE)", booleanTerm).
		Preload("Images", func(db *gorm.DB) *gorm.DB {
			// NOT: Limit(1) buraya konursa tüm ürünler için TOPLAM 1 satır
			// dönüyor (GORM'un preload'da global limit uyguluyor) — frontend
			// images[0]'i kullandığı için hepsini çekmek zararsız.
			return db.Order("is_primary DESC, sort_order ASC, id ASC")
		}).
		Order(gorm.Expr("MATCH(name, short_description) AGAINST(? IN BOOLEAN MODE) DESC, sold_count DESC", booleanTerm)).
		Limit(limit).
		Find(&products).Error
	if err != nil {
		// FULLTEXT yoksa LIKE'a düş.
		return s.autocompleteDBLike(query, limit)
	}
	return products, nil
}

// autocompleteDBLike, FULLTEXT için çok kısa sorgularda LIKE ile fallback autocomplete yapar.
func (s *SearchService) autocompleteDBLike(query string, limit int) ([]models.Product, error) {
	var products []models.Product
	searchTerm := "%" + query + "%"
	err := s.db.Model(&models.Product{}).
		Select("id, name, slug, price, compare_price").
		Where("is_active = ? AND name LIKE ?", true, searchTerm).
		Preload("Images", func(db *gorm.DB) *gorm.DB {
			// NOT: Limit(1) buraya konursa tüm ürünler için TOPLAM 1 satır
			// dönüyor (GORM'un preload'da global limit uyguluyor) — frontend
			// images[0]'i kullandığı için hepsini çekmek zararsız.
			return db.Order("is_primary DESC, sort_order ASC, id ASC")
		}).
		Order("sold_count DESC").
		Limit(limit).
		Find(&products).Error
	if err != nil {
		return nil, errors.New("otomatik tamamlama sırasında bir hata oluştu")
	}
	return products, nil
}

// sanitizeBooleanTerm, MySQL FULLTEXT BOOLEAN MODE operatörlerini kullanıcı girdisinden temizler
// (+, -, <, >, (, ), ~, *, ", @) — böylece kullanıcı girdisi yanlışlıkla operatör olarak yorumlanmaz.
func sanitizeBooleanTerm(q string) string {
	replacer := strings.NewReplacer(
		"+", " ",
		"-", " ",
		"<", " ",
		">", " ",
		"(", " ",
		")", " ",
		"~", " ",
		"*", " ",
		"\"", " ",
		"@", " ",
	)
	cleaned := strings.TrimSpace(replacer.Replace(q))
	// Çoklu boşlukları tek boşluğa indir.
	return strings.Join(strings.Fields(cleaned), " ")
}
