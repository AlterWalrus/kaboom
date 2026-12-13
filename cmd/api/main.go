package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kanban-dashboard/internal/application"
	"kanban-dashboard/internal/infrastructure/config"
	"kanban-dashboard/internal/infrastructure/persistence/mysql"
	"kanban-dashboard/internal/infrastructure/security"
	apihttp "kanban-dashboard/internal/interfaces/http"
	"kanban-dashboard/internal/interfaces/http/handlers"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("api: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("connecting to mysql at %s:%s/%s", cfg.DB.Host, cfg.DB.Port, cfg.DB.Name)
	db, err := mysql.Connect(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer db.Close()
	log.Print("mysql connection ready")

	// Composition root: implementations are chosen here, never inside the
	// inner layers.
	boardRepository := mysql.NewBoardRepository(db)

	boards := handlers.NewBoards(
		application.NewListBoards(boardRepository),
		application.NewGetBoard(boardRepository),
		application.NewCreateBoard(boardRepository),
		application.NewUpdateBoard(boardRepository),
		application.NewDeleteBoard(boardRepository),
	)
	stages := handlers.NewStages(
		application.NewCreateStage(boardRepository),
		application.NewUpdateStage(boardRepository),
		application.NewDeleteStage(boardRepository),
		application.NewReorderStages(boardRepository),
	)
	tasks := handlers.NewTasks(
		application.NewCreateTask(boardRepository),
		application.NewGetTask(boardRepository),
		application.NewUpdateTask(boardRepository),
		application.NewMoveTask(boardRepository),
		application.NewReplaceTaskLabels(boardRepository),
		application.NewDeleteTask(boardRepository),
	)
	history := handlers.NewHistory(
		application.NewListBoardMovements(boardRepository),
		application.NewListTaskMovements(boardRepository),
		application.NewListActivity(boardRepository),
	)
	metrics := handlers.NewMetrics(
		application.NewGetMetrics(boardRepository),
	)
	priorities := handlers.NewPriorities(
		application.NewListPriorities(boardRepository),
	)
	users := handlers.NewUsers(
		application.NewListUsers(boardRepository),
	)
	tokenService := security.NewTokenService(cfg.JWTSecret)
	hasher := security.NewBcryptHasher()

	auth := handlers.NewAuth(
		application.NewGetCurrentUser(boardRepository),
		application.NewRegisterUser(boardRepository, tokenService, hasher),
		application.NewLoginUser(boardRepository, tokenService, hasher),
	)
	labels := handlers.NewLabels(
		application.NewCreateLabel(boardRepository),
		application.NewUpdateLabel(boardRepository),
		application.NewDeleteLabel(boardRepository),
	)

	hub := apihttp.NewHub()
	boards.SetNotifier(hub)
	stages.SetNotifier(hub)
	tasks.SetNotifier(hub)
	labels.SetNotifier(hub)

	srv := &http.Server{
		Addr: ":" + cfg.AppPort,
		Handler: apihttp.NewRouter(apihttp.Dependencies{
			DB:         db,
			Boards:     boards,
			Stages:     stages,
			Tasks:      tasks,
			History:    history,
			Metrics:    metrics,
			Priorities: priorities,
			Users:      users,
			Auth:       auth,
			Labels:     labels,
			Hub:        hub,
			Tokens:     tokenService,
			Origin:     cfg.CORSOrigin,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("listening on %s", srv.Addr)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Print("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}

	return nil
}
