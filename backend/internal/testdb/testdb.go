// Package testdb gives integration tests their own throwaway MySQL database.
package testdb

import (
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	mysqldsn "github.com/go-sql-driver/mysql"
	"github.com/istanbulvitamin/backend/internal/models"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open creates an empty, migrated database on the local server named by
// IV_TEST_DSN (for example "iv:secret@tcp(127.0.0.1:33079)/") and drops it when
// the test ends. Without the variable the test is skipped; a server on another
// machine is refused, so tests can never touch a live database.
func Open(t testing.TB) *gorm.DB {
	t.Helper()
	raw := os.Getenv("IV_TEST_DSN")
	if raw == "" {
		t.Skip("IV_TEST_DSN tanımlı değil")
	}
	cfg, err := mysqldsn.ParseDSN(raw)
	if err != nil {
		t.Fatal(err)
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || (host != "127.0.0.1" && host != "localhost") {
		t.Fatal("IV_TEST_DSN yalnızca bu bilgisayardaki bir MySQL olabilir")
	}
	name := fmt.Sprintf("iv_test_%d_%d", os.Getpid(), time.Now().UnixNano())
	cfg.DBName, cfg.ParseTime, cfg.Loc = "", true, time.Local
	quiet := &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)}
	admin, err := gorm.Open(mysql.Open(cfg.FormatDSN()), quiet)
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.Exec("CREATE DATABASE " + name + " CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci").Error; err != nil {
		t.Fatal(err)
	}
	cfg.DBName = name
	db, err := gorm.Open(mysql.Open(cfg.FormatDSN()), quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if conn, err := db.DB(); err == nil {
			conn.Close()
		}
		admin.Exec("DROP DATABASE " + name)
		if conn, err := admin.DB(); err == nil {
			conn.Close()
		}
	})
	if err := models.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}
