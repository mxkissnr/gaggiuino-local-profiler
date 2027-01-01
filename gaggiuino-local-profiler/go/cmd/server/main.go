// Command server is the HTTP bootstrap: it wires internal/db, internal/auth,
// internal/ratelimit, internal/sse, internal/shots, internal/library,
// internal/machines, internal/orders, internal/maintenance, internal/backup,
// internal/ha, and internal/system together into a real net/http server; the
// handler chain below documents the middleware order.
//
// Every REST domain package now exists and is registered: GET /api/events,
// /shots.json + /api/shots/*, /api/library/*, the machine-registry +
// machine-control + machine-profile domain, /api/orders/*,
// /api/maintenance/*, GET/POST /api/backup + POST /api/restore, and
// internal/system's GET /api/machine/status, GET /api/live/data,
// GET/POST /api/preheat*, GET /api/version, POST /api/demo/{seed,end} plus
// the background polling loop that backs them. A handful of system routes
// remain unrouted by design — see go/internal/system/doc.go's "Scope"
// section for exactly which and why (none of them are depended on by
// anything shipped). #977: this binary is now the repo-root Dockerfile's own
// CMD (glp-server) — it is the sole shipping entrypoint for every real
// install as of this cutover; the legacy server is no longer built or run in
// the production image.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	// The runtime image ships no time-zone database and the server embeds none, so
	// time.Local would stay UTC even though Home Assistant passes the configured
	// TZ through Supervisor; without this import every local-day rule (the stored
	// bean age, the achievement streaks, the share card date) runs on UTC days (#2025).
	_ "time/tzdata"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/achievements"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/analytics"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/auth"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/backup"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/config"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/db"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/debug"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/ha"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/img"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/importer"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/ingest"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/logbuf"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machinebackups"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/maintenance"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/mcp"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/mqtt"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/orders"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/perfstats"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/ratelimit"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/sse"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/system"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/uiprefs"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/webapp"
)

// timeZoneLine is the startup log line naming the time zone every local-day
// rule runs in (#2274): achievements, the statistics weeks, bean age and the
// share card all read time.Local, which Go sets from TZ. Home Assistant passes
// its configured zone; a standalone container needs TZ set. An unset, empty or
// unknown TZ silently means UTC, so the line shows the zone actually in effect
// next to the raw TZ value.
func timeZoneLine(tz string, now time.Time) string {
	return fmt.Sprintf("local time zone: %s (TZ=%q)", now.Format("MST -07:00"), tz)
}

// defaultPort is the port the add-on exposes (8099), confirmed against
// config.yaml's exposed add-on port. Overridable via GLP_PORT for local/dev
// runs of this binary outside the add-on container, same pattern as
// dbPath/tokenPath below.
const defaultPort = "8099"

// shutdownTimeout bounds how long main() waits for in-flight requests to
// drain during a graceful shutdown (SIGTERM/SIGINT) before giving up and
// returning anyway -- docker stop's own default grace period before SIGKILL
// is 10s, so this stays under that.
const shutdownTimeout = 8 * time.Second

// backgroundStopTimeout bounds the wait for background syncs after that drain;
// both together stay below Docker's 10s grace period.
const backgroundStopTimeout = 1500 * time.Millisecond

// appConfig is the resolved runtime configuration buildApp needs — every
// field is an env-var read in production (configFromEnv) and an explicit
// value in tests (cmd/server's smoke test).
type appConfig struct {
	// allowedHosts are extra exact Host names the app will answer for, beyond
	// the always-allowed IP literals, localhost, single-label names and
	// .local names — from options.json's allowed_hosts plus
	// GLP_ALLOWED_HOSTS. #1430.
	allowedHosts []string
	dbPath       string
	tokenPath    string
	// kioskKeyPath is the guest kiosk's orders-only key (#1731). Empty means
	// "next to the API token file", which is what production resolves to.
	kioskKeyPath    string
	port            string
	rateLimitWindow time.Duration
	rateLimitMax    int
	// logs is the in-memory ring of the app's own recent log output that
	// main() tees stderr into, handed to the MCP get_diagnostics tool. Nil in
	// tests that build appConfig directly, which the tool tolerates.
	logs mcp.LogSource
}

func configFromEnv() appConfig {
	return appConfig{
		dbPath:          getEnv("GLP_DB_PATH", db.DefaultPath),
		tokenPath:       getEnv("GLP_TOKEN_FILE", auth.DefaultTokenFile),
		kioskKeyPath:    os.Getenv("GLP_KIOSK_KEY_FILE"),
		port:            getEnv("GLP_PORT", defaultPort),
		rateLimitWindow: time.Duration(getEnvNumber("GLP_RATE_LIMIT_WINDOW_MS", float64(ratelimit.DefaultWindow/time.Millisecond), 1)) * time.Millisecond,
		rateLimitMax:    int(getEnvNumber("GLP_RATE_LIMIT_MAX", float64(ratelimit.DefaultMax), 1)),
		allowedHosts:    auth.ParseAllowedHosts(config.Options().AllowedHosts + " " + os.Getenv("GLP_ALLOWED_HOSTS")),
	}
}

func main() {
	// Keep the app's own recent output in memory for the get_diagnostics MCP
	// developer tool while writing every line to stderr exactly as before.
	logs := logbuf.New(500)
	log.SetOutput(io.MultiWriter(os.Stderr, logs))

	log.Print(timeZoneLine(os.Getenv("TZ"), time.Now()))

	cfg := configFromEnv()
	cfg.logs = logs

	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()

	handler, sqlDB, waitBackground, err := buildApp(baseCtx, cfg)
	if err != nil {
		cancelBase()
		log.Fatal(err)
	}
	// cancelBase ends the background work (normally already done when the stop
	// signal arrived), and the database closes last.
	defer func() {
		cancelBase()
		if !waitUpTo(backgroundStopTimeout, waitBackground) {
			log.Print("background work still running at shutdown, closing the database anyway")
		}
		sqlDB.Close()
	}()

	addr := ":" + cfg.port
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listening on %s: %v", addr, err)
	}

	// #1848: on Supervisor installs, announce the app to Home Assistant so the
	// GLP integration is offered without typing a URL; the announcement is
	// withdrawn when baseCtx is cancelled at shutdown. A no-op elsewhere.
	port, _ := strconv.Atoi(cfg.port)
	hostname, _ := os.Hostname()
	discoveryDone := ha.NewClientFromEnv().StartSupervisorDiscovery(baseCtx, hostname, port)

	// ReadHeaderTimeout stops a slowloris client that dribbles headers forever;
	// IdleTimeout reaps idle keep-alive connections. ReadTimeout/WriteTimeout are
	// deliberately unset so large backup uploads and the SSE streams can run long.
	//
	// BaseContext derives every request's context from baseCtx, so cancelling
	// baseCtx on shutdown unblocks long-lived handlers — the SSE stream selects
	// on r.Context().Done() — that would otherwise hold the drain open until
	// shutdownTimeout.
	srv := &http.Server{
		Handler:           handler,
		BaseContext:       func(net.Listener) context.Context { return baseCtx },
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Graceful shutdown: docker stop sends SIGTERM to this process directly
	// (docker-entrypoint.sh execs it via su-exec, so there's no intermediate
	// shell to relay the signal) and waits a grace period before SIGKILL.
	// serveUntilStopped drains in-flight requests on that signal and returns
	// only once the drain has finished, so the deferred cancelBase() and
	// sqlDB.Close() above run after the last request has been served — not, as
	// returning on Serve's own http.ErrServerClosed would, while requests are
	// still draining.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	log.Printf("GLP Go server listening on port %s", cfg.port)
	if err := serveUntilStopped(srv, tcpNoDelayListener{ln}, sigCh, cancelBase); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
	// The withdraw DELETE is bounded by ha's withdrawTimeout and must finish
	// before the process exits, or the announcement outlives the app.
	<-discoveryDone
}

