// Command scrinium runs the Scrinium server: a small self-hosted web app
// for mail, calendars and contacts, backed by a single SQLite file.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/backup"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/feeds"
	"github.com/juggle55/scrinium/internal/config"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/find"
	"github.com/juggle55/scrinium/internal/mail/images"
	"github.com/juggle55/scrinium/internal/mail/later"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/mail/rules"
	"github.com/juggle55/scrinium/internal/mail/send"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/mail/tags"
	"github.com/juggle55/scrinium/internal/mail/templates"
	"github.com/juggle55/scrinium/internal/mail/unsubscribe"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/publicnet"
	"github.com/juggle55/scrinium/internal/push"
	"github.com/juggle55/scrinium/internal/secrets"
	"github.com/juggle55/scrinium/internal/server"
	"github.com/juggle55/scrinium/internal/shares"
	"github.com/juggle55/scrinium/internal/transfer"
	"github.com/juggle55/scrinium/web"
)

// version is set at build time: -ldflags "-X main.version=v0.1.0".
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			// Used by the container health check; distroless images have no curl.
			os.Exit(healthcheck())
		case "version":
			fmt.Println(version)
			return
		case "keygen":
			fmt.Println(secrets.GenerateKey())
			return
		case "user":
			if err := userCommand(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			return
		case "backup", "restore", "export":
			if err := backupCommand(os.Args[1:]); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown command %q (known: backup, export, healthcheck, keygen, restore, user, version)\n", os.Args[1])
			os.Exit(2)
		}
	}

	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// sayHowToBegin writes the code for the first user into the log, whatever its level: without the
