package database

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/config"
	"github.com/glebarez/sqlite"
	mysqlConfigDriver "github.com/go-sql-driver/mysql"
	mysqlDriver "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func Open(cfg config.Config) (*gorm.DB, error) {
	var dialector gorm.Dialector
	switch cfg.DBDriver {
	case "sqlite":
		if err := os.MkdirAll(filepath.Dir(cfg.SQLitePath), 0o750); err != nil {
			return nil, fmt.Errorf("create sqlite directory: %w", err)
		}
		file, err := os.OpenFile(cfg.SQLitePath, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, fmt.Errorf("create sqlite database file: %w", err)
		}
		if err := file.Close(); err != nil {
			return nil, fmt.Errorf("close sqlite database file: %w", err)
		}
		if err := os.Chmod(cfg.SQLitePath, 0o600); err != nil {
			return nil, fmt.Errorf("secure sqlite database file: %w", err)
		}
		// The pure Go driver (modernc.org/sqlite) takes pragmas as query
		// parameters, which keeps the build free of cgo.
		dialector = sqlite.Open(cfg.SQLitePath + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	case "mysql":
		values, err := url.ParseQuery(cfg.MySQLParams)
		if err != nil {
			return nil, fmt.Errorf("parse DB_MYSQL_PARAMS: %w", err)
		}
		mysqlConfig := mysqlConfigDriver.Config{
			User: cfg.MySQLUser, Passwd: cfg.MySQLPassword, Net: "tcp",
			Addr: net.JoinHostPort(cfg.MySQLHost, cfg.MySQLPort), DBName: cfg.MySQLDatabase,
			ParseTime: true, Loc: time.Local, AllowNativePasswords: true,
			Params: map[string]string{},
		}
		if raw := values.Get("parseTime"); raw != "" {
			mysqlConfig.ParseTime = strings.EqualFold(raw, "true")
			values.Del("parseTime")
		}
		if raw := values.Get("loc"); raw != "" {
			location, err := time.LoadLocation(raw)
			if err != nil {
				return nil, fmt.Errorf("invalid MySQL time zone: %w", err)
			}
			mysqlConfig.Loc = location
			values.Del("loc")
		}
		for key, items := range values {
			if len(items) > 0 {
				mysqlConfig.Params[key] = items[len(items)-1]
			}
		}
		dialector = mysqlDriver.Open(mysqlConfig.FormatDSN())
	default:
		return nil, fmt.Errorf("unsupported database driver %q", cfg.DBDriver)
	}
	db, err := gorm.Open(dialector, &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get database handle: %w", err)
	}
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return db, nil
}
