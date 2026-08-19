package db

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"relayhub/internal/models"
)

// DB 数据库连接
type DB struct {
	*sql.DB
}

// Open 打开数据库并执行迁移
func Open(path string) (*DB, error) {
	d, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=on")
	if err != nil {
		return nil, err
	}
	d.SetMaxOpenConns(1) // SQLite 单写
	d.SetMaxIdleConns(2)
	d.SetConnMaxLifetime(time.Hour)

	db := &DB{d}
	if err := db.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return db, nil
}

func (db *DB) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS admin_users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS channels (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			type TEXT NOT NULL DEFAULT 'openai-compatible',
			base_url TEXT NOT NULL,
			api_key_enc TEXT NOT NULL,
			models TEXT NOT NULL DEFAULT '',
			weight INTEGER NOT NULL DEFAULT 1,
			status INTEGER NOT NULL DEFAULT 1,
			fail_count INTEGER NOT NULL DEFAULT 0,
			priority INTEGER NOT NULL DEFAULT 0,
			model_mapping TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS tokens (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			key_hash TEXT UNIQUE NOT NULL,
			key_enc TEXT NOT NULL DEFAULT '',
			quota INTEGER NOT NULL DEFAULT 0,
			used_quota INTEGER NOT NULL DEFAULT 0,
			models_allowed TEXT NOT NULL DEFAULT '',
			ip_whitelist TEXT NOT NULL DEFAULT '',
			expires_at DATETIME,
			status INTEGER NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		// 迁移：旧版本可能存了明文 key 列，删除它（SQLite 3.35+ 支持 DROP COLUMN）
		`ALTER TABLE tokens DROP COLUMN key`,
		// 迁移：增加 key_enc 列（AES-256-GCM 加密存的明文）
		`ALTER TABLE tokens ADD COLUMN key_enc TEXT NOT NULL DEFAULT ''`,
		`CREATE TABLE IF NOT EXISTS logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			token_id INTEGER NOT NULL,
			token_name TEXT NOT NULL,
			channel_id INTEGER NOT NULL,
			channel_name TEXT NOT NULL,
			model TEXT NOT NULL,
			prompt_tokens INTEGER NOT NULL DEFAULT 0,
			completion_tokens INTEGER NOT NULL DEFAULT 0,
			total_tokens INTEGER NOT NULL DEFAULT 0,
			cost REAL NOT NULL DEFAULT 0,
			latency_ms INTEGER NOT NULL DEFAULT 0,
			status INTEGER NOT NULL DEFAULT 0,
			error_code TEXT NOT NULL DEFAULT '',
			error_message TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_created ON logs(created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_token ON logs(token_id)`,
		`CREATE TABLE IF NOT EXISTS ccswitch_profiles (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			token_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			target_app TEXT NOT NULL,
			models TEXT NOT NULL DEFAULT '',
			signature TEXT NOT NULL,
			expires_at DATETIME NOT NULL,
			activated INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_ccswitch_token ON ccswitch_profiles(token_id)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			// ALTER TABLE DROP COLUMN 容错：列可能已不存在
			if !strings.HasPrefix(strings.TrimSpace(s), "ALTER TABLE") {
				return fmt.Errorf("exec: %s: %w", s, err)
			}
		}
	}
	return nil
}

// ============ Admin ============

func (db *DB) GetAdmin(username string) (*models.AdminUser, error) {
	var u models.AdminUser
	err := db.QueryRow(`SELECT id, username, password_hash, created_at FROM admin_users WHERE username = ?`, username).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &u, err
}

func (db *DB) UpsertAdmin(u *models.AdminUser) error {
	_, err := db.Exec(`INSERT INTO admin_users (username, password_hash) VALUES (?, ?)
		ON CONFLICT(username) DO UPDATE SET password_hash = excluded.password_hash`,
		u.Username, u.PasswordHash)
	return err
}

// ============ Channel ============

func (db *DB) CreateChannel(c *models.Channel) (int64, error) {
	res, err := db.Exec(`INSERT INTO channels (name, type, base_url, api_key_enc, models, weight, status, priority, model_mapping)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Name, c.Type, c.BaseURL, c.APIKeyEnc, c.Models, c.Weight, c.Status, c.Priority, c.ModelMapping)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (db *DB) UpdateChannel(c *models.Channel) error {
	_, err := db.Exec(`UPDATE channels SET name=?, type=?, base_url=?, api_key_enc=?, models=?, weight=?, status=?, priority=?, model_mapping=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		c.Name, c.Type, c.BaseURL, c.APIKeyEnc, c.Models, c.Weight, c.Status, c.Priority, c.ModelMapping, c.ID)
	return err
}

func (db *DB) DeleteChannel(id int64) error {
	_, err := db.Exec(`DELETE FROM channels WHERE id = ?`, id)
	return err
}

func (db *DB) GetChannel(id int64) (*models.Channel, error) {
	var c models.Channel
	err := db.QueryRow(`SELECT id, name, type, base_url, api_key_enc, models, weight, status, fail_count, priority, model_mapping, created_at, updated_at FROM channels WHERE id = ?`, id).
		Scan(&c.ID, &c.Name, &c.Type, &c.BaseURL, &c.APIKeyEnc, &c.Models, &c.Weight, &c.Status, &c.FailCount, &c.Priority, &c.ModelMapping, &c.CreatedAt, &c.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &c, err
}

func (db *DB) ListChannels() ([]models.Channel, error) {
	rows, err := db.Query(`SELECT id, name, type, base_url, api_key_enc, models, weight, status, fail_count, priority, model_mapping, created_at, updated_at FROM channels ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Channel
	for rows.Next() {
		var c models.Channel
		if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.BaseURL, &c.APIKeyEnc, &c.Models, &c.Weight, &c.Status, &c.FailCount, &c.Priority, &c.ModelMapping, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (db *DB) ListActiveChannels() ([]models.Channel, error) {
	// 自动熔断恢复：将熔断超过 60 秒的渠道重置为可用
	// 这是标准断路器模式：half-open 状态，允许再次尝试
	_, _ = db.Exec(`UPDATE channels SET fail_count = 0, status = 1, updated_at = CURRENT_TIMESTAMP WHERE status = 2 AND updated_at < datetime('now', '-60 seconds')`)

	rows, err := db.Query(`SELECT id, name, type, base_url, api_key_enc, models, weight, status, fail_count, priority, model_mapping, created_at, updated_at FROM channels WHERE status = 1 ORDER BY priority DESC, weight DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Channel
	for rows.Next() {
		var c models.Channel
		if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.BaseURL, &c.APIKeyEnc, &c.Models, &c.Weight, &c.Status, &c.FailCount, &c.Priority, &c.ModelMapping, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// IncrementFail 渠道失败次数 +1，超过阈值则熔断
func (db *DB) IncrementFail(id int64, threshold int) error {
	_, err := db.Exec(`UPDATE channels SET fail_count = fail_count + 1, status = CASE WHEN fail_count + 1 >= ? THEN 2 ELSE status END, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, threshold, id)
	return err
}

// ResetChannel 手动重置渠道（清除失败计数，恢复为可用状态）
func (db *DB) ResetChannel(id int64) error {
	_, err := db.Exec(`UPDATE channels SET fail_count = 0, status = 1, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
	return err
}

// ============ Token ============

func (db *DB) CreateToken(t *models.Token) (int64, error) {
	res, err := db.Exec(`INSERT INTO tokens (name, key_hash, key_enc, quota, models_allowed, ip_whitelist, expires_at, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Name, t.KeyHash, t.KeyEnc, t.Quota, t.ModelsAllowed, t.IPWhitelist, t.ExpiresAt, t.Status)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (db *DB) UpdateToken(t *models.Token) error {
	_, err := db.Exec(`UPDATE tokens SET name=?, quota=?, models_allowed=?, ip_whitelist=?, expires_at=?, status=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		t.Name, t.Quota, t.ModelsAllowed, t.IPWhitelist, t.ExpiresAt, t.Status, t.ID)
	return err
}

func (db *DB) DeleteToken(id int64) error {
	_, err := db.Exec(`DELETE FROM tokens WHERE id = ?`, id)
	return err
}

func (db *DB) GetToken(id int64) (*models.Token, error) {
	var t models.Token
	err := db.QueryRow(`SELECT id, name, key_hash, key_enc, quota, used_quota, models_allowed, ip_whitelist, expires_at, status, created_at, updated_at FROM tokens WHERE id = ?`, id).
		Scan(&t.ID, &t.Name, &t.KeyHash, &t.KeyEnc, &t.Quota, &t.UsedQuota, &t.ModelsAllowed, &t.IPWhitelist, &t.ExpiresAt, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &t, err
}

// GetTokenByKeyHash 通过 key 的 SHA-256 hash 查询令牌
func (db *DB) GetTokenByKeyHash(hash string) (*models.Token, error) {
	var t models.Token
	err := db.QueryRow(`SELECT id, name, key_hash, key_enc, quota, used_quota, models_allowed, ip_whitelist, expires_at, status, created_at, updated_at FROM tokens WHERE key_hash = ? AND status = 1`, hash).
		Scan(&t.ID, &t.Name, &t.KeyHash, &t.KeyEnc, &t.Quota, &t.UsedQuota, &t.ModelsAllowed, &t.IPWhitelist, &t.ExpiresAt, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &t, err
}

func (db *DB) ListTokens() ([]models.Token, error) {
	rows, err := db.Query(`SELECT id, name, key_hash, key_enc, quota, used_quota, models_allowed, ip_whitelist, expires_at, status, created_at, updated_at FROM tokens ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Token
	for rows.Next() {
		var t models.Token
		if err := rows.Scan(&t.ID, &t.Name, &t.KeyHash, &t.KeyEnc, &t.Quota, &t.UsedQuota, &t.ModelsAllowed, &t.IPWhitelist, &t.ExpiresAt, &t.Status, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// AddUsedQuota 累加已用额度，超额则禁用
func (db *DB) AddUsedQuota(id int64, delta int64) error {
	_, err := db.Exec(`UPDATE tokens SET used_quota = used_quota + ?, status = CASE WHEN quota > 0 AND used_quota + ? >= quota THEN 0 ELSE status END, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, delta, delta, id)
	return err
}

// ============ Log ============

func (db *DB) CreateLog(l *models.Log) error {
	_, err := db.Exec(`INSERT INTO logs (token_id, token_name, channel_id, channel_name, model, prompt_tokens, completion_tokens, total_tokens, cost, latency_ms, status, error_code, error_message)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.TokenID, l.TokenName, l.ChannelID, l.ChannelName, l.Model, l.PromptTokens, l.CompletionTokens, l.TotalTokens, l.Cost, l.LatencyMs, l.Status, l.ErrorCode, l.ErrorMessage)
	return err
}

func (db *DB) ListLogs(limit, offset int) ([]models.Log, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := db.Query(`SELECT id, token_id, token_name, channel_id, channel_name, model, prompt_tokens, completion_tokens, total_tokens, cost, latency_ms, status, error_code, error_message, created_at FROM logs ORDER BY id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Log
	for rows.Next() {
		var l models.Log
		if err := rows.Scan(&l.ID, &l.TokenID, &l.TokenName, &l.ChannelID, &l.ChannelName, &l.Model, &l.PromptTokens, &l.CompletionTokens, &l.TotalTokens, &l.Cost, &l.LatencyMs, &l.Status, &l.ErrorCode, &l.ErrorMessage, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// Stats 看板统计
type Stats struct {
	TotalRequests  int64   `json:"total_requests"`
	SuccessCount    int64   `json:"success_count"`
	FailedCount     int64   `json:"failed_count"`
	TotalTokens     int64   `json:"total_tokens"`
	TotalCost       float64 `json:"total_cost"`
	SuccessRate     float64 `json:"success_rate"`
}

func (db *DB) Stats24h() (*Stats, error) {
	var s Stats
	err := db.QueryRow(`SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN status=1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(total_tokens), 0),
		COALESCE(SUM(cost), 0)
		FROM logs WHERE created_at >= datetime('now', '-1 day')`).
		Scan(&s.TotalRequests, &s.SuccessCount, &s.TotalTokens, &s.TotalCost)
	if err != nil {
		return nil, err
	}
	s.FailedCount = s.TotalRequests - s.SuccessCount
	if s.TotalRequests > 0 {
		s.SuccessRate = float64(s.SuccessCount) / float64(s.TotalRequests)
	}
	return &s, nil
}

// ============ CcSwitchProfile ============

func (db *DB) CreateCcSwitchProfile(p *models.CcSwitchProfile) (int64, error) {
	res, err := db.Exec(`INSERT INTO ccswitch_profiles (token_id, name, target_app, models, signature, expires_at, activated)
		VALUES (?, ?, ?, ?, ?, ?, 0)`,
		p.TokenID, p.Name, p.TargetApp, p.Models, p.Signature, p.ExpiresAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (db *DB) ListCcSwitchProfiles() ([]models.CcSwitchProfile, error) {
	rows, err := db.Query(`SELECT id, token_id, name, target_app, models, signature, expires_at, activated, created_at FROM ccswitch_profiles ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.CcSwitchProfile
	for rows.Next() {
		var p models.CcSwitchProfile
		if err := rows.Scan(&p.ID, &p.TokenID, &p.Name, &p.TargetApp, &p.Models, &p.Signature, &p.ExpiresAt, &p.Activated, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}
