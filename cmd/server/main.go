package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bevo/psim-core/config"
	"github.com/bevo/psim-core/internal/actionengine"
	"github.com/bevo/psim-core/internal/actionpolicy"
	"github.com/bevo/psim-core/internal/activity"
	"github.com/bevo/psim-core/internal/adapter"
	"github.com/bevo/psim-core/internal/alarm"
	"github.com/bevo/psim-core/internal/api"
	"github.com/bevo/psim-core/internal/artifact"
	"github.com/bevo/psim-core/internal/assignee"
	"github.com/bevo/psim-core/internal/authclient"
	"github.com/bevo/psim-core/internal/binding"
	psimconfig "github.com/bevo/psim-core/internal/config"
	"github.com/bevo/psim-core/internal/contact"
	"github.com/bevo/psim-core/internal/db"
	"github.com/bevo/psim-core/internal/device"
	"github.com/bevo/psim-core/internal/entity"
	"github.com/bevo/psim-core/internal/event"
	"github.com/bevo/psim-core/internal/eventrule"
	"github.com/bevo/psim-core/internal/incident"
	psimnats "github.com/bevo/psim-core/internal/nats"
	"github.com/bevo/psim-core/internal/plan"
	"github.com/bevo/psim-core/internal/scheduler"
	"github.com/bevo/psim-core/internal/ws"
	"github.com/nats-io/nats.go"
)

func main() {
	cfg := config.Load()

	slog.Info("psim-core starting",
		"port", cfg.Port,
		"db", cfg.DatabaseURL[:40]+"...",
		"nats", cfg.NatsURL,
	)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	slog.Info("database connected")

	var nc *nats.Conn
	nc, err = nats.Connect(cfg.NatsURL)
	if err != nil {
		slog.Warn("NATS connection failed — running without messaging", "error", err)
	} else {
		defer nc.Drain()
		slog.Info("NATS connected", "url", cfg.NatsURL)
	}

	hub := ws.NewHub()

	activityStore := activity.NewStore(pool)
	configStore   := psimconfig.NewStore(pool)

	// --- Event-Driven Action Framework ---
	entityStore      := entity.NewStore(pool)
	bindingResolver  := binding.NewResolver(pool, entityStore)
	policyStore      := actionpolicy.NewStore(pool)
	artifactStore    := artifact.NewStore(pool)

	adapterRegistry := adapter.NewRegistry()
	adapterRegistry.Register(adapter.NewDeviceHubAdapter(cfg.DeviceHubURL))
	adapterRegistry.Register(adapter.NewWebhookAdapter())
	adapterRegistry.Register(adapter.NewNoteAdapter())

	actionEngine := actionengine.New(pool, policyStore, adapterRegistry, artifactStore)

	// Subscribe to device-hub command results via NATS
	natsSub := psimnats.NewSubscriber(nc, pool, artifactStore)
	if err := natsSub.Start(); err != nil {
		slog.Warn("NATS command result subscriber failed", "error", err)
	}

	handlers := &api.Handlers{
		Events:     event.NewStore(pool),
		Incidents:  incident.NewStore(pool),
		Devices:    device.NewStore(pool),
		Alarms:     alarm.NewStore(pool),
		Configs:    configStore,
		EventRules: eventrule.NewStore(pool),
		Contacts:     contact.NewStore(pool),
		Plans:        plan.NewStore(pool),
		PlanTriggers: plan.NewTriggerStore(pool),
		Activities: activityStore,
		Assignees:  assignee.NewStore(pool),
		AuthClient: authclient.New(
			cfg.AuthServiceURL, cfg.AuthAppCode,
			"admin", "Admin123!", // read-only admin for user lookup
		),
		Hub:            hub,
		NC:             nc,
		Cfg:            cfg,
		Entities:       entityStore,
		BindingResolver: bindingResolver,
		PolicyStore:    policyStore,
		ActionEngine:   actionEngine,
		Artifacts:      artifactStore,
	}

	eventSub := psimnats.NewEventSubscriber(nc, handlers)
	if err := eventSub.Start(); err != nil {
		slog.Warn("NATS event ingest subscriber failed", "error", err)
	}

	// Start background scheduler (neglected incidents, future: auto-close)
	sched := scheduler.New(pool, configStore, activityStore, hub)
	sched.Start()
	defer sched.Stop()

	router := api.NewRouter(handlers, hub, cfg.CorsOrigins)

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("psim-core listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	fmt.Printf(`
  ┌─────────────────────────────────────────┐
  │  PSIM Core — Security Platform Backend  │
  │                                         │
  │  API:    http://localhost:%s          │
  │  WS:     ws://localhost:%s/ws         │
  │  Health: http://localhost:%s/health   │
  └─────────────────────────────────────────┘
`, cfg.Port, cfg.Port, cfg.Port)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down...")
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	srv.Shutdown(shutCtx)
	slog.Info("psim-core stopped")
}