// serveUntilStopped serves srv on ln and, when a signal arrives on stop,
// cancels baseCancel and calls srv.Shutdown with a shutdownTimeout deadline. It
// returns only after Serve has returned AND that Shutdown has completed, so the
// caller's deferred DB close runs after every in-flight request has finished.
// That wait is the whole point: srv.Serve returns http.ErrServerClosed the
// instant Shutdown begins, well before the drain finishes.
func serveUntilStopped(srv *http.Server, ln net.Listener, stop <-chan os.Signal, baseCancel context.CancelFunc) error {
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		sig := <-stop
		log.Printf("received %s, shutting down gracefully", sig)
		// Cancel the base context so long-lived handlers (notably the SSE
		// stream, which selects on r.Context().Done()) end immediately rather
		// than holding Shutdown open until the deadline.
		baseCancel()
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("graceful shutdown did not complete cleanly: %v", err)
		}
	}()

	err := srv.Serve(ln)
	// ErrServerClosed means Shutdown (or Close) began; wait for the drain to
	// finish before returning. Any other error is fatal to the listener and the
	// goroutine is still blocked on stop, so returning straight away is correct.
	if err == http.ErrServerClosed {
		<-shutdownDone
	}
	return err
}

// waitUpTo runs wait and reports whether it returned within limit.
func waitUpTo(limit time.Duration, wait func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		wait()
	}()
	select {
	case <-done:
		return true
	case <-time.After(limit):
		return false
	}
}

// onMux lets tests inspect the fully-registered mux (openapi_routes_test.go).
var onMux func(*http.ServeMux)

