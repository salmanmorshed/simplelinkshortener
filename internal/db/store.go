package db

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	_ "github.com/jackc/pgx/stdlib"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/salmanmorshed/simplelinkshortener/internal/cfg"
)

type Store interface {
	CreateUser(ctx context.Context, username string, passwordHash string) (*User, error)
	RetrieveAllUsers(ctx context.Context) ([]*User, error)
	RetrieveUser(ctx context.Context, username string) (*User, error)
	UpdateUsername(ctx context.Context, id int64, newUsername string) error
	UpdatePassword(ctx context.Context, id int64, newPasswordHash string) error
	UpdateAdminStatus(ctx context.Context, id int64, isAdmin bool) error
	DeleteUser(ctx context.Context, id int64) error

	CreateLink(ctx context.Context, url string, userId int64) (*Link, error)
	RetrieveLink(ctx context.Context, id int64, bumpVisit bool) (*Link, error)
	IncrementVisits(ctx context.Context, deltas map[int64]int64) error
	DeleteLink(ctx context.Context, id int64) error
	RetrieveLinksForUser(ctx context.Context, userId int64, limit int64, offset int64) (int64, []*Link, error)

	CreateToken(ctx context.Context, token string, userId int64) (*Token, error)
	RetrieveAllTokens(ctx context.Context, userId int64) ([]*Token, error)
	DeleteTokens(ctx context.Context, tokens []string) error
	RetrieveUserByToken(ctx context.Context, token string) (*User, error)

	Close() error
}

func NewStore(conf *cfg.Config) (Store, error) {
	if conf.Database.Type == "postgresql" {
		dsnURL := url.URL{
			Scheme: conf.Database.Type,
			User:   url.UserPassword(conf.Database.Username, conf.Database.Password),
			Host:   net.JoinHostPort(conf.Database.Host, strconv.Itoa(int(conf.Database.Port))),
			Path:   "/" + conf.Database.Name,
		}

		args := url.Values{}
		for k, v := range conf.Database.ExtraArgs {
			args.Set(k, v)
		}
		dsnURL.RawQuery = args.Encode()

		db, err := sqlx.Connect("pgx", dsnURL.String())
		if err != nil {
			return nil, fmt.Errorf("failed to connect to postgresql: %w", err)
		}
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(5)
		db.SetConnMaxLifetime(30 * time.Minute)

		db.MustExec(postgresSchema)

		return &StoreImpl{db}, nil
	}

	if conf.Database.Type == "sqlite3" {
		args := url.Values{}
		for k, v := range conf.Database.ExtraArgs {
			args.Set(k, v)
		}

		sqliteURL := url.URL{
			Scheme:   "file",
			Opaque:   (&url.URL{Path: conf.Database.Name}).EscapedPath(),
			RawQuery: args.Encode(),
		}

		db, err := sqlx.Connect("sqlite3", sqliteURL.String())
		if err != nil {
			return nil, fmt.Errorf("failed to connect to sqlite3: %w", err)
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		db.SetConnMaxLifetime(0)

		db.MustExec(sqliteSchema)

		return &StoreImpl{db}, nil
	}

	return nil, fmt.Errorf("unsupported database type '%s'", conf.Database.Type)
}
