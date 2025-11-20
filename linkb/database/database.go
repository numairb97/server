package database

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Database struct {
	db *sql.DB
}

type LinkBMessage struct {
	ID             string
	Topic          string
	Headline       string
	Body           string
	Urgency        int
	Meta           string // JSON string
	DedupeKey      string
	CreatedAt      time.Time
	UpstreamMsgID  int
	UpstreamTrace  string
	GotifyAppToken string
}

func New(path string) (*Database, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	d := &Database{db: db}
	if err := d.initSchema(); err != nil {
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return d, nil
}

func (d *Database) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS linkb_messages (
		id TEXT PRIMARY KEY,
		topic TEXT NOT NULL,
		headline TEXT,
		body TEXT NOT NULL,
		urgency INTEGER NOT NULL DEFAULT 0,
		meta TEXT,
		dedupe_key TEXT,
		created_at TIMESTAMP NOT NULL,
		upstream_msg_id INTEGER NOT NULL,
		upstream_trace TEXT,
		gotify_app_token TEXT NOT NULL,
		UNIQUE(topic, dedupe_key) ON CONFLICT IGNORE
	);
	CREATE INDEX IF NOT EXISTS idx_dedupe ON linkb_messages(topic, dedupe_key) WHERE dedupe_key IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_created_at ON linkb_messages(created_at);
	`
	_, err := d.db.Exec(schema)
	return err
}

func (d *Database) CreateMessage(msg *LinkBMessage) error {
	query := `
		INSERT INTO linkb_messages (
			id, topic, headline, body, urgency, meta, dedupe_key,
			created_at, upstream_msg_id, upstream_trace, gotify_app_token
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := d.db.Exec(query,
		msg.ID, msg.Topic, msg.Headline, msg.Body, msg.Urgency, msg.Meta,
		msg.DedupeKey, msg.CreatedAt, msg.UpstreamMsgID, msg.UpstreamTrace,
		msg.GotifyAppToken,
	)
	return err
}

func (d *Database) GetMessageByID(id string) (*LinkBMessage, error) {
	query := `
		SELECT id, topic, headline, body, urgency, meta, dedupe_key,
		       created_at, upstream_msg_id, upstream_trace, gotify_app_token
		FROM linkb_messages
		WHERE id = ?
	`
	var msg LinkBMessage
	err := d.db.QueryRow(query, id).Scan(
		&msg.ID, &msg.Topic, &msg.Headline, &msg.Body, &msg.Urgency, &msg.Meta,
		&msg.DedupeKey, &msg.CreatedAt, &msg.UpstreamMsgID, &msg.UpstreamTrace,
		&msg.GotifyAppToken,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &msg, nil
}

func (d *Database) GetMessageByDedupeKey(topic, dedupeKey string) (*LinkBMessage, error) {
	if dedupeKey == "" {
		return nil, nil
	}

	query := `
		SELECT id, topic, headline, body, urgency, meta, dedupe_key,
		       created_at, upstream_msg_id, upstream_trace, gotify_app_token
		FROM linkb_messages
		WHERE topic = ? AND dedupe_key = ?
	`
	var msg LinkBMessage
	err := d.db.QueryRow(query, topic, dedupeKey).Scan(
		&msg.ID, &msg.Topic, &msg.Headline, &msg.Body, &msg.Urgency, &msg.Meta,
		&msg.DedupeKey, &msg.CreatedAt, &msg.UpstreamMsgID, &msg.UpstreamTrace,
		&msg.GotifyAppToken,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &msg, nil
}

func (d *Database) Close() error {
	return d.db.Close()
}