// buildApp wires every internal/* domain into the full net/http handler
// chain. Extracted from main() so cmd/server's HA-ingress smoke test can
// exercise the real middleware stack + real handlers end to end. Cancelling
// ctx stops the background work; the returned func waits until the poller has
// ended. The returned *sql.DB is the caller's to Close, after that wait.
func buildApp(ctx context.Context, cfg appConfig) (http.Handler, *sql.DB, func(), error) {
	dbPath := cfg.dbPath
	tokenPath := cfg.tokenPath
	rateLimitWindow := cfg.rateLimitWindow
	rateLimitMax := cfg.rateLimitMax

	sqlDB, err := db.Open(dbPath)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("opening database at %s: %w", dbPath, err)
	}

	changesCounter, err := db.WatchChanges(ctx, sqlDB)
	if err != nil {
		sqlDB.Close()
		return nil, nil, nil, fmt.Errorf("watching database changes: %w", err)
	}

	token, err := auth.LoadOrCreateToken(tokenPath)
	if err != nil {
		sqlDB.Close()
		return nil, nil, nil, fmt.Errorf("loading API token from %s: %w", tokenPath, err)
	}

	// #1731: the kiosk key is generated lazily, so loading it writes nothing
	// until a kiosk actually asks for one.
	kioskKeyPath := cfg.kioskKeyPath
	if kioskKeyPath == "" {
		kioskKeyPath = auth.KioskKeyFileFor(tokenPath)
	}
	kioskKey, err := auth.LoadKioskKeyStore(kioskKeyPath)
	if err != nil {
		sqlDB.Close()
		return nil, nil, nil, fmt.Errorf("loading kiosk key from %s: %w", kioskKeyPath, err)
	}

	hub := sse.NewHub()
	// #1539: publish one data-changed event after every successful write, driven
	// by the dataRoutes table in datachanged.go.
	changes := sse.NewDataChanges(hub, dataKinds)
	sseHandler := &sse.Handler{Hub: hub}
	// Prime is wired below, once poller exists: it primes a newly-connected
	// client with the current preheat-update/live-snapshot snapshot
	// (buildPreheatResponse()/buildLiveDataResponse(), both synchronous reads)
	// before subscribing it to the Hub. The sync-progress priming loop has no
	// equivalent yet (state.syncProgress isn't implemented — see
	// internal/system/doc.go).

	mux := http.NewServeMux()
	mux.Handle("/api/events", sseHandler)
	// #1626: the short-lived ?ticket= a client puts in the /api/events URL
	// instead of the API token (see auth.RequireToken).
	sseTickets := auth.NewTicketStore()
	mux.Handle("POST /api/events/ticket", auth.TicketHandler(sseTickets))

	shotsRepo := shots.NewRepository(sqlDB)
	shotsHandlers := shots.NewHandlers(shotsRepo)
	shotsHandlers.RegisterRoutes(mux)

	libRepo := library.NewRepository(sqlDB)
	// #1198: server-side scoring resolves each shot's own library bean
	// (beanId-first, coffee-name fallback) so the list, share card and API
	// agree with what the achievement badges assume. internal/shots can't
	// import internal/library (library imports shots), so the lookup is
	// injected here; without it scoring keeps the generic fixed bands.
	shots.SetBeanSource(func() (func(shots.Shot) *shots.Bean, error) {
		lib, err := libRepo.GetLibrary()
		if err != nil {
			return nil, err
		}
		beans := lib.Beans
		return func(s shots.Shot) *shots.Bean {
			return library.ScoreBean(s, beans)
		}, nil
	})
	// #2025: the stored bean age comes from the shared definition in
	// internal/library, derived here on every annotation save so the MCP
	// annotate_shot tool and Home Assistant's assistant store what the browser
	// stores. Same import-cycle injection as the bean source above; a library
	// read error leaves the merged annotation's own value alone.
	shots.SetBeanAgeSource(beanAgeLoader(libRepo))
	// #2100: annotations saved before the shared rule hold the old age; re-derive
	// them once, gated by a kv flag like the image migration below.
	recomputeStoredBeanAgesOnce(sqlDB, shotsRepo, beanAgeLoader(libRepo))
	// #2481: the served shot bean age is the stored one; keep it in step with
	// every later library edit.
	startBeanAgeRefresher(hub, changes, shotsRepo, beanAgeLoader(libRepo), beanAgeRefreshWait)
	// The shot defaults follow a renamed or deleted bean, basket and puck screen.
	shots.SetShotDefaultsResolver(func(defaults map[string]any) error {
		lib, err := libRepo.GetLibrary()
		if err != nil {
			return err
		}
		library.ResolveShotDefaults(lib, defaults)
		return nil
	})
	// #1961: same injection as the bean source above. A library read error
	// leaves the advice on its no-scale behaviour.
	shots.SetGrinderScaleSource(func(grinderID int64, grinder string) *grindscale.Scale {
		lib, err := libRepo.GetLibrary()
		if err != nil {
			return nil
		}
		return grindscale.ForGrinder(lib.Grinders, grinderID, grinder)
	})
	// #2311: the comparative grind advice compares settings on the grinder's
	// current zero point; same injection as the scale source above.
	shots.SetGrindNormalizerSource(func(grinderID int64, grinder string) func(float64, int64) float64 {
		lib, err := libRepo.GetLibrary()
		if err != nil {
			return nil
		}
		return library.GrindNormalizer(lib.Grinders, grinderID, grinder)
	})
	// #2328: an annotation stores its library grinder's id, derived from the
	// grinder name on every save; same injection as the sources above. The
	// start-up pass gives annotations saved before #2328 their grinder's id.
	shots.SetGrindersSource(func() ([]map[string]any, error) {
		lib, err := libRepo.GetLibrary()
		if err != nil {
			return nil, err
		}
		return lib.Grinders, nil
	})
	backfillGrinderIDs(libRepo, shotsRepo)
	// #2379: the same link for a bean's remembered grind settings and an old
	// shot-defaults grinder name; logged only, the next start retries.
	if err := library.LinkGrinderNames(libRepo, shotsRepo); err != nil {
		log.Printf("grinder ids: linking remembered grind settings and the default grinder, leaving the pass for the next start: %v", err)
	}
	// #2426: legacy non-ISO roast dates (DD.MM.YYYY) become YYYY-MM-DD once, so
	// the date inputs and every ISO reader see one shape.
	if n, err := library.NormalizeRoastDates(libRepo); err != nil {
		log.Printf("roast dates: normalising, leaving the pass for the next start: %v", err)
	} else if n > 0 {
		log.Printf("roast dates: rewrote %d legacy roast dates as YYYY-MM-DD", n)
	}
	// #1835: shared by the ui-prefs routes, the low-stock threshold read and
	// (#2388) the served bean freshness windows.
	uiprefsRepo := uiprefs.NewRepository(sqlDB)
	// #2417: the Settings freshness save writes through the ui-prefs handlers,
	// so it shares the lock of PUT /api/ui-prefs (routes registered below).
	uiprefsHandlers := uiprefs.NewHandlers(uiprefsRepo)
	libraryHandlers := library.NewHandlers(libRepo, shotsRepo)
	libraryHandlers.SetFreshnessPrefs(uiprefsRepo.Get)
	libraryHandlers.SetFreshnessSave(uiprefsHandlers.SetPref)
	libraryHandlers.RegisterRoutes(mux)

	// Statistics page figures, computed in Go (#2320).
	analytics.NewHandlers(analytics.NewService(shots.NewService(shotsRepo), libRepo).WithEnergy(shotsRepo).WithCache(changesCounter.Version)).
		WithGrindCombos(func(lib library.Library, beanID int64, beanName string) ([]library.GrindCombo, error) {
			return library.BestGrindCombos(lib, shotsRepo, beanID, beanName)
		}).
		WithBeans(func(lib library.Library) ([]library.Entity, error) {
			doseRows, err := shotsRepo.GetAnnotatedDoses()
			if err != nil {
				return nil, err
			}
			return library.DecorateBeans(lib.Beans, doseRows, library.FreshnessPrefs(uiprefsRepo.Get), time.Now()), nil
		}).
		RegisterRoutes(mux)

	// #961: one-time optimization of an already-populated image library —
	// downscale oversized JPEG/PNG photos, strip their metadata, and
	// generate thumbnails. Runs in the background (a large library is a lot
	// of decodes) and exactly once, gated by a kv flag; best-effort, keeps
	// the original bytes on any decode failure.
	httputil.SafeGo("main: image migration", func() {
		img.MigrateExisting(
			library.DefaultImageDir,
			func() (bool, error) { return db.GetKVBool(sqlDB, "images_optimized_v1") },
			func() error { return db.SetKVBool(sqlDB, "images_optimized_v1", true) },
			log.Printf,
		)
		// #1525: reclaim image files (and their thumbnails) no library entry
		// or existing shot refers to — leftovers from deleted entries, purged
		// shots and old renames. Runs after the migration so a photo it just
		// generated a thumbnail for is already referenced. A failed reference
		// lookup removes nothing.
		backup.CleanupOrphanedImages(library.DefaultImageDir, libRepo, shotsRepo, log.Printf)
	})

	// Wire the share-card renderer's two cross-domain lookups. Closures keep
	// internal/shots from importing internal/db or internal/library.
	shotsHandlers.SetCardDeps(
		func() string {
			id, err := db.EnsureInstallID(sqlDB)
			if err != nil || id == "" {
				return ""
			}
			return shots.InstallCodeFor(id)
		},
		func(coffeeName string) string { return library.ResolveBeanOriginCode(coffeeName, libRepo) },
	)

	// Fire-and-forget bean-region geocoding: library.CreateBean/UpdateBean
	// call library.GeocodeHook without waiting when a bean's region is
	// set/changed. Set here (nil in tests) to keep those functions'
	// signatures unchanged. #1580: the geocode runs after the create/update
	// response (and its route-table data-changed event) has already been
	// written; when it actually stored new coordinates, publish `library`
	// again with no src, so every open page — the writing one included —
	// picks up the new map position.
	geocoder := library.NewGeocoder(libRepo, system.Version())
	library.GeocodeHook = func(beanID int64, _, _ string) {
		if geocoder.GeocodeBean(context.Background(), beanID) {
			changes.Publish("library", "", "")
		}
	}

	// #1580: the bean photo download runs after POST /api/library/bean has
	// answered, so the route-table `library` event fires before the image
	// exists. When SetBeanImage has actually stored the extension, publish
	// `library-image` for that bean's cache key (bean:<id>) with no src, so
	// the creating page refreshes too — the same shape the
	// POST /api/library/bean/{id}/image route already produces.
	library.BeanImageHook = func(beanID int64) {
		changes.Publish("library-image", "bean:"+strconv.FormatInt(beanID, 10), "")
	}

	// The bean-import domain — GET /api/import/url plus GET/POST
	// /api/import/settings. beans is the loadLibrary().beans lookup the
	// duplicate-warning check needs, passed as a callback (not a library
	// import) the same way library.GeocodeHook is wired above.
	importerHandlers := importer.NewHandlers(importer.NewRepository(sqlDB), func() []map[string]any {
		lib, err := libRepo.GetLibrary()
		if err != nil {
			return nil
		}
		return lib.Beans
	})
	importerHandlers.RegisterRoutes(mux)

	registry := machines.NewRegistry(sqlDB)
	// The machine-traffic counter backs the get_perf_stats developer MCP tool.
	// Installed before any machine traffic starts — the poller below is the
	// first caller — so every outbound HTTP round trip and every WebSocket
	// message read is counted per machine host, and each host's HTTP traffic is
	// split into the idle and brewing buckets by the brew state it last reported.
	machineCounter := perfstats.NewMachineCounter()
	machines.SetMachineTrafficCounter(machineCounter)
	// Startup logRegistrySnapshot() (#714) — behind debug_logging (#977
	// follow-up), so it's a no-op unless that option is on. Nothing has
	// necessarily called EnsureDefaultMachine yet at this point (it's a lazy,
	// per-request call — see its own doc comment), so a genuinely fresh /data
	// can log "(none)" here even though the default machine appears a moment
	// later on the first real request.
	registry.LogRegistrySnapshot()
	// #2316: rows a machine delete before #2316 left behind are only
	// reported, never removed automatically.
	registry.LogOrphanedMachineData()
	profilesRepo := machines.NewProfilesRepository(sqlDB)
	machinesHandlers := machines.NewHandlers(registry, hub, profilesRepo)
	machinesHandlers.RegisterRoutes(mux)
	// #2602: the open interface, through which any firmware sends its shots.
	ingest.NewHandlers(sqlDB, registry, shotsRepo, func() {
		changes.Publish("shots", "", "")
		changes.Publish("library", "", "")
	}).RegisterRoutes(mux)

	// The debug domain — GET /api/debug/export-db, POST /api/debug/import-db,
	// GET /api/debug/machine, and GET /api/debug/ingress (+ /sse-probe), a
	// Go-only HA-ingress self-diagnostic for opening through the real HA
	// panel. /api/debug/machine and the two ingress routes are registered only
	// on a dev build (GLP_DEV_BUILD, #1051); export-db/import-db are always
	// registered, behind the token like every other /api route. importDB's own http.MaxBytesReader is the route-scoped 500 MB
	// body ceiling — see the handler-chain comment below and
	// go/internal/debug/debug.go.
	debug.NewHandlers(sqlDB, dbPath, registry).RegisterRoutes(mux)

	haClient := ha.NewClientFromEnv()
	ordersRepo := orders.NewRepository(sqlDB)
	// #2186: the experimental score models exist on a dev build only; a stable
	// build keeps classic as its only registered model.
	registerDevScoreModels()
	// #1922: which score model this process scores with. internal/shots cannot
	// read ui-prefs (or the dev-build flag) itself, so the source is injected
	// here for the same import-cycle reason as SetBeanSource; scoreModelPref
	// applies the dev-build gate and the classic fallback. Read per call, so a
	// changed value applies without a restart.
	shots.SetScoreModelSource(func() string { return scoreModelPref(uiprefsRepo) })
	// #2511: the user's electricity price; the shots package checks its range.
	shots.SetEnergyPriceSource(func() (float64, bool) {
		prefs, err := uiprefsRepo.Get()
		if err != nil {
			log.Printf("main: energy price: reading ui prefs: %v", err)
			return 0, false
		}
		price, ok := prefs["energy_price_kwh"].(float64)
		return price, ok
	})
	// #1411: annotating a shot books milk stock and frozen-portion counts on
	// the server inside the same locked save; injected here because
	// internal/shots cannot import internal/library or internal/orders, like
	// SetBeanSource.
	shots.SetAnnotationStockHook(func(prev, next map[string]any) error {
		return library.ApplyAnnotationStock(libRepo, ordersRepo.GetMenu, prev, next)
	})
	// baristaNotify sends an automatic notification through the configured
	// barista device. It is off when the per-notification toggle is explicitly
	// false or no baristaNotifyService is set (an absent toggle counts as on);
	// it reports whether the push was delivered so a caller can retry or latch
	// on it. Errors are logged here, never returned to an HTTP client.
	baristaNotify := func(ctx context.Context, toggleKey, title, body, tag string) bool {
		settings, err := ordersRepo.GetSettings()
		if err != nil {
			log.Printf("main: reading orders settings for %s: %v", toggleKey, err)
			return false
		}
		if v, ok := settings[toggleKey].(bool); ok && !v {
			return false
		}
		svc, _ := settings["baristaNotifyService"].(string)
		if svc == "" {
			return false
		}
		if err := haClient.SendNotify(ctx, svc, title, body, tag); err != nil {
			log.Printf("main: %s notification failed: %v", toggleKey, err)
			return false
		}
		return true
	}
	// #1671: annotating a shot can drop its bean below the low-stock threshold;
	// the check runs off the annotation-saved hook (fire-and-forget, never
	// blocking the save) and is gated on notify_low_stock/baristaNotifyService.
	shots.SetAnnotationSavedHook(func(shotID int64) {
		ctx := context.Background()
		ann, err := shotsRepo.GetAnnotation(shotID)
		if err != nil {
			log.Printf("main: low-stock: reading annotation for shot %d: %v", shotID, err)
			return
		}
		lib, err := libRepo.GetLibrary()
		if err != nil {
			log.Printf("main: low-stock: reading library: %v", err)
			return
		}
		// A mixed shot (#1837) can take several beans below the threshold at
		// once, so each of its bean ids is checked with the same threshold.
		thresholdG := lowStockThresholdG(uiprefsRepo)
		for _, beanID := range library.ResolveLowStockBeanIDs(shots.Shot{"annotation": ann}, lib.Beans) {
			if err := library.CheckLowStock(libRepo, shotsRepo.GetAnnotatedDoses, beanID, thresholdG, func(name string, remainingG int64) bool {
				lang := haClient.GetHaLanguage(ctx)
				return baristaNotify(ctx, "notify_low_stock",
					ha.NotifyText(lang, "low_stock_title"),
					ha.NotifyText(lang, "low_stock_body", name, remainingG),
					fmt.Sprintf("glp_low_stock_%d", beanID))
			}); err != nil {
				log.Printf("main: low-stock notification for shot %d (bean %d) failed: %v", shotID, beanID, err)
			}
		}
	})
	ordersHandlers := orders.NewHandlers(ordersRepo, shotsRepo, libRepo, registry, haClient)
	ordersHandlers.SetKioskKeyStore(kioskKey)
	ordersHandlers.RegisterRoutes(mux)

	// The background polling loop that backs GET /api/machine/status,
	// GET /api/live/data, GET/POST /api/preheat*, and the
	// live-snapshot/preheat-update SSE events — see internal/system/doc.go
	// for the full scope and what it deliberately leaves out. poller.Start
	// launches its own loops, which end when ctx is cancelled.
	poller := system.NewPoller(registry, machinesHandlers, hub, haClient)
	// #1409: a GaggiMate firmware v1.9.0+ evt:history-shot-saved frame syncs the
	// shot history of the machine that sent it (#2421) right away instead of
	// waiting for the post-brew timer. The hook hand-offs to SafeGo inside SyncAfterShotSaved.
	machinesHandlers.SetOnShotSaved(poller.SyncAfterShotSaved)
	// #1543: a default-machine switch while the new default is already on
	// would otherwise leave the preheat countdown stuck at the full window;
	// reset the poller's preheat session for the new default.
	machinesHandlers.SetOnDefaultChanged(poller.HandleDefaultMachineChange)
	// #1572: the profiles and firmware-version handlers answer instantly from
	// local state when the poller already knows the machine is offline — either
	// its last poll reported the machine unreachable, or the default machine's
	// switch is configured and reads off (so live polling never started).
	// Unknown state (no poll observed yet, no switch, or the machine just
	// switched on) counts as not offline, so the machine is tried live.
	machinesHandlers.SetKnownUnreachable(poller.MachineKnownOffline)
	// #2700: keep the last known firmware version for the time a machine is off.
	poller.SetFirmwareStore(machinesHandlers.RememberFirmware)
	// POST /api/sync's manual shot-history pull loop persists through
	// shotsRepo — see go/internal/system/sync.go.
	poller.SetShotsRepo(shotsRepo)
	// #1671: the machine finished preheating -> one push to the barista device
	// per preheat run, gated on notify_preheat_ready/baristaNotifyService. The
	// callback returns whether the push was delivered, so an HA failure is
	// retried on the next preheat-watch tick rather than swallowed.
	poller.SetPreheatReadyNotifier(func(ctx context.Context) bool {
		lang := haClient.GetHaLanguage(ctx)
		return baristaNotify(ctx, "notify_preheat_ready",
			ha.NotifyText(lang, "preheat_title"),
			ha.NotifyText(lang, "preheat_body"),
			"glp_preheat_ready")
	})
	// Offline profile editor (2026-09-09): pushes locally-saved profile
	// edits to the machine on reconnect/after a brew/periodically — see
	// go/internal/system/profile_sync.go.
	poller.SetProfilesRepo(profilesRepo)
	// #1539 slice 5: the profile-sync sweep can change a row's sync status with
	// no request of its own, so wire its hook to publish the "profiles" kind —
	// every open page then refetches and the pending badge clears everywhere.
	// Profile writes already publish it through the route table in
	// datachanged.go; only the out-of-band sweep needs this.
	poller.SetOnProfilesChanged(func() { changes.Publish("profiles", "", "") })

	// MQTT live-data transport (#608). mqttRepo is the Settings-page toggle +
	// broker connection (kv.key = 'mqtt_settings', no migration needed).
	// mqttTransport is the transport dispatch seam — wired into the poller so
	// the default machine's live reads go to the MQTT subscription instead of
	// the adapter's WS session whenever the toggle selects it. The 4
	// /api/mqtt/* routes reuse machinesHandlers' GetAdapter
	// (apply-to-machine) and haClient's Supervisor access (discovery).
	mqttRepo := mqtt.NewRepository(sqlDB)
	mqttTransport := mqtt.NewTransport(mqtt.NewClient(), mqttRepo)
	poller.SetLiveTransport(mqttTransport)
	mqtt.NewHandlers(mqttRepo, mqttTransport, registry, machinesHandlers, haClient).RegisterRoutes(mux)

	poller.Start(ctx)

	// #1878: daily machine settings backups (secrets stripped before storing),
	// taken the first time each machine is reachable that day.
	machineBackupsRepo := machinebackups.NewRepository(sqlDB)
	machinebackups.NewScheduler(machinebackups.SchedulerDeps{
		Repo:         machineBackupsRepo,
		Machines:     registry,
		Client:       machinebackups.ClientFor(machinesHandlers),
		KnownOffline: poller.MachineKnownOffline,
	}).Start(ctx)

	// #1878: list / back up now / delete routes. They share machineBackupsRepo,
	// and with it the per-machine lock, with the scheduler above.
	machinebackups.NewHandlers(machinebackups.HandlerDeps{
		Repo:     machineBackupsRepo,
		Machines: registry,
		Client:   machinebackups.ClientFor(machinesHandlers),
	}).RegisterRoutes(mux)

	// #1878: a settings backup before every firmware update started from GLP;
	// a failed backup stops the update unless the user skips it. Shares
	// machineBackupsRepo, and with it the per-machine lock, with the scheduler
	// and the routes above.
	machinesHandlers.SetBeforeFirmwareUpdate(machinebackups.PreUpdate{
		Repo:   machineBackupsRepo,
		Client: machinebackups.ClientFor(machinesHandlers),
	}.Backup)

	// #1878: restore a stored backup onto its machine. Shares machineBackupsRepo
	// (the per-machine backup lock) with the scheduler and the routes above, and
	// profilesRepo (the per-machine profile lock and cache) with the profile
	// editor and the sync sweep.
	machinebackups.NewRestore(machinebackups.RestoreDeps{
		Repo:     machineBackupsRepo,
		Machines: registry,
		Client:   machinebackups.ClientFor(machinesHandlers),
		Profiles: profilesRepo,
		// #2599: writing a GaggiMate's settings needs the opt-in.
		ControlEnabled: registry.MachineControlEnabled,
	}).RegisterRoutes(mux)

	// #1152: purge expired trash once at startup and then every 24h —
	// StartTrashPurge does the immediate purge plus a 24h ticker bound to ctx.
	shots.StartTrashPurge(ctx, shots.NewService(shotsRepo), 24*time.Hour)

	// Closes internal/orders' shop-broadcast deferral (see
	// internal/orders/doc.go and internal/system/doc.go's "internal/orders'
	// shop-broadcast" section for why this is a callback, not an import).
	ordersHandlers.SetPreheatInfoProvider(poller.PreheatInfo)

	demoService := system.NewDemoService(sqlDB, shotsRepo, libRepo)
	systemHandlers := system.NewHandlers(poller, demoService, token)
	// #1539 slice 2: GET /api/status reports the data-change tracker's epoch and
	// per-kind revisions so a client that reconnects (or falls back to polling)
	// can resync only the kinds it missed.
	systemHandlers.SetDataRevs(changes.Revs)
	systemHandlers.RegisterRoutes(mux)

	// #1375: per-install UI choices (view/filter/sort) that follow the user
	// across devices, kept in the kv table under 'ui_prefs'.
	uiprefsHandlers.RegisterRoutes(mux)

	// Prime a newly-connected client with the current preheat/live snapshot
	// before subscribing it to future pushes — see the Prime field's doc
	// comment above.
	sseHandler.Prime = func() []sse.Event {
		return []sse.Event{
			{Type: sse.EventPreheatUpdate, Data: poller.PreheatStatus()},
			{Type: sse.EventLiveSnapshot, Data: poller.LiveData()},
		}
	}

	maintenanceRepo := maintenance.NewRepository(sqlDB, libRepo)
	// #1639: the sync loop mirrors a Gaggiuino's native service log onto the
	// descale/backflush tasks — see go/internal/system/maintenance_sync.go.
	poller.SetMaintenanceRepo(maintenanceRepo)
	maintenanceHandlers := maintenance.NewHandlers(maintenanceRepo, shotsRepo, libRepo, registry)
	maintenanceHandlers.RegisterRoutes(mux)
	// Deleting a grinder now also removes its `grinder_{id}` maintenance-table
	// row, via a callback (not a direct import) since internal/maintenance
	// already imports internal/library (the gap flagged in
	// internal/library/doc.go).
	libraryHandlers.SetOnGrinderDeleted(maintenanceRepo.DeleteGrinderTask)

	// #2138: marking backflush or descaling done (the REST route and the MCP
	// tool mark_maintenance_done both run maintenance.MarkTaskDone) also asks a
	// GaggiMate on firmware v1.10.0+ to reset its own counter, only through the
	// opt-in machine-control gate. A callback because the live GaggiMate session
	// lives on machinesHandlers. Best effort: it returns at once and never fails
	// or delays marking done.
	maintenanceRepo.SetOnTaskDone(machinesHandlers.ResetMaintenanceCounter)

	// #2587: once an hour, push the maintenance tasks that became due to the
	// barista device, gated on notify_maintenance_due/baristaNotifyService.
	maintenance.StartDueCheck(ctx, time.Hour, func() error {
		return maintenance.CheckDue(maintenanceRepo, shotsRepo, registry, func(due []maintenance.DueTask) bool {
			lang := haClient.GetHaLanguage(ctx)
			names := make([]string, len(due))
			for i, t := range due {
				names[i] = maintenanceTaskName(lang, t)
			}
			return baristaNotify(ctx, "notify_maintenance_due",
				ha.NotifyText(lang, "maintenance_due_title"), strings.Join(names, ", "), "glp_maintenance_due")
		})
	})

	// #1136: a firmware update triggered from the app shows up in the
	// machine's maintenance log. Wired as a callback (not a direct import)
	// for the same import-cycle reason as the grinder-delete hook above --
	// internal/maintenance already imports internal/machines. The note records
	// the from/to firmware versions (best-effort: either may be blank) and the
	// shot count is scoped to the machine like every other non-global task,
	// reusing maintenance.ShotCountFor rather than duplicating the logic.
	machinesHandlers.SetOnFirmwareUpdate(func(m *machines.Machine, from, to string) error {
		notes := maintenance.FirmwareUpdateNote(from, to)
		shotCount, err := maintenance.ShotCountFor(shotsRepo, "firmware_update", m.ID)
		if err != nil {
			return err
		}
		_, err = maintenanceRepo.AddMaintenanceLogEntry("firmware_update", notes, m.Host, shotCount, m.ID, time.Now())
		return err
	})

	// The request-timing recorder backs the get_perf_stats developer MCP tool.
	// It wraps the mux as the innermost layer of the chain below, so it reads
	// the route pattern net/http's ServeMux matched — never the raw path.
	recorder := perfstats.New()

	// MCP (#1196, #1288): the Model Context Protocol server is always mounted
	// under /api/ so auth.RequireToken guards it with X-GLP-Token like every
	// other API route. Whether it answers is decided per request from the
	// app-database-backed 'mcp_settings' row: while disabled it 404s, and
	// enabling it (or its write/developer opt-ins) via GET/POST
	// /api/mcp/settings takes effect without a restart. Registered here —
	// after the library, registry, poller and maintenance wiring — so the
	// read-only library/status/analytics tools get their dependencies.
	mcpRepo := mcp.NewRepository(sqlDB)
	mux.Handle(mcp.Path, mcp.NewHandler(mcp.Deps{
		Shots:          shots.NewService(shotsRepo),
		ShotsRepo:      shotsRepo,
		Library:        libRepo,
		Maintenance:    maintenanceRepo,
		Registry:       registry,
		Poller:         poller,
		Logs:           cfg.logs,
		Sync:           poller,
		Preheat:        poller,
		Recorder:       recorder,
		Machines:       machineCounter,
		DBPath:         dbPath,
		Version:        system.Version(),
		Settings:       mcpRepo,
		API:            mux,
		FreshnessPrefs: uiprefsRepo.Get,
		OnDataChanged:  func(k, id string) { changes.Publish(k, id, "") },
	}))
	mcp.NewSettingsHandlers(mcpRepo).RegisterRoutes(mux)

	// The achievements ("stamp card") domain — GET /api/achievements. Pure
	// logic reading across shots, library, orders, maintenance, machines and
	// the cached version check (systemHandlers.CachedVersion, via a callback
	// — no cross-domain import). See go/internal/achievements/doc.go, incl.
	// the documented "no event bus" design (evaluate-before-read instead).
	achievementsRepo := achievements.NewRepository(sqlDB)
	achievementsSvc := achievements.NewService(achievementsRepo, achievements.Deps{
		// #2454: "Connected" needs an answer from the machine, not a saved host.
		ReachedFn: func(id int64) bool {
			st := poller.MachineStatus(id)
			return st.Reachable != nil && *st.Reachable
		},
		Shots:       shotsRepo,
		Library:     libRepo,
		Orders:      ordersRepo,
		Maintenance: maintenanceRepo,
		Registry:    registry,
		VersionFn: func() achievements.VersionCache {
			latest, updateAvailable := systemHandlers.CachedVersion()
			return achievements.VersionCache{Latest: latest, UpdateAvailable: updateAvailable}
		},
		// RevsFn folds sse.DataChanges.Revs() into the achievements change
		// fingerprint: ChangeFingerprint's COUNT/MAX/LENGTH aggregates miss an
		// edit that keeps byte counts equal (a rating 3 -> 4, an equal-length
		// machine host change) or a photo upload, so the per-kind revision
		// counters are the signal that still re-runs the evaluator.
		RevsFn: func() string {
			epoch, revs := changes.Revs()
			kinds := make([]string, 0, len(revs))
			for k := range revs {
				kinds = append(kinds, k)
			}
			sort.Strings(kinds)
			var b strings.Builder
			b.WriteString(epoch)
			for _, k := range kinds {
				b.WriteByte(';')
				b.WriteString(k)
				b.WriteByte('=')
				b.WriteString(strconv.FormatInt(revs[k], 10))
			}
			return b.String()
		},
	})
	achievements.NewHandlers(achievementsSvc).RegisterRoutes(mux)

	// #1286: the achievements domain has no event bus, so the four live-moment
	// badges are driven by explicit callbacks. R1 wired the two profile badges
	// (first_profile/profile_edit) from the machines handlers once a profile
	// create/update has fully succeeded; R2 wires the backup and restock badges
	// from the backup/library handlers (see those packages' SetOn* setters).
	// Best-effort: an EvaluateEvent failure is logged only -- the originating
	// request itself already succeeded and must not be affected.
	machinesHandlers.SetOnProfileSaved(func(action string) {
		if _, err := achievementsSvc.EvaluateEvent(&achievements.Event{
			Type:    "profile-saved",
			Payload: map[string]any{"action": action},
		}); err != nil {
			log.Printf("achievements: evaluating profile-saved %q failed: %v", action, err)
		}
	})
	libraryHandlers.SetOnBeanRestocked(func(wasEmpty bool) {
		if _, err := achievementsSvc.EvaluateEvent(&achievements.Event{
			Type:    "bean-changed",
			Payload: map[string]any{"reason": "restock", "wasEmpty": wasEmpty},
		}); err != nil {
			log.Printf("achievements: evaluating bean-changed restock (wasEmpty=%t) failed: %v", wasEmpty, err)
		}
	})

	backupHandlers := backup.NewHandlers(backup.Dependencies{
		DB:               sqlDB,
		ShotsRepo:        shotsRepo,
		LibRepo:          libRepo,
		OrdersRepo:       ordersRepo,
		MaintenanceRepo:  maintenanceRepo,
		Registry:         registry,
		AchievementsRepo: achievementsRepo,
		// Token/TokenFile: a restored API token is persisted to
		// tokenPath but does NOT take effect in this already-running
		// process — see backup.Dependencies.Token's doc comment.
		Token:     token,
		TokenFile: tokenPath,
	})
	backupHandlers.RegisterRoutes(mux)
	backupHandlers.SetOnExported(func() {
		if _, err := achievementsSvc.EvaluateEvent(&achievements.Event{Type: "backup-exported"}); err != nil {
			log.Printf("achievements: evaluating backup-exported failed: %v", err)
		}
	})

	// The production frontend. internal/webapp embeds and serves the SPA
	// bundle cmd/frontend-build builds from gaggiuino-local-profiler/public-src
	// — REST+SSE only, all relative paths. Registered last so its catch-all
	// "GET /" only ever runs for paths no more-specific pattern (every /api/*
	// route, /shots.json) claimed. Same registration-outside-/api/ auth model
	// as those: GET falls through auth.RequireToken's static-asset bypass,
	// exactly as the static frontend always has. See internal/webapp/doc.go.
	webapp.NewHandlers().RegisterRoutes(mux)
	// The on-device cut-out models, served same-origin for the browser to fetch
	// before it has a token. GLP_MODELS_DIR is the download-on-first-use cache
	// dir: the first GET for a model downloads it from the pinned glp-models
	// release into that dir. It is unset outside the image, which disables the
	// route (every request 404s).
	webapp.NewModelHandlers(getEnv("GLP_MODELS_DIR", "")).RegisterRoutes(mux)

	if onMux != nil {
		onMux(mux)
	}

	limiter := ratelimit.New(rateLimitWindow, rateLimitMax)

	// The middleware order: security headers, then the known-host check, then
	// the app-level rate limiter (deliberately ahead of auth so it also caps
	// unauthenticated login/token-probing traffic), then token auth, and
	// innermost the perfstats recorder. Read from the innermost handler outward,
	// this chain applies the recorder first, auth second, rate-limit third, the
	// known-host check fourth and security headers last, which is the correct
	// nesting to make requests experience them in that order.
	//
	// auth.RequireKnownHost sits ahead of the rate limiter on purpose: a
	// request for an unknown Host is refused with 421 before it costs a
	// rate-limit slot or reaches any handler, including the public
	// GET /api/token.
	//
	// The perfstats recorder wraps the mux directly, so after each response it
	// reads the route pattern net/http's ServeMux wrote onto the request and
	// records one timing per matched route, never the raw path; that is what the
	// get_perf_stats developer MCP tool reports.
	//
	// There is no global body-parser step to slot in here: net/http reads a
	// request body lazily per-handler, not through a chained global
	// middleware, so there is nothing to add. Instead each handler bounds its
	// own request body size per-route — internal/debug's importDB, for one,
	// wraps its body in http.MaxBytesReader at the 500 MB ceiling.
	handler := auth.SecurityHeaders(
		auth.RequireKnownHost(cfg.allowedHosts)(
			limiter.Middleware(
				auth.RequireToken(token, sseTickets, kioskKey)(recorder.Middleware(changes.Middleware(dataRoutes)(mux))),
			),
		),
	)

	return handler, sqlDB, poller.Wait, nil
}

