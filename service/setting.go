package service

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log/slog"
)

const APIKeyKey = "api_key"

func GetOrCreateAPIKey(db *sql.DB) (string, error) {
	var value string
	err := db.QueryRow("SELECT value FROM settings WHERE key = ?", APIKeyKey).Scan(&value)
	if err == sql.ErrNoRows {
		key, err := generateAPIKey()
		if err != nil {
			return "", fmt.Errorf("generate api key: %w", err)
		}
		_, err = db.Exec("INSERT INTO settings (key, value) VALUES (?, ?)", APIKeyKey, key)
		if err != nil {
			return "", fmt.Errorf("save api key: %w", err)
		}
		slog.Info("API Key generated", "key", key)
		return key, nil
	}
	if err != nil {
		return "", fmt.Errorf("query api key: %w", err)
	}
	return value, nil
}

func generateAPIKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
