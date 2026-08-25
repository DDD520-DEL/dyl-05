// Command configd runs the distributed config center service.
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

	"github.com/dyl-05/configc/internal/api"
	"github.com/dyl-05/configc/internal/audit"
	"github.com/dyl-05/configc/internal/cache"
	"github.com/dyl-05/configc/internal/clock"
	"github.com/dyl-05/configc/internal/config"
	"github.com/dyl-05/configc/internal/hub"
	"github.com/dyl-05/configc/internal/idgen"
	"github.com/dyl-05/configc/internal/metrics"
	"github.com/dyl-05/configc/internal/model"
	"github.com/dyl-05/configc/internal/retention"
	"github.com/dyl-05/configc/internal/store"
	"github.com/dyl-05/configc/internal/version"
)

func main() {
	cfg := config.Default()
	wall := clock.Wall{}
	gen := &idgen.Generator{}
	metric := metrics.New()
	st := store.NewConfigStore(wall)
	h := hub.NewHub(wall, gen, metric, cfg.HeartbeatWindow)
	c := cache.New()
	alog := audit.NewLog(2000)
	vm := version.NewManager(st, h, c, wall, gen, metric, alog, "configd")
	ret := retention.New(st, wall, cfg.RetentionKeep)
	handler := api.NewHandler(st, h, c, vm, alog, wall, gen, cfg, metric, "configd")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		ticker := time.NewTicker(cfg.TickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				for _, id := range h.Offline(wall.Now(), cfg.HeartbeatWindow) {
					_ = h.Remove(id)
				}
				h.RequeueExpired(30*time.Second, 3)
				ret.PurgeAll()
			}
		}
	}()

	st.Save(&model.ConfigItem{ID: gen.Next("cfg"), Name: "app.env", Kind: "text", Value: "prod", State: model.StateDraft})
	_, _ = vm.Publish("app.env", "prod", "bootstrap")
	h.Subscribe("app.env", "demo-client", "localhost:18095")

	srv := &http.Server{
		Addr:    cfg.Addr,
		Handler: api.Routes(handler),
	}
	go func() {
		log.Printf("configd listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	fmt.Println("configd stopped")
}
