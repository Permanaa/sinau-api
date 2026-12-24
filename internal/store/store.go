package store

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/permanaa/sinau-api/internal/auth"
)

type Stores struct {
	Users               *UserStore
	GoogleRefreshTokens *GoogleRefreshTokenStore
	RefreshTokens       *RefreshTokenStore
	Summaries           *SummaryStore
	Flashcards          *FlashcardStore
}

func NewStores(pool *pgxpool.Pool, cipher *auth.Cipher) *Stores {
	return &Stores{
		Users:               NewUserStore(pool),
		GoogleRefreshTokens: NewGoogleRefreshTokenStore(pool, cipher),
		RefreshTokens:       NewRefreshTokenStore(pool),
		Summaries:           NewSummaryStore(pool),
		Flashcards:          NewFlashcardStore(pool),
	}
}
