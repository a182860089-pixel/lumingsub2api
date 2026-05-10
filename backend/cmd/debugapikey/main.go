package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	_ "github.com/lib/pq"
)

func main() {
	key := os.Getenv("TEST_API_KEY")
	if key == "" {
		log.Fatal("TEST_API_KEY is required")
	}

	cfg := &config.Config{}
	cfg.Database.Host = os.Getenv("DATABASE_HOST")
	cfg.Database.Port = mustInt(os.Getenv("DATABASE_PORT"), 5432)
	cfg.Database.User = os.Getenv("DATABASE_USER")
	cfg.Database.Password = os.Getenv("DATABASE_PASSWORD")
	cfg.Database.DBName = os.Getenv("DATABASE_DBNAME")
	cfg.Database.SSLMode = os.Getenv("DATABASE_SSLMODE")

	client, err := dbent.Open("postgres", cfg.Database.DSN())
	if err != nil {
		log.Fatalf("open ent client: %v", err)
	}
	defer client.Close()

	sqlDB, err := sql.Open("postgres", cfg.Database.DSN())
	if err != nil {
		log.Fatalf("open sql db: %v", err)
	}
	defer sqlDB.Close()

	repo := repository.NewAPIKeyRepository(client, sqlDB)
	ctx := context.Background()

	apiKey, err := repo.GetByKeyForAuth(ctx, key)
	fmt.Printf("repo.GetByKeyForAuth err=%v\n", err)
	if apiKey != nil {
		fmt.Printf("repo result: id=%d status=%s userID=%d groupID=%v userNil=%v groupNil=%v\n",
			apiKey.ID, apiKey.Status, apiKey.UserID, apiKey.GroupID, apiKey.User == nil, apiKey.Group == nil)
		if apiKey.User != nil {
			fmt.Printf("repo user: id=%d status=%s role=%s balance=%.2f\n", apiKey.User.ID, apiKey.User.Status, apiKey.User.Role, apiKey.User.Balance)
		}
		if apiKey.Group != nil {
			fmt.Printf("repo group: id=%d platform=%s status=%s allow_messages_dispatch=%v\n",
				apiKey.Group.ID, apiKey.Group.Platform, apiKey.Group.Status, apiKey.Group.AllowMessagesDispatch)
		}
	}

	apiSvc := service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg)
	got, err := apiSvc.GetByKey(ctx, key)
	fmt.Printf("service.GetByKey err=%v\n", err)
	if got != nil {
		fmt.Printf("service result: id=%d status=%s userNil=%v groupNil=%v\n", got.ID, got.Status, got.User == nil, got.Group == nil)
	}
}

func mustInt(v string, fallback int) int {
	if v == "" {
		return fallback
	}
	var n int
	_, err := fmt.Sscanf(v, "%d", &n)
	if err != nil {
		return fallback
	}
	return n
}
