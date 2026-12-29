package db

import (
	"context"
	"database/sql"
	"fmt"
)

// ChangeCounter reports whether the SQLite file changed since the last
// question, through PRAGMA data_version (#2655). It keeps one connection out
// of the pool for that question. The connection must never write: SQLite
// only advances data_version for commits of OTHER connections, so a write on
// this connection would be invisible to it. Keeping it read-only covers every
// write path in the app without a list of write places that could be
// forgotten.
type ChangeCounter struct {
	conn *sql.Conn
}

// WatchChanges takes one connection out of sqlDB's pool and returns a
// ChangeCounter asking it for its data_version. The connection is given back
// when ctx ends (context.AfterFunc), so closing the database at shutdown
// still closes every connection and SQLite can fold the WAL file back.
// sqlDB should have one connection more than its usual pool size for this
// (see Open).
func WatchChanges(ctx context.Context, sqlDB *sql.DB) (*ChangeCounter, error) {
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("db: checking out change counter connection: %w", err)
	}
	c := &ChangeCounter{conn: conn}
	context.AfterFunc(ctx, func() {
		conn.Close()
	})
	return c, nil
}

// Version runs PRAGMA data_version on the watched connection. It changes
// after any other connection committed to the database file. After the
// context WatchChanges was given has ended, Version returns an error.
func (c *ChangeCounter) Version() (int64, error) {
	var v int64
	if err := c.conn.QueryRowContext(context.Background(), `PRAGMA data_version`).Scan(&v); err != nil {
		return 0, fmt.Errorf("db: reading data_version: %w", err)
	}
	return v, nil
}
