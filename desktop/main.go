package main

import (
	"context"
	_ "embed"
	"log"
	"runtime"

	"rill-desktop/internal/api"
	"rill-desktop/internal/app"
	"rill-desktop/internal/config"
	"rill-desktop/internal/shell"
	"rill/embedded"

	"github.com/egoist/mygo"
	"github.com/oneo-me/onevra/source/components"
)

//go:embed assets/icon.png
var appIconPNG []byte

func main() {
	mygo.App.SetName("Rill")

	cfgPath := app.DefaultConfigPath()
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Printf("rill-desktop: load config %s: %v", cfgPath, err)
		cfg = config.Default()
	}

	switch cfg.ThemeOverride {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}

	dataDir := cfg.EffectiveDataDir()
	cacheDir := cfg.EffectiveCacheDir()

	startLocal := func() (*embedded.Server, error) {
		return embedded.Start(context.Background(), embedded.Config{
			DataDir:  dataDir,
			CacheDir: cacheDir,
		})
	}

	var client api.Client
	var localSrv *embedded.Server
	var bootErr string

	if cfg.DemoMode {
		client = api.NewMockClient()
	} else {
		srv, srvErr := startLocal()
		if srvErr != nil {
			log.Printf("rill-desktop: start embedded backend failed: %v", srvErr)
			bootErr = srvErr.Error()
		} else {
			localSrv = srv
			defer localSrv.Close()
			hc, hcErr := api.NewHTTPClient(localSrv.BaseURL(), nil)
			if hcErr != nil {
				log.Printf("rill-desktop: create local http client failed: %v", hcErr)
				bootErr = hcErr.Error()
			} else {
				client = hc
			}
		}
	}

	application := app.NewApp(cfg, cfgPath, client)
	application.SetLocalPaths(dataDir, cacheDir)
	application.AttachLocalServer(localSrv)
	application.StartLocalServer = startLocal
	if bootErr != "" {
		application.SetLocalBootError(bootErr)
	}

	leftWidth := int(cfg.SidebarWidth)
	if leftWidth <= 0 {
		leftWidth = 240
	}

	mygo.App.SetMenu(application.BuildAppMenu())
	mygo.App.WhenReady(func() {
		if runtime.GOOS == "darwin" && len(appIconPNG) > 0 {
			if err := mygo.App.Dock.SetIcon(appIconPNG); err != nil {
				log.Printf("rill-desktop: set dock icon failed: %v", err)
			}
		}
		sh := shell.NewShell(shell.ShellOptions{
			Title:                  "Rill",
			Width:                  1220,
			Height:                 800,
			MinWidth:               920,
			MinHeight:              620,
			StateKey:               "rill-main",
			LeftWidth:              leftWidth,
			LeftMinWidth:           200,
			LeftMaxWidth:           360,
			LeftCollapsed:          cfg.SidebarCollapsed,
			LeftToggleTrailing:     true,
			LeftToggleBeforeHeader: true,
			Left:                   application.BuildShellLeft,
			LeftHeader:             application.BuildShellLeftHeader,
			LeftToolbar:            application.BuildShellLeftToolbar,
			ContentTitle:           application.BuildShellContentTitle,
			Content:                application.BuildShellContent,
			Theme:                  application.ThemeResolver,
			Toasts: components.ToastOptions{
				Placement: components.ToastTopEnd,
			},
		})

		application.AttachShell(sh)
		application.Bootstrap()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
