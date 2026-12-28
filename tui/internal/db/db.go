package db

import (
	"errors"
	"os"
	"path/filepath"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var dbUtil *gorm.DB

const defaultDBPath = "internal/state/test.db"

func resolveDBPath() string {
	path := os.Getenv("TUI_DB_PATH")
	if path == "" {
		return defaultDBPath
	}
	return path
}

func InitDB() *gorm.DB {
	if dbUtil != nil {
		sqlDB, err := dbUtil.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	}

	path := resolveDBPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		panic("cannot create the state directory: " + err.Error())
	}

	// GORM logs to the terminal by default, which would draw over the UI.
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		panic("cannot open the local database: " + err.Error())
	}
	// The file holds session tokens.
	_ = os.Chmod(path, 0o600)

	dbUtil = db
	return db
}

func GetDB() (*gorm.DB, error) {
	if dbUtil == nil {
		return nil, errors.New("You need to init the database before using it")
	}
	return dbUtil, nil
}

func CloseDB() error {
	if dbUtil == nil {
		return nil
	}

	db, err := dbUtil.DB()
	if err != nil {
		return err
	}

	dbUtil = nil
	return db.Close()
}
