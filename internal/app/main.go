package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"telegrammost/internal/buildinfo"
	"telegrammost/internal/diagnostics"
	"telegrammost/internal/platform/browser"
	native "telegrammost/internal/platform/desktop"
	"telegrammost/internal/ports"
	"telegrammost/internal/transport"
	"telegrammost/internal/updates"
)

type app struct {
	linkOpener    ports.LinkOpener
	mu            sync.RWMutex
	base, token   string
	client        ports.HTTPClient
	uploadClient  ports.HTTPClient
	secret        string
	host          string
	lastSeen      time.Time
	store         ports.Repository
	desktop       ports.Desktop
	userID        string
	activeChannel string
	live          *eventHub
	authWake      chan struct{}
	unreadWake    chan struct{}
	mediaDisk     *mediaDiskCache
	updates       *updates.Checker
}

func Run() {
	openURL := flag.String("open-external-url", "", "Internal HTTP(S) browser launcher")
	noBrowser := flag.Bool("no-browser", false, "Do not open application window")
	listen := flag.String("listen", "127.0.0.1:0", "Local listen address")
	background := flag.Bool("background", false, "Start in notification area")
	dataDir := flag.String("data-dir", "", "Override application data directory")
	quitExisting := flag.Bool("quit", false, "Exit the running application")
	hideExisting := flag.Bool("hide", false, "Hide the running application in the tray")
	flag.Parse()
	if *openURL != "" {
		if openExternalInHelper(*openURL) != nil {
			os.Exit(1)
		}
		return
	}
	customProfile := *dataDir != ""
	if *hideExisting {
		signalExisting(desktopHide)
		return
	}
	if *quitExisting {
		signalExisting(desktopExit)
		return
	}
	if !*noBrowser && activateExisting() {
		return
	}
	if *dataDir == "" {
		*dataDir = filepath.Join(os.Getenv("LOCALAPPDATA"), "Telegrammost")
	}
	diagnostic, diagnosticErr := diagnostics.Start(*dataDir)
	if diagnosticErr != nil {
		log.Printf("diagnostics unavailable: %v", diagnosticErr)
	}
	cleanExit := false
	defer func() { diagnostic.Finish(cleanExit) }()
	l, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	if ip := net.ParseIP(l.Addr().(*net.TCPAddr).IP.String()); !ip.IsLoopback() {
		log.Fatal("Only loopback addresses are allowed")
	}
	key := make([]byte, 32)
	if _, err = rand.Read(key); err != nil {
		log.Fatal(err)
	}
	client := transport.NewClient()
	uploadClient := transport.NewUploadClient()
	defer uploadClient.CloseIdleConnections()
	defer client.CloseIdleConnections()
	a := &app{secret: hex.EncodeToString(key), host: l.Addr().String(), lastSeen: time.Now(), client: client, uploadClient: uploadClient}
	a.updates = updates.New(client, buildinfo.Version)
	a.live = newEventHub()
	a.linkOpener = browser.New(func(err error) {
		if err != nil {
			a.live.publish(liveEvent{Type: "external_link_result", Data: map[string]any{"ok": false, "message": "Не удалось открыть ссылку в браузере. Попробуйте ещё раз или скопируйте адрес."}})
		}
	})
	defer a.linkOpener.Close()
	a.authWake = make(chan struct{}, 1)
	a.unreadWake = make(chan struct{}, 1)
	a.store = newStorage(*dataDir)
	a.mediaDisk = &mediaDiskCache{dir: filepath.Join(*dataDir, "media-cache")}
	configDir := *dataDir
	if !customProfile {
		if exe, exeErr := os.Executable(); exeErr == nil {
			configDir = filepath.Dir(exe)
		}
	}
	if err := a.store.ConfigurePortable(filepath.Join(configDir, "telegrammost.json")); err != nil {
		log.Printf("portable settings: %v", err)
	}
	if !*noBrowser && a.store.Preferences().Autostart {
		if err := setAutostart(true); err != nil {
			log.Println("Autostart:", err)
		}
	}
	if session, err := a.store.LoadSession(); err == nil && a.store.Preferences().AutoLogin {
		a.base = session.Server
		a.token = session.Token
		a.userID = session.UserID
	}
	files, _ := fs.Sub(assets, "web")
	mux := http.NewServeMux()
	mux.HandleFunc("/api/login", a.login)
	mux.HandleFunc("/api/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "Method not allowed", 405)
			return
		}
		a.mu.Lock()
		a.base = ""
		a.token = ""
		a.userID = ""
		a.mu.Unlock()
		a.authChanged()
		if a.store != nil {
			if err := a.store.ClearSession(); err != nil {
				fail(w, err)
				return
			}
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.lastSeen = time.Now()
		a.mu.Unlock()
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/mm/", a.proxy)
	mux.HandleFunc("/api/session", a.session)
	mux.HandleFunc("/api/settings", a.settings)
	mux.HandleFunc("/api/version", a.version)
	mux.HandleFunc("/api/updates", a.checkUpdates)
	mux.HandleFunc("/api/avatar", a.uploadAvatar)
	mux.HandleFunc("/api/ui-state", a.uiState)
	mux.HandleFunc("/api/background", a.background)
	mux.HandleFunc("/api/logo", a.logoStatus)
	mux.HandleFunc("/logo.png", a.logoImage)
	mux.HandleFunc("/app.ico", a.logoImage)
	mux.HandleFunc("/api/sound-file", a.customSound)
	mux.HandleFunc("/api/quiet", a.quiet)
	mux.HandleFunc("/api/channel-notifications", a.channelNotifications)
	mux.HandleFunc("/api/favorites", a.favorites)
	mux.HandleFunc("/api/saved-messages", a.savedMessages)
	mux.HandleFunc("/api/chat-list", a.chatList)
	mux.HandleFunc("/api/chat-leave", a.leaveChat)
	mux.HandleFunc("/api/events", a.events)
	mux.HandleFunc("/api/desktop/", a.desktopAction)
	mux.Handle("/", http.FileServer(http.FS(files)))
	server := &http.Server{Handler: a.guard(mux), ReadHeaderTimeout: 10 * time.Second}
	address := "http://" + a.host + "/#key=" + a.secret
	if *noBrowser {
		fmt.Println("Telegrammost:", address)
	}
	if !*noBrowser {
		a.desktop = native.New(address, a.store.Dir(), func() { _ = server.Shutdown(context.Background()) }, native.Config{Store: a.store, OnReply: a.replyFromPopup, OpenExternal: a.openExternalLink, OnNotice: func() { a.live.publish(liveEvent{Type: "notification_click"}) }, OnVisibility: func(visible bool) {
			a.live.publish(liveEvent{Type: "desktop_visibility", Data: map[string]bool{"visible": visible}})
		}})
		go a.desktop.Run(!*background)
	}
	monitorCtx, cancelMonitor := context.WithCancel(context.Background())
	defer cancelMonitor()
	go a.mediaDisk.run(monitorCtx)
	go a.runRealtime(monitorCtx)
	go a.runUnreadMonitor(monitorCtx)
	go a.runPresenceMonitor(monitorCtx)
	if err = server.Serve(l); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	cleanExit = true
}
