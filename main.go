package main

import (
	"embed"
	"log"
	"strings"

	"github.com/lichenxin/lemusic/internal/app"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/config.yml
var buildConfig string

//go:embed build/appicon.png
var appIconPNG []byte

func configVersion() string {
	inInfo := false
	for _, line := range strings.Split(buildConfig, "\n") {
		t := strings.TrimSpace(line)
		if !inInfo {
			if t == "info:" {
				inInfo = true
			}
			continue
		}
		if t != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			break
		}
		if strings.HasPrefix(t, "version:") {
			v := strings.TrimSpace(strings.TrimPrefix(t, "version:"))
			if i := strings.IndexAny(v, `"'`); i >= 0 {
				q := v[i]
				if j := strings.IndexByte(v[i+1:], q); j >= 0 {
					v = v[i+1 : i+1+j]
				}
			} else if fields := strings.Fields(v); len(fields) > 0 {
				v = fields[0]
			}
			v = strings.Trim(v, `"'`)
			if v != "" {
				return v
			}
		}
	}
	return "dev"
}

func main() {
	application.RegisterEvent[app.SearchProgress]("search:progress")
	application.RegisterEvent[app.SearchSourceResult]("search:source")
	application.RegisterEvent[app.SearchDone]("search:done")
	application.RegisterEvent[app.DownloadEvent]("download:event")
	application.RegisterEvent[app.DownloadDone]("download:done")
	application.RegisterEvent[app.PlayerState]("player:state")
	application.RegisterEvent[app.PlayerProgress]("player:progress")
	application.RegisterEvent[app.PlayerLyrics]("player:lyrics")
	application.RegisterEvent[app.StatusEvent]("app:status")

	app.Version = configVersion()
	svc := app.NewService()

	wailsApp := application.New(application.Options{
		Name:        "乐音乐",
		Description: "多音源音乐搜索、边下边播",
		Icon:        appIconPNG,
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyRegular,
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	svc.Attach(wailsApp)
	wailsApp.OnShutdown(svc.Shutdown)

	wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "乐音乐",
		Width:     1180,
		Height:    780,
		MinWidth:  1040,
		MinHeight: 640,
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 36,
		},
		BackgroundColour: application.NewRGB(18, 19, 24),
		URL:              "/",
	})

	// Set the runtime application icon so the Dock / taskbar icon shows even
	// when the binary is launched outside the .app bundle.
	wailsApp.SetIcon(appIconPNG)

	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}