// beanAgeLoader returns the loader injected as the shots package's bean age
// source: it loads the library's beans once and hands back a per-annotation age
// function over that snapshot, using the shared rule in internal/library.
// internal/shots cannot import internal/library (library imports shots), which
// is why the rule is injected (#2025).
func beanAgeLoader(libRepo *library.Repository) func() (func(shots.Annotation, int64) (int, bool), error) {
	return func() (func(shots.Annotation, int64) (int, bool), error) {
		lib, err := libRepo.GetLibrary()
		if err != nil {
			return nil, err
		}
		beans := lib.Beans
		return func(ann shots.Annotation, shotSec int64) (int, bool) {
			return library.BeanAgeForAnnotation(beans, ann, shotSec)
		}, nil
	}
}

// beanAgesRecomputedKey gates the one-time #2100 pass. The kv table is not part
// of a backup restore, so a restored database runs the pass again — which is
// harmless, because it only rewrites values that differ. v2 (#2481): library
// edits made between the v1 pass and that release left stored ages behind.
const beanAgesRecomputedKey = "bean_ages_recomputed_v2" //gitleaks:allow (kv flag name, not a secret)

// recomputeStoredBeanAgesOnce re-derives every stored annotation age with the
// shared rule once, then sets the kv flag. It never fails buildApp: every error
// is only logged, and the flag stays unset so the next start retries.
func recomputeStoredBeanAgesOnce(sqlDB *sql.DB, repo *shots.Repository, load func() (func(shots.Annotation, int64) (int, bool), error)) {
	done, err := db.GetKVBool(sqlDB, beanAgesRecomputedKey)
	if err != nil {
		log.Printf("bean ages: reading the recompute flag, leaving the pass for the next start: %v", err)
		return
	}
	if done {
		return
	}
	fn, err := load()
	if err != nil {
		log.Printf("bean ages: library unavailable, leaving the pass for the next start: %v", err)
		return
	}
	if fn == nil {
		log.Print("bean ages: no age function loaded, leaving the pass for the next start")
		return
	}
	changed, err := repo.RecomputeStoredBeanAges(fn)
	if err != nil {
		log.Printf("bean ages: recomputing the stored shot ages, leaving the pass for the next start: %v", err)
		return
	}
	log.Printf("bean ages: recomputed the stored age of %d shot(s) with the shared rule (#2100)", changed)
	if err := db.SetKVBool(sqlDB, beanAgesRecomputedKey, true); err != nil {
		log.Printf("bean ages: storing the recompute flag (the pass reruns next start): %v", err)
	}
}

