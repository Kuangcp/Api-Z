package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	updaterNative "github.com/egoist/mygo/plugins/updater/native"
	mygoui "github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/ui"
)

//go:embed assets/icon-256.png
var appIconPNG []byte

// applySoftwareRender turns mygo's GPU renderer off when the theme
// setting asks for it. mygo reads MYGO_GPU when it makes the first frame's
// renderer, so setting it before Run is enough; the choice applies on the
// next launch, as a window keeps the renderer it made.
func applySoftwareRender(software bool) {
	if software {
		_ = os.Setenv("MYGO_GPU", "0")
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "run" {
		os.Exit(runCLI(os.Args[2:]))
	}
	var (
		showVersion = flag.Bool("version", false, "打印版本后退出")
		dataDir     = flag.String("data-dir", "", "api-z 数据目录（默认 XDG data）")
		configDir   = flag.String("config-dir", "", "api-z 配置目录（默认 XDG config）")
		apiXHome    = flag.String("api-x-home", "", "api-x 数据目录（默认自动识别）")
		doMigrate   = flag.Bool("migrate", false, "只读识别并迁移 api-x 数据后退出")
		perfUI      = flag.Bool("perf-ui", false, "跑真实窗口渲染压测后退出（需要图形环境）")
		perfDur     = flag.Duration("perf-duration", 15*time.Second, "perf-ui 的测量时长（不含 2 秒预热）")
	)
	flag.Parse()
	if *showVersion {
		fmt.Println(app.VersionLabel())
		return
	}
	if *perfUI {
		if err := ui.RunWindowPerf(ui.WindowPerfOptions{Duration: *perfDur}); err != nil {
			log.Fatal(err)
		}
		return
	}

	paths, err := app.DefaultPaths()
	if err != nil {
		log.Fatal(err)
	}
	if *dataDir != "" || *configDir != "" {
		if *dataDir == "" {
			*dataDir = paths.DataDir
		}
		if *configDir == "" {
			*configDir = paths.ConfigDir
		}
		paths = app.PathsAt(*dataDir, *configDir)
	}
	if err := paths.Ensure(); err != nil {
		log.Fatal(err)
	}
	if err := app.InitLogs(paths.LogDir); err != nil {
		log.Printf("日志初始化失败: %v", err)
	}
	defer app.CloseLogs()

	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	src := *apiXHome
	if src == "" {
		src = app.ApiXDataDir()
	}
	var stats app.MigrateStats
	if store.Meta("migrated_from") == "" {
		if _, err := os.Stat(filepath.Join(src, "collections.db")); err == nil {
			stats, err = app.MigrateFromApiX(store, paths, src)
			if err != nil && !errors.Is(err, app.ErrDestinationNotEmpty) {
				app.LogWarn("migrate", "failed", "source", src, "err", err.Error())
			}
		} else {
			app.LogInfo("startup", "no api-x data found", "source", src)
		}
	}
	if *doMigrate {
		fmt.Printf("source=%s collections=%d folders=%d requests=%d artifacts=%d exchanges=%d environments=%d\n",
			stats.Source, stats.Collections, stats.Folders, stats.Requests,
			stats.Artifacts, stats.Exchanges, stats.Environments)
		return
	}

	tree, err := store.LoadTree()
	if err != nil {
		log.Fatal(err)
	}
	env, err := store.LoadEnvironments()
	if err != nil {
		app.LogWarn("startup", "environments load failed", "err", err.Error())
	}
	app.LogInfo("startup", "api-z start", "data", paths.DataDir, "db", paths.DBPath,
		"collections", len(tree.Collections), "requests", len(tree.Requests))

	// Remember the main window's bounds and maximized state across launches.
	mygo.App.SetWindowStateStore(windowStateStore{path: app.WindowStatePath(paths.ConfigDir)})
	themePrefs := app.LoadThemePrefs(app.ThemePath(paths.ConfigDir))
	applySoftwareRender(themePrefs.SoftwareRender)
	// Signed updates and the native update window. Development builds cannot
	// update themselves and the window says so when checked from the menu.
	mygo.Use(updaterNative.New(updater.Options{Icon: appIconPNG}))

	root := ui.NewRoot(paths, store, tree, env)
	root.SetAppIconPNG(appIconPNG)
	uiPanic := false
	mygo.App.WhenReady(func() {
		defer app.RecoverPanic("startup")
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Api-Z",
			Width:     1440,
			Height:    900,
			MinWidth:  900,
			MinHeight: 600,
			StateKey:  "main",
			Frameless: true,
			// On Linux the view clips the root to the window's corners, so
			// the window itself must be transparent for them to show the
			// desktop; macOS and Windows round the native window instead.
			Transparent:     ui.WindowRoundsInView(),
			CornerRadius:    ui.WindowCornerRadius(themePrefs),
			BackgroundColor: ui.WindowBackgroundColor(themePrefs),
			Content: mygoui.View(func(c *mygoui.Context) {
				if uiPanic {
					mygoui.Text(c, "界面渲染异常，请查看日志文件后重启应用。").Padding(24)
					return
				}
				defer func() {
					if rec := recover(); rec != nil {
						uiPanic = true
						app.LogPanic("ui", "view panic", rec)
					}
				}()
				root.View(c)
			}),
		})
		if err := win.SetIcon(appIconPNG); err != nil {
			app.LogWarn("startup", "set window icon failed", "err", err.Error())
		}
		if mygo.App.Dock != nil {
			_ = mygo.App.Dock.SetIcon(appIconPNG)
		}
		root.Attach(win)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
