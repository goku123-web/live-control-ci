package dbstore

import (
	"database/sql"
	"log"
	"os"
	"path/filepath"

	"github.com/live-control/internal/microscope"

	_ "modernc.org/sqlite"
)

var DB *sql.DB

func Connect() error {
	// DATA_FOLDER wins, else INPUT_FOLDER (AppImage, deb and Windows
	// launchers), else INPUT/ — same contract as microscope.DataFilePath.
	dbPath := microscope.DataFilePath("microscope.db")

	dir := filepath.Dir(dbPath)

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}

	// SQLite works well with a single connection
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		db.Close()
		return err
	}

	DB = db

	log.Println("SQLite connected successfully")

	return nil
}

// Migration

func CreateTables() error {

	query := `
    CREATE TABLE IF NOT EXISTS remote_user (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        email TEXT NOT NULL UNIQUE,
        access_code TEXT NOT NULL,
        created_at DATETIME DEFAULT CURRENT_TIMESTAMP
    );
    `

	_, err := DB.Exec(query)

	return err
}
