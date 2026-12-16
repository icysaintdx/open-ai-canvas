package repository

import (
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"yingce/backend/internal/model"
)

func TestSupplierCatalogHistory(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SupplierSnapshot{}); err != nil {
		t.Fatal(err)
	}
	repo := New(db)
	for _, stamp := range []int64{1, 3, 2} {
		captured := time.Unix(stamp, 0).UTC()
		balance := model.SupplierSnapshot{ID: captured.String(), Source: "ohlao", CapturedAt: captured}
		catalog := model.SupplierSnapshot{ID: "ohlao_catalog", Source: "ohlao_catalog", CapturedAt: captured}
		if err := repo.SaveSupplierCatalog(&balance, &catalog); err != nil {
			t.Fatal(err)
		}
	}
	history, err := repo.ListSupplierSnapshots("ohlao", 10)
	if err != nil || len(history) != 3 {
		t.Fatal(history, err)
	}
	rows, err := repo.ListSupplierSnapshots("ohlao_catalog", 10)
	if err != nil || len(rows) != 1 || rows[0].CapturedAt.Unix() != 3 {
		t.Fatal(rows, err)
	}
}