// code, nobody could begin in the browser. Nothing else that opens a door is ever logged. This one opens it
// for whoever can run commands here anyway, and nothing at all once there is a user.
func sayHowToBegin(ctx context.Context, users *auth.Service, cfg config.Config) error {
	code, err := users.OpenSetup(ctx)
	if err != nil || code == "" {
		return err
	}
	about := []any{"setup_code", code}
	if cfg.PublicURL != "" {
		about = append(about, "link", strings.TrimSuffix(cfg.PublicURL, "/")+"/setup#"+code)
	}
	slog.Log(ctx, max(cfg.LogLevel, slog.LevelWarn), "there is no user yet: open Scrinium in a browser and enter this code, or run: scrinium user add <name>", about...)
	return nil
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	box, err := loadKey(cfg)
	if err != nil {
		return err
	}
	if box == nil {
		slog.Warn("SCRINIUM_SECRET_KEY_FILE is not set: mail passwords cannot be stored or read")
	} else if secrets.Exposed(cfg.SecretKeyFile) {
		slog.Warn("other users of this computer can read the secret key, change that with: chmod 600", "file", cfg.SecretKeyFile)
	}

	if cfg.DAVUnencrypted() {
		slog.Warn("SCRINIUM_DAV_URL uses http:// for another machine: calendar passwords are sent without encryption")
	}

	if err := locale.Load(filepath.Join(cfg.DataDir, "locales")); err != nil {
		return fmt.Errorf("read the languages: %w", err)
	}

	database, err := db.Open(ctx, cfg.DatabasePath(), db.WithKey(box))
	if errors.Is(err, db.ErrKeyNeeded) {
		return fmt.Errorf("%w: set SCRINIUM_SECRET_KEY_FILE. Nothing was changed", err)
	} else if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer database.Close()
	db.Shrink(ctx, database, cfg.DatabasePath())

	authService := auth.New(database, box)
	go authService.RunCleanup(ctx)
	if err := sayHowToBegin(ctx, authService, cfg); err != nil {
		return err
	}

	var providers []*oauth.Provider
	if cfg.GoogleClientID != "" {
		providers = append(providers, oauth.Google(cfg.GoogleClientID, cfg.GoogleClientSecret))
	}
	if cfg.MicrosoftClientID != "" {
		providers = append(providers, oauth.Microsoft(cfg.MicrosoftTenant, cfg.MicrosoftClientID, cfg.MicrosoftClientSecret))
	}

	hub := events.NewHub()
	accountStore, mailStore := accounts.NewStore(database, box, providers...), cache.NewStore(database)
	// Only after an update, or if Scrinium was stopped in the wrong moment.
	started := time.Now()
	if n, err := mailStore.JoinConversations(ctx); err != nil {
		return fmt.Errorf("find conversations: %w", err)
	} else if n > 0 {
		slog.Info("found the conversations of messages", "messages", n, "took", time.Since(started).Round(time.Millisecond))
	}
	go mailStore.RunCleanup(ctx)
	accountStore.SetBuiltin(cfg.DAVURL)
	accountStore.SetMinPace(cfg.MinSyncMinutes)
	davStore := davstore.NewStore(database, accountStore, calendar.Kind, contacts.Kind)
	calendars := calendar.NewStore(davStore)
	devices := push.NewStore(database, box)
	notifier := push.NewService(devices, mailStore, calendars, hub, push.Options{})
	defer notifier.Close() // after the sync has ended
	shareStore := shares.NewStore(database)
	defer shares.Watch(shareStore, hub).Close()
	manager := mailsync.NewManager(accountStore, mailStore, hub, mailsync.Options{Arrived: notifier.Arrived})
	notifier.Start(manager)
	defer manager.Close() // before the database closes
	if err := manager.Start(); err != nil {
		return fmt.Errorf("start sync: %w", err)
	}
	keys := pgp.New(database, box)
	go keys.Run(ctx)
	sender := send.NewService(database, accountStore, manager, keys, hub, send.Options{MaxUpload: cfg.MaxUpload})
	defer sender.Close() // before the sync, which stores the copies
	if err := sender.Start(); err != nil {
		return fmt.Errorf("start sending: %w", err)
	}

	putOff := later.NewService(database, mailStore, manager, notifier, hub, later.Options{})
	defer putOff.Close() // before the sync, which moves the messages
	if err := putOff.Start(); err != nil {
		return fmt.Errorf("start bringing messages back: %w", err)
	}

	mailRules := rules.NewService(accountStore, mailStore, hub)
	defer mailRules.Close()

	davSync := davstore.NewSyncer(davStore, hub, davstore.Options{})
	defer davSync.Close()
	if err := davSync.Start(); err != nil {
		return fmt.Errorf("start calendar and contacts sync: %w", err)
	}

	calendarFeeds := feeds.New(davStore, box, hub, feeds.Options{})
	defer calendarFeeds.Close()
	calendarFeeds.Start()

	var backups *backup.Keeper
	if cfg.BackupDir != "" {
		backups = backup.NewKeeper(cfg.DatabasePath(), cfg.BackupDir, cfg.BackupKeep)
		var keeper sync.WaitGroup
		backupCtx, stopBackups := context.WithCancel(ctx)
		keeper.Go(func() { backups.Run(backupCtx) })
		defer keeper.Wait() // it cleans up behind itself
		defer stopBackups()
	}

	contactStore := contacts.NewStore(davStore)
	eventEditor := calendar.NewEditor(calendars, davSync)
	eventEditor.SkipReminders = devices.SkipReminders
	taskEditor := calendar.NewTaskEditor(calendars, davSync)
	contactEditor := contacts.NewEditor(contactStore, davSync)
	transfers := transfer.NewService(davStore, davSync, hub, eventEditor, taskEditor, contactEditor)
	defer transfers.Close() // before the sync
	srv := &http.Server{
		Addr: cfg.Listen,
		Handler: server.New(server.Options{
			DB:              database,
			Auth:            authService,
			Accounts:        accountStore,
			Finder:          dav.NewFinder(),
			MailFinder:      find.New(),
			Mail:            mailStore,
			Sync:            manager,
			Events:          hub,
			Images:          images.NewLoader(),
			Templates:       templates.NewStore(database),
			Tags:            tags.NewStore(database),
			PGP:             keys,
			Unsubscribe:     unsubscribe.New(publicnet.Contains, nil),
			Send:            sender,
			Later:           putOff,
			Rules:           mailRules,
			Devices:         devices,
			Shares:          shareStore,
			Push:            notifier,
			Calendar:        calendars,
			Feeds:           calendarFeeds,
			Contacts:        contactStore,
			DAV:             davStore,
			DAVSync:         davSync,
			CalendarEditor:  eventEditor,
			TaskEditor:      taskEditor,
			ContactsEditor:  contactEditor,
			Transfer:        transfers,
			Backups:         backups,
			Version:         version,
			Frontend:        web.Dist(),
			InsecureCookies: cfg.InsecureCookies,
			TrustedProxies:  cfg.TrustedProxies,
			PublicURL:       cfg.PublicURL,
			Providers:       providers,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		// Longer than proxies keep unused connections, so that they do not send
		// a request into one that is just closing. For bodies, see the server.
		IdleTimeout: 3 * time.Minute,
	}
	srv.RegisterOnShutdown(hub.Close) // event streams would never end by themselves
	srv.RegisterOnShutdown(manager.StopSearches)

	errCh := make(chan error, 1)
	go func() {
		defer close(errCh)
		slog.Info("listening", "addr", cfg.Listen, "version", version, "data_dir", cfg.DataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- listenError(cfg.Listen, err)
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil {
			return err
		}
	}

	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// listenError says what to do if another program has the port.
func listenError(addr string, err error) error {
	if errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Errorf("%w. Another program uses %s: stop it, or choose another port with SCRINIUM_LISTEN, such as :8081", err, addr)
	}
	return err
}

// healthcheck calls /healthz on the local server and returns an exit code.
func healthcheck() int {
	addr := os.Getenv("SCRINIUM_LISTEN")
	if addr == "" {
		addr = config.DefaultListen
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthcheck: status", resp.StatusCode)
		return 1
	}
	return 0
}
