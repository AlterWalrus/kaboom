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
	// inner layers. Each use case receives only the repository contracts it
	// actually uses.
	boardRepo := mysql.NewBoardRepository(db)
	stageRepo := mysql.NewStageRepository(db)
	taskRepo := mysql.NewTaskRepository(db)
	labelRepo := mysql.NewLabelRepository(db)
	userRepo := mysql.NewUserRepository(db)
	priorityRepo := mysql.NewPriorityRepository(db)
	historyRepo := mysql.NewHistoryRepository(db)
	metricsRepo := mysql.NewMetricsRepository(db)

	boards := handlers.NewBoards(
		application.NewListBoards(boardRepo),
		application.NewGetBoard(boardRepo),
		application.NewCreateBoard(boardRepo),
		application.NewUpdateBoard(boardRepo),
		application.NewDeleteBoard(boardRepo),
	)
	stages := handlers.NewStages(
		application.NewCreateStage(stageRepo),
		application.NewUpdateStage(stageRepo),
		application.NewDeleteStage(stageRepo),
		application.NewReorderStages(boardRepo, stageRepo),
	)
	tasks := handlers.NewTasks(
		application.NewCreateTask(stageRepo, taskRepo, priorityRepo, userRepo),
		application.NewGetTask(taskRepo),
		application.NewUpdateTask(taskRepo, priorityRepo, userRepo),
		application.NewMoveTask(taskRepo),
		application.NewReplaceTaskLabels(taskRepo),
		application.NewDeleteTask(taskRepo),
	)
	history := handlers.NewHistory(
		application.NewListBoardMovements(historyRepo),
		application.NewListTaskMovements(historyRepo),
		application.NewListActivity(historyRepo),
	)
	metrics := handlers.NewMetrics(
		application.NewGetMetrics(metricsRepo),
	)
	priorities := handlers.NewPriorities(
		application.NewListPriorities(priorityRepo),
	)
	users := handlers.NewUsers(
		application.NewListUsers(userRepo),
	)
	tokenService := security.NewTokenService(cfg.JWTSecret)
	hasher := security.NewBcryptHasher()

	auth := handlers.NewAuth(
		application.NewGetCurrentUser(userRepo),
		application.NewRegisterUser(userRepo, tokenService, hasher),
		application.NewLoginUser(userRepo, tokenService, hasher),
	)
	labels := handlers.NewLabels(
		application.NewCreateLabel(labelRepo),
		application.NewUpdateLabel(labelRepo),
		application.NewDeleteLabel(labelRepo),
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
