package main

import (
	"embed"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"katmusic/internal/config"
	"katmusic/services"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var trayIcon []byte

// version is set at build time: -ldflags "-X main.version=0.2.0".
var version = "dev"

func main() {
	preferX11OnWayland()

	dir, err := config.Dir()
	if err != nil {
		log.Fatal(err)
	}
	cfg := config.Open(dir)
	c := cfg.Get()

	playerSvc := services.NewPlayerService(cfg)
	uiSvc := services.NewUIService(cfg)
	uiSvc.Version = version
	uiSvc.MpvVersion = func() string { return services.MpvVersion(playerSvc) }
	libSvc := services.NewLibraryService(dir)
	playerSvc.OnDuration = services.RecordDuration(libSvc)
	services.SetGainSource(playerSvc, services.TrackGain(libSvc))
	libSvc.OnGain = func(paths []string) { services.GainChanged(playerSvc, paths) }
	playlistSvc := services.NewPlaylistService(libSvc, playerSvc)
	bookSvc := services.NewBookService(libSvc, playerSvc)
	services.AttachBooks(playerSvc, bookSvc)
	tagSvc := services.NewTagService(libSvc, playerSvc)
	mediaBridge := services.NewMediaBridge(playerSvc, uiSvc, cacheDir())
	// Explorer launches katMusic once per selected file: open them together.
	opener := services.NewOpenBatcher(400*time.Millisecond, func(paths []string) {
		services.OpenPaths(paths, playerSvc)
	})

	app := application.New(application.Options{
		Name:        "katMusic",
		Description: "A music player with a floating mini bar",
		Services: []application.Service{
			application.NewService(playerSvc),
			application.NewService(uiSvc),
			application.NewService(libSvc),
			application.NewService(playlistSvc), // after libSvc: shares its database
			application.NewService(bookSvc),     // after libSvc, too; stops first and saves the book position
			application.NewService(tagSvc),
		},
		// A second launch (e.g. "Open with" from the file manager) hands its
		// files to this instance and exits.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.katmusic.app",
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				var args []string
				if len(d.Args) > 1 {
					args = d.Args[1:]
				}
				if paths := services.PathsFromArgs(args, d.WorkingDir); len(paths) > 0 {
					opener.Add(paths)
				} else {
					uiSvc.ShowMain()
				}
			},
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: services.ArtMiddleware(),
		},
		OnShutdown: func() {
			mediaBridge.Close()
			if err := cfg.Save(); err != nil {
				slog.Error("saving config", "err", err)
			}
		},
	})

	mainOpts := application.WebviewWindowOptions{
		Name:             "main",
		Title:            "katMusic",
		Width:            1100,
		Height:           720,
		MinWidth:         services.MainMinWidth,
		MinHeight:        services.MainMinHeight,
		Frameless:        true,
		EnableFileDrop:   true,
		BackgroundColour: services.WindowBackground(c.Theme),
		URL:              "/",
	}
	if r := c.MainWindow; r.Valid() {
		mainOpts.Width, mainOpts.Height = r.W, r.H
		mainOpts.InitialPosition = application.WindowXY
		mainOpts.X, mainOpts.Y = r.X, r.Y
	}
	mainWin := app.Window.NewWithOptions(mainOpts)

	miniWin := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "mini",
		Title:            "katMusic mini",
		Width:            services.MiniWidth,
		Height:           services.MiniHeight,
		MinWidth:         services.MiniWidth,
		MinHeight:        services.MiniHeight,
		MaxWidth:         services.MiniWidth,
		MaxHeight:        services.MiniHeight,
		Frameless:        true,
		DisableResize:    true,
		AlwaysOnTop:      c.MiniOnTop,
		Hidden:           true,
		BackgroundColour: services.WindowBackground(c.Theme),
		URL:              "/#/mini",
		Windows: application.WindowsWindow{
			HiddenOnTaskbar: true,
		},
	})
	services.AttachWindows(uiSvc, mainWin, miniWin)

	// Linux: the saved position can only be checked and applied once the
	// window is up (on Windows the UIService does it before that).
	mainWin.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		services.PlaceMain(uiSvc)
	})

	// Closing the main window quits; the mini bar is hidden, not destroyed,
	// so it would otherwise keep the app alive.
	mainWin.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		uiSvc.Quit()
	})
	// Alt-F4 on the mini bar goes back to the full window.
	miniWin.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		uiSvc.ExitMini()
	})
	// Files dropped on the main window: playlists are imported, music is queued.
	mainWin.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		var music []string
		for _, f := range e.Context().DroppedFiles() {
			if services.IsPlaylistFile(f) {
				if _, err := playlistSvc.ImportFile(f); err != nil {
					slog.Warn("import dropped playlist", "err", err)
				}
			} else {
				music = append(music, f)
			}
		}
		if len(music) > 0 {
			if err := playerSvc.Enqueue(music); err != nil {
				slog.Warn("drop", "err", err)
			}
		}
	})

	setupTray(app, playerSvc, uiSvc)
	setupMiniMenu(app, playerSvc, uiSvc)

	// Once services are running: OS media controls (MPRIS / media keys), and
	// any files given on the command line.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go mediaBridge.Start()
		wd, _ := os.Getwd()
		// through the batcher too: with several files opened from Explorer,
		// the others arrive as second launches within a moment
		if paths := services.PathsFromArgs(os.Args[1:], wd); len(paths) > 0 {
			opener.Add(paths)
		}
	})

	if c.StartInMini {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			services.StartInMini(uiSvc)
		})
	}

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func setupTray(app *application.App, p *services.PlayerService, ui *services.UIService) {
	menu := application.NewMenu()
	menu.Add("Play / Pause").OnClick(func(*application.Context) { p.TogglePause() })
	menu.Add("Next").OnClick(func(*application.Context) { p.Next() })
	menu.Add("Previous").OnClick(func(*application.Context) { p.Prev() })
	menu.AddSeparator()
	menu.Add("Full window").OnClick(func(*application.Context) { ui.ExitMini() })
	menu.Add("Mini bar").OnClick(func(*application.Context) { ui.EnterMini() })
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { ui.Quit() })

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("katMusic")
	tray.SetMenu(menu)
	tray.OnClick(func() { ui.ToggleMini() })
}

