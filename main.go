package main

import (
	"changeme/internal/types"
	"embed"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Wails uses Go's `embed` package to embed the frontend files into the binary.
// Any files in the frontend/dist folder will be embedded into the binary and
// made available to the frontend.
// See https://pkg.go.dev/embed for more information.

//go:embed all:frontend/dist
var assets embed.FS

//go:embed assets/tray/split.png
var trayIcon []byte

//go:embed build/appicon.png
var appIcon []byte

func init() {
	// Register a custom event whose associated data type is string.
	// This is not required, but the binding generator will pick up registered events
	// and provide a strongly typed JS/TS API for them.
	application.RegisterEvent[string]("time")
}

// main function serves as the application's entry point. It initializes the application, creates a window,
// and starts a goroutine that emits a time-based event every second. It subsequently runs the application and
// logs any error that might occur.
func main() {
	// 更新子进程：不启动 UI，只负责静默安装并拉起新版本
	if len(os.Args) >= 4 && os.Args[1] == "--apply-update" {
		types.RunApplyUpdate(os.Args[2], os.Args[3], os.Args[4])
		return
	}

	// Create a new Wails application by providing the necessary options.
	// Variables 'Name' and 'Description' are for application metadata.
	// 'Assets' configures the asset server with the 'FS' variable pointing to the frontend files.
	// 'Bind' is a list of Go struct instances. The frontend has access to the methods of these instances.
	// 'Mac' options tailor the application when running an macOS.
	app := application.New(application.Options{
		Name:        "path-split",
		Description: "路径分流",
		Icon:        appIcon,
		Services: []application.Service{
			application.NewService(&App{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// Create a new window with the necessary options.
	// 'Title' is the title of the window.
	// 'Mac' options tailor the window when running on macOS.
	// 'BackgroundColour' is the background colour of the window.
	// 'URL' is the URL that will be loaded into the webview.
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "path-split", // 任务栏缩略图标题跟这个走；系统仍可能缓存旧名，需取消固定后重开
		// Window sized to the golden ratio (1000 / 618 ≈ 1.618).
		Width:     1000,
		Height:    618,
		MinWidth:  640,
		MinHeight: 480,
		Frameless: true,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
	})

	// Create a goroutine that emits an event containing the current time every second.
	// The frontend can listen to this event and update the UI accordingly.
	go func() {
		for {
			now := time.Now().Format(time.RFC1123)
			app.Event.Emit("time", now)
			time.Sleep(time.Second)
		}
	}()
	var quitting bool
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if quitting || types.ExitingForUpdate {
			return
		}
		window.Hide()
		event.Cancel()
	})
	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("path-split")
	menu := application.NewMenu()
	startItem := menu.Add("启动")
	stopItem := menu.Add("停止")
	refreshStartItem := func() {
		st := types.GetListenData()
		if st.ListenStatus {
			startItem.SetLabel("运行中·:" + strconv.Itoa(st.ListenPort))
			startItem.SetEnabled(false)
			stopItem.SetEnabled(true)
			return
		}
		stopItem.SetEnabled(false)
		config, err := types.LoadConfig()
		if err != nil {
			startItem.SetLabel("启动·加载配置失败")
			startItem.SetEnabled(false)
			return
		}
		port := config.ListenPort
		if port <= 0 || port > 65535 {
			startItem.SetLabel("启动·端口配置错误")
			startItem.SetEnabled(false)
			return
		}
		startItem.SetLabel("启动·" + strconv.Itoa(port))
		startItem.SetEnabled(true)
	}
	startItem.OnClick(func(context *application.Context) {
		config, err := types.LoadConfig()
		if err != nil {
			app.Dialog.Error().SetTitle("启动失败").SetMessage("加载配置失败:" + err.Error()).Show()
			return
		}
		st := types.Start(config)
		if !st.ListenStatus {
			app.Dialog.Info().SetTitle("启动失败").SetMessage(st.ListenMessage).Show()
		}
		app.Event.Emit("listen:updated", st)
		refreshStartItem()
	})

	stopItem.OnClick(func(context *application.Context) {
		listen := types.Close()
		app.Event.Emit("listen:updated", listen)
		refreshStartItem()
	})

	menu.Add("退出").OnClick(func(ctx *application.Context) {
		quitting = true
		app.Quit()
	})
	tray.SetMenu(menu)
	tray.AttachWindow(window).WindowOffset(2)
	tray.OnRightClick(func() {
		refreshStartItem()
		tray.ShowMenu()
	})
	// Run the application. This blocks until the application has been exited.
	err := app.Run()

	// If an error occurred while running the application, log it and exit.
	if err != nil {
		log.Fatal(err)
	}
}
