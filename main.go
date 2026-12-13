package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nicklibrary/internal/config"
	"nicklibrary/internal/db"
	"nicklibrary/internal/handlers"
	"nicklibrary/internal/storage"
)

func main() {
	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer pool.Close()

	if err := db.InitializeDatabase(ctx, pool, "init.sql"); err != nil {
		log.Fatalf("database initialization failed: %v", err)
	}

	var fileStore storage.FileStorage
	if cfg.MinIOEnabled {
		for attempt := 1; attempt <= 5; attempt++ {
			fileStore, err = storage.NewMinIO(
				ctx,
				cfg.MinIOEndpoint,
				cfg.MinIOAccessKey,
				cfg.MinIOSecretKey,
				cfg.MinIOBucket,
				cfg.MinIOUseSSL,
			)
			if err == nil {
				break
			}
			log.Printf("MinIO init attempt %d/5 failed: %v", attempt, err)
			time.Sleep(2 * time.Second)
		}
		if err != nil {
			log.Fatalf("MinIO initialization failed: %v", err)
		}
		log.Printf("MinIO connected (endpoint=%s, bucket=%s).", cfg.MinIOEndpoint, cfg.MinIOBucket)
	} else {
		fileStore, err = storage.NewLocalStorage("files")
		if err != nil {
			log.Fatalf("local storage initialization failed: %v", err)
		}
		log.Println("MinIO disabled (MINIO_ENABLED=false); saving files to ./files.")
	}

	if err := db.SeedDatabase(ctx, pool, fileStore, cfg.AdminUsername, cfg.AdminPassword, cfg.AdminName); err != nil {
		log.Fatalf("database seeding failed: %v", err)
	}
	log.Println("Supabase/PostgreSQL connected, initialized, and seeded.")

	app, err := handlers.NewApp(pool, fileStore, cfg.SecretKey, "templates")
	if err != nil {
		log.Fatalf("failed to initialize app: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", app.Index)
	mux.HandleFunc("/register", app.Register)
	mux.HandleFunc("/login", app.Login)
	mux.HandleFunc("/logout", app.Logout)

	mux.HandleFunc("/categories", app.ListCategories)
	mux.HandleFunc("/category/create", app.CreateCategory)
	mux.HandleFunc("/category/edit/{id}", app.EditCategory)
	mux.HandleFunc("/category/delete/{id}", app.DeleteCategory)
	mux.HandleFunc("/category/view/{id}", app.ViewCategory)

	mux.HandleFunc("/books", app.ListBooks)
	mux.HandleFunc("/book/create", app.CreateBook)
	mux.HandleFunc("/book/edit/{id}", app.EditBook)
	mux.HandleFunc("/book/delete/{id}", app.DeleteBook)
	mux.HandleFunc("/book/view/{id}", app.ViewBook)
	mux.HandleFunc("/book/view/detail/{id}", app.ViewBookDetail)

	mux.HandleFunc("/user", app.UserManage)
	mux.HandleFunc("/user/edit/{id}", app.EditUser)
	mux.HandleFunc("/user/delete/{id}", app.DeleteUser)

	addr := fmt.Sprintf("%s:%s", cfg.Host, cfg.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("NickLibrary Go server listening on http://%s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("server shutdown error: %v", err)
	}
}