// setupMiniMenu registers the native right-click menu used by the mini bar
// (CSS: --custom-contextmenu: mini). An HTML menu wouldn't fit in a 32px window.
func setupMiniMenu(app *application.App, p *services.PlayerService, ui *services.UIService) {
	m := application.NewContextMenu("mini")
	m.Add("Play / Pause").OnClick(func(*application.Context) { p.TogglePause() })
	m.Add("Next").OnClick(func(*application.Context) { p.Next() })
	m.Add("Previous").OnClick(func(*application.Context) { p.Prev() })
	m.AddSeparator()
	onTop := m.AddCheckbox("Always on top", ui.MiniOnTop()).OnClick(func(ctx *application.Context) {
		ui.SetMiniOnTop(ctx.ClickedMenuItem().Checked())
	})
	m.Add("Full window").OnClick(func(*application.Context) { ui.ExitMini() })
	m.AddSeparator()
	m.Add("Quit").OnClick(func(*application.Context) { ui.Quit() })
	m.Update()
	// follow changes made on the Settings page
	app.Event.On(services.EventSettings, func(e *application.CustomEvent) {
		if s, ok := e.Data.(services.Settings); ok && s.MiniOnTop != onTop.Checked() {
			onTop.SetChecked(s.MiniOnTop)
			m.Update()
		}
	})
}

// cacheDir is where generated files (cover art for the OS media controls) go.
func cacheDir() string {
	if d, err := os.UserCacheDir(); err == nil {
		return filepath.Join(d, "katMusic")
	}
	return filepath.Join(os.TempDir(), "katMusic")
}

// preferX11OnWayland makes GTK use XWayland when running under Wayland,
// because Wayland compositors ignore "always on top" requests from apps and
// the mini bar depends on it. Set KATMUSIC_WAYLAND=1 to keep native Wayland.
func preferX11OnWayland() {
	if runtime.GOOS != "linux" || os.Getenv("KATMUSIC_WAYLAND") == "1" {
		return
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" && os.Getenv("DISPLAY") != "" && os.Getenv("GDK_BACKEND") == "" {
		os.Setenv("GDK_BACKEND", "x11")
	}
}
