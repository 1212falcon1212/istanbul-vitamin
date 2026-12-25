package services

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/istanbulvitamin/backend/internal/models"
	"github.com/istanbulvitamin/backend/internal/testdb"
)

// Arama sayfası yalnız ilk 20 ürünü alıp marka ve sıralamayı onların içinde yapıyordu.
func TestSearchPagesFiltersAndSortsAllMatches(t *testing.T) {
	db := testdb.Open(t)
	brands := []models.Brand{{Name: "A", Slug: "a", IsActive: true}, {Name: "B", Slug: "b", IsActive: true}}
	if err := db.Create(&brands).Error; err != nil {
		t.Fatal(err)
	}
	hits := []map[string]any{}
	for i := 0; i < 30; i++ {
		b := brands[i%2]
		p := models.Product{Name: "Serum", SKU: string(rune('a'+i)) + "x", Slug: string(rune('a'+i)) + "x", Price: float64(100 - i), Stock: 5, IsActive: true, BrandID: &b.ID}
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		hits = append(hits, map[string]any{"id": p.ID, "price": p.Price, "brand_id": b.ID, "brand_name": b.Name})
	}
	online := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": hits, "estimatedTotalHits": len(hits)})
	}))
	defer online.Close()

	for name, host := range map[string]string{"meili": online.URL, "veritabanı": "http://127.0.0.1:1"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("MEILISEARCH_HOST", host)
			svc := NewSearchService(db)
			res, err := svc.Search(SearchParams{Query: "Serum", Page: 2, PerPage: 20})
			if err != nil || res.Total != 30 || len(res.Products) != 10 || len(res.Brands) != 2 || res.Brands[0].Count != 15 {
				t.Fatalf("toplam=%d sayfa=%d markalar=%+v err=%v", res.Total, len(res.Products), res.Brands, err)
			}
			res, err = svc.Search(SearchParams{Query: "Serum", Page: 1, PerPage: 5, BrandID: brands[1].ID, SortBy: "price_asc"})
			if err != nil || res.Total != 15 || len(res.Products) != 5 || res.Products[0].Price != 71 || res.Products[1].Price != 73 {
				t.Fatalf("filtre/sıralama: toplam=%d %+v err=%v", res.Total, res.Products, err)
			}
			if res.Products[0].Brand == nil || res.Products[0].Brand.Name != "B" || len(res.Brands) != 2 {
				t.Fatal("marka bilgisi ya da marka seçenekleri eksik")
			}
		})
	}
}

func TestSitemapEntriesPageThroughActiveProducts(t *testing.T) {
	db := testdb.Open(t)
	svc := NewProductService(db)
	for i := 0; i < 5; i++ {
		p := models.Product{Name: "P", SKU: string(rune('a' + i)), Slug: string(rune('a' + i)), Price: 10, IsActive: true}
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		if i == 4 {
			db.Model(&p).UpdateColumn("is_active", false)
		}
	}
	first, total, err := svc.SitemapEntries(1, 3)
	if err != nil || total != 4 || len(first) != 3 || first[0].Slug != "a" || first[0].UpdatedAt.IsZero() {
		t.Fatalf("%+v %d %v", first, total, err)
	}
	if second, _, err := svc.SitemapEntries(2, 3); err != nil || len(second) != 1 || second[0].Slug != "d" {
		t.Fatalf("%+v %v", second, err)
	}
}
