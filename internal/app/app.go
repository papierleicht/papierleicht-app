// Package app is the desktop application: it wires the Wails services the
// frontend calls and opens the main window. The root package main only embeds
// the built frontend and the product version and calls Run through package
// shell, which exports Run and its options to other programs.
package app

import (
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
	"papierleicht.de/core/model"
	"papierleicht.de/core/service"
	"papierleicht.de/e-rechnung-studio/internal/account"
	"papierleicht.de/e-rechnung-studio/internal/updatesign"
	"papierleicht.de/e-rechnung-studio/internal/usagestats"
)

// releaseRepository is the GitHub repository whose releases update the app.
// Until 1.2 it was papierleicht/E-Rechnung-Studio; GitHub redirects that
// name, so older versions still find these releases.
const releaseRepository = "papierleicht/papierleicht-app"

// Run starts the application with the embedded frontend build (o.Assets, as
// main embeds frontend/dist) and the product version from version.txt.
// It returns when the last window closed; startup errors end the process.
func Run(o Options) {
	// A copy that MoveApp just started waits until the one it replaces has quit.
	waitForPreviousCopy()
	currentVersion = strings.TrimSpace(o.Version)
	configureWindowInteractions()
	setup, err := resolve(o)
	if err != nil {
		log.Fatal(err)
	}
	dataDir := setup.dataDir
	// A reset that the app could not finish on the way out ends here,
	// before anything opens the data.
	finishResetAtStart(dataDir)
	service.Version = currentVersion
	service.AnchorPublicKey = licensePublicKey
	service.RetiredAnchorKeys = retiredReceiptKeys
	// The account comes before the data, so Access can use it. Creating it
	// reads the session from the keychain and the device ID from the data
	// folder, writing a new one after a reset; it asks the server only
	// once the app starts its services.
	accounts, err := NewAccountService(dataDir)
	if err != nil {
		log.Fatal(err)
	}
	invoices, editions, err := openData(dataDir, o, accountAccess{accounts.manager})
	if err != nil {
		log.Fatal(err)
	}
	defer invoices.Close()
	bankingService, err := NewBankingService(dataDir, invoices.Store().DB())
	if err != nil {
		log.Fatal(err)
	}
	defer bankingService.Close()
	invoices.SetBank(bankAdapter{bankingService.service})
	bankingService.service.SetStatementArchive(invoices)
	invoices.SetHost(desktopHost{})
	bankingService.invoices = invoices
	mailService, err := service.NewMailService(dataDir, invoices)
	if err != nil {
		log.Fatal(err)
	}
	invoices.SetMail(mailService)
	if err := restoreKeptSetup(dataDir, invoices); err != nil {
		log.Printf("reset: restore setup: %v", err)
	}
	defer mailService.Close()
	bankingService.service.SetSubscriptionSource(accounts.manager.ProductID)
	backups := NewBackupService(dataDir, invoices, accounts.manager, account.SystemVault{})
	audits := service.NewAuditService(invoices, accounts.manager)
	accounts.onAudit = audits.Wake
	chats := NewChatService(accounts)
	shopService := service.NewShopService(invoices, shopSystemVault{})
	migrations := service.NewMigrationService(invoices)
	defer shopService.Close()
	updates := &UpdateService{store: invoices.Store(), notes: o.ReleaseNotes}
	setting := func(on func(model.AppSettings) bool) func() bool {
		return func() bool {
			v, err := invoices.Store().AppSettings()
			return err == nil && on(v)
		}
	}
	usage = &usagestats.Recorder{
		File:    filepath.Join(dataDir, usagestats.DetailsFileName),
		Enabled: setting(func(v model.AppSettings) bool { return v.ImprovementStatistics }),
		Version: currentVersion,
	}
	// The update check and the usage report go to the account server.
	serverURL, _, _ := accountConfig()
	serverURL = strings.TrimRight(serverURL, "/")
	if serverURL != "" {
		usage.URL = serverURL + "/api/updates/usage"
	}
	usageService := &UsageService{recorder: usage}
	resets := NewResetService(dataDir, invoices, accounts.manager, account.SystemVault{})

	drops := newFileDrops(o.Editions, editions)

	app := application.New(application.Options{
		Name:        "papierleicht",
		Description: "Offline electronic invoicing for German businesses",
		Services: []application.Service{
			application.NewService(invoices),
			application.NewService(updates),
			application.NewService(bankingService),
			application.NewService(mailService),
			application.NewService(accounts),
			application.NewService(backups),
			application.NewService(audits),
			application.NewService(auditLifecycle(audits)),
			application.NewService(shopService),
			application.NewService(chats),
			application.NewService(resets),
			application.NewService(migrations),
			application.NewService(usageService),
			application.NewService(&WindowService{}),
			application.NewService(&EditionService{editions: editions, drops: drops}),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(o.Assets)},
		Mac:    application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		// On macOS the process ends inside app.Run, so deferred calls in Run
		// never run. After a reset in the app, close every file here and
		// remove the data folder once the services have shut down.
		PostShutdown: func() {
			if !resetPending(dataDir) {
				return
			}
			shopService.Close()
			mailService.Close()
			bankingService.Close()
			invoices.Close()
			if err := finishPendingReset(dataDir); err != nil {
				log.Printf("reset: %v", err)
			}
		},
	})
	// Updates come from GitHub Releases and install only with a signature
	// that matches the public key built into the app (internal/updatesign).
	// The check asks papierleicht's server first, which answers with GitHub's
	// release and counts the check by app version and system; with "Bei der
	// Verbesserung helfen" on, it also carries marks for the first check of a
	// day, week and month (internal/usagestats). GitHub itself is asked only
	// when that server cannot be reached. The packages come from GitHub, on
	// this path through a redirect of the server that counts the update.
	var server *url.URL
	var marks http.RoundTripper
	if u, err := url.Parse(serverURL); err == nil && u.Host != "" {
		usageMarks = &usagestats.Transport{
			Host:    u.Host,
			Enabled: setting(func(v model.AppSettings) bool { return v.ImprovementStatistics }),
			Version: currentVersion,
			File:    filepath.Join(dataDir, usagestats.FileName),
		}
		server, marks = u, usageMarks
	}
	// An app of the package manager updates with the package of its format.
	pkg, exe := systemPackage()
	var matcher github.AssetMatcher
	if pkg != "" {
		matcher = packageAsset(pkg, runtime.GOARCH)
	}
	providers, err := updateProviders(server, setup.repository, marks, matcher)
	if err != nil {
		log.Fatal(err)
	}
	providers = accepting(providers, setup.accept)
	updates.system = newSystemInstall(pkg, exe, providers, setup.updateKey, setup.repository)
	if err = app.Updater.Init(updater.Config{
		CurrentVersion: currentVersion,
		Providers:      providers,
		PublicKey:      setup.updateKey,
	}); err != nil {
		log.Fatal(err)
	}
	updates.app = app
	resets.quit = app.Quit
	updates.updater = app.Updater
	for _, name := range []string{updater.EventDownloadProgress, updater.EventVerifying, updater.EventInstalling} {
		app.Event.On(name, func(e *application.CustomEvent) { updates.onUpdaterEvent(e.Name, e.Data) })
	}

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "papierleicht",
		Width:          1440,
		Height:         900,
		MinWidth:       900,
		MinHeight:      600,
		EnableFileDrop: true,
		Mac: application.MacWindow{
			// Keep native traffic lights; the page head fills the titlebar row.
			TitleBar: application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(244, 241, 234),
		URL:              "/",
	})
	// Native file drops land on the tiles that also open the file picker; the
	// frontend marks them with data-file-drop-target and these IDs.
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		target := event.Context().DropTargetDetails()
		if target == nil {
			return
		}
		switch target.ElementID {
		case "received-file-drop":
			app.Event.Emit("received:file-drop", service.ReadReceivedDrop(event.Context().DroppedFiles()))
		case "bank-csv-drop", "bank-csv-dialog-drop":
			app.Event.Emit("payments:csv-drop", service.ReadCSVDrop(event.Context().DroppedFiles()))
		case "bank-statement-drop":
			app.Event.Emit("bank:statement-drop", service.ReadStatementDrop(event.Context().DroppedFiles()))
		default:
			if drop, ok := drops.take(target.ElementID, event.Context().DroppedFiles()); ok {
				app.Event.Emit(editionDropEvent, drop)
			}
		}
	})
	// macOS hides the traffic lights in full screen: the frontend then moves the
	// sidebar toggle into their place.
	window.OnWindowEvent(events.Mac.WindowWillEnterFullScreen, func(*application.WindowEvent) {
		app.Event.Emit("window:fullscreen", true)
	})
	window.OnWindowEvent(events.Mac.WindowWillExitFullScreen, func(*application.WindowEvent) {
		app.Event.Emit("window:fullscreen", false)
	})
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !windowClose.needsConfirmation() {
			return
		}
		event.Cancel()
		if !windowClose.beginPrompt() {
			return
		}

		dialog := app.Dialog.Question().
			AttachToWindow(window).
			SetTitle("Ungespeicherte Änderungen").
			SetMessage("Wenn du jetzt schließt, gehen deine ungespeicherten Änderungen verloren.")
		cancel := dialog.AddButton("Abbrechen").OnClick(func() {
			windowClose.finishPrompt(false)
		})
		dialog.AddButton("Änderungen verwerfen").OnClick(func() {
			windowClose.finishPrompt(true)
			go window.Close()
		})
		dialog.SetDefaultButton(cancel)
		dialog.SetCancelButton(cancel)
		dialog.Show()
	})

	shopService.Start()
	if err = app.Run(); err != nil {
		log.Fatal(err)
	}
}

// updateProviders are the sources of updates in the order the updater asks
// them: papierleicht's server, when one is set, then GitHub itself. transport
// carries the requests to the server; matcher picks the package, nil the one
// for this system and architecture.
func updateProviders(server *url.URL, repository string, transport http.RoundTripper, matcher github.AssetMatcher) ([]updater.Provider, error) {
	var providers []updater.Provider
	if server != nil {
		viaServer, err := github.New(github.Config{
			Repository:   repository,
			BaseURL:      server.String() + "/api/updates/github",
			HTTPClient:   &http.Client{Timeout: 30 * time.Second, Transport: transport},
			AssetMatcher: matcher,
		})
		if err != nil {
			return nil, err
		}
		providers = append(providers, &updatesign.Provider{Inner: viaServer, Repository: repository, BaseURL: server.String() + "/api/updates/files", Label: "papierleicht"})
	}
	releases, err := github.New(github.Config{Repository: repository, BaseURL: updateAPIURL, AssetMatcher: matcher})
	if err != nil {
		return nil, err
	}
	return append(providers, &updatesign.Provider{Inner: releases, Repository: repository, BaseURL: updateFilesURL}), nil
}