// backfillGrinderIDs runs the #2328 start-up pass: every annotation that
// names a grinder but stores no grinderId gets the id of the library grinder
// of that name. It never fails buildApp; an error is only logged and the next
// start retries.
func backfillGrinderIDs(libRepo *library.Repository, repo *shots.Repository) {
	lib, err := libRepo.GetLibrary()
	if err != nil {
		log.Printf("grinder ids: library unavailable, leaving the pass for the next start: %v", err)
		return
	}
	n, err := repo.BackfillGrinderIDs(lib.Grinders)
	if err != nil {
		log.Printf("grinder ids: storing the grinder id on old shots, leaving the pass for the next start: %v", err)
		return
	}
	if n > 0 {
		log.Printf("grinder ids: stored the library grinder id on %d shot(s) (#2328)", n)
	}
}

func getEnv(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// getEnvNumber parses GLP_RATE_LIMIT_WINDOW_MS/GLP_RATE_LIMIT_MAX: an unset
// env var, one that fails to parse as a number, or one that parses to 0 all
// fall back to def, including that a literal "0" override is treated the same
// as no override. A value below min, or one that parses to NaN/Inf, also falls
// back to def (with a log line naming the variable): a sub-1 GLP_RATE_LIMIT_MAX
// truncates to 0 in ratelimit.New and panics on a divide by zero, and a
// non-positive window would disable limiting entirely.
func getEnvNumber(name string, def float64, min float64) float64 {
	v, ok := os.LookupEnv(name)
	if !ok {
		return def
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || n == 0 {
		return def
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n < min {
		log.Printf("ignoring out-of-range %s=%q, using default %v", name, v, def)
		return def
	}
	return n
}

// devScoreModelPrefKey is the ui-pref naming the active score model (#1922).
// Its TypeScript twin is public-src/components/dev-score-settings.ts, which
// writes the same literal.
const devScoreModelPrefKey = "dev.score_model"

// scoreModelPref returns the id of the score model this process should score
// with, read from the ui-prefs store so it rides along in backup/restore
// (#1922). A stable build always answers classic — it neither shows nor
// honours the setting — as does a read error, a missing key, or a non-string
// value. Read per call, so a changed value applies without a restart. The
// registry resolves the returned id, so an unknown id also scores as classic.
func scoreModelPref(repo *uiprefs.Repository) string {
	if !mcp.DevBuild() {
		return shots.ClassicScoreModel
	}
	prefs, err := repo.Get()
	if err != nil {
		log.Printf("main: score model: reading ui prefs: %v", err)
		return shots.ClassicScoreModel
	}
	id, ok := prefs[devScoreModelPrefKey].(string)
	if !ok || id == "" {
		return shots.ClassicScoreModel
	}
	return id
}

// registerDevScoreModels registers the dev-channel score models (#2186) when
// this is a dev build (GLP_DEV_BUILD) and does nothing on a stable build. The
// returned func undoes the registration; buildApp ignores it, tests use it.
func registerDevScoreModels() (restore func()) {
	if !mcp.DevBuild() {
		return func() {}
	}
	return shots.RegisterDevScoreModels()
}

// lowStockThresholdG reads the remaining-grams threshold for the "bean
// running low" notification from the ui-prefs store (#1835), so it shares one
// source with the freshness windows and rides along in backup/restore. Read per
// notification rather than once at startup, so a changed value takes effect
// without a restart. Anything other than a whole number in 1..5000 (JSON
// numbers arrive as float64) falls back to DefaultLowStockThresholdG.
func lowStockThresholdG(repo *uiprefs.Repository) int64 {
	prefs, err := repo.Get()
	if err != nil {
		log.Printf("main: low-stock: reading ui prefs: %v", err)
		return library.DefaultLowStockThresholdG
	}
	g, ok := prefs["bean_low_stock_g"].(float64)
	if !ok || g < 1 || g > 5000 || g != math.Trunc(g) {
		return library.DefaultLowStockThresholdG
	}
	return int64(g)
}

// tcpNoDelayListener explicitly disables Nagle's algorithm on every
// accepted connection. Go's net.TCPConn already defaults NoDelay to true for
// every connection Go's own net package creates (see
// net.TCPConn.SetNoDelay's doc comment), so this wrapper is defense-in-depth
// that makes the guarantee explicit at the listener level for every
// connection this process accepts (see internal/sse/doc.go).
type tcpNoDelayListener struct{ net.Listener }

func (l tcpNoDelayListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return conn, err
	}
	if tcpConn, ok := conn.(*net.TCPConn); ok {
		_ = tcpConn.SetNoDelay(true)
	}
	return conn, nil
}

// maintenanceTaskName is a due task's name in the maintenance push (#2587),
// with its machine in brackets when there are several.
func maintenanceTaskName(lang string, t maintenance.DueTask) string {
	var name string
	switch {
	case strings.HasPrefix(t.Key, "custom_"):
		name = t.Label
	case strings.HasPrefix(t.Key, "grinder_"):
		name = ha.NotifyText(lang, "maintenance_grinder", t.GrinderName)
	default:
		name = ha.NotifyText(lang, "maintenance_"+t.Key)
	}
	if name == "" {
		name = t.Key
	}
	if t.MachineName != "" {
		name += " (" + t.MachineName + ")"
	}
	return name
}
