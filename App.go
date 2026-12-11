package main

import (
	"changeme/internal/types"
	"changeme/internal/utils"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type App struct{}

func init() {
	application.RegisterEvent[types.LogColumn]("log:updated")
	application.RegisterEvent[types.DownloadProgress]("release:progress")
}
func (app *App) SaveConfigs(config types.ConfigData) utils.Result[bool] {
	result, err := types.SaveConfig(config)
	if err != nil {
		return utils.Error[bool](4001, "Failed to save configs, err: "+err.Error())
	}
	return utils.Success(result, "Configs saved successfully")
}

func (app *App) LoadConfigs() utils.Result[types.ConfigData] {
	result, err := types.LoadConfig()
	if err != nil {
		return utils.Error[types.ConfigData](4001, "Failed to load configs, err: "+err.Error())
	}
	return utils.Success[types.ConfigData](result, "Configs loaded successfully")
}

func (app *App) Start(config types.ConfigData) utils.Result[types.Listen] {
	start := types.Start(config)
	if !start.ListenStatus {
		return utils.Error[types.Listen](4001, start.ListenMessage)
	}
	return utils.Success[types.Listen](start, "启动成功")
}

func (app *App) Close() utils.Result[types.Listen] {
	stop := types.Close()
	if stop.ListenStatus {
		return utils.Error[types.Listen](4001, stop.ListenMessage)
	}
	return utils.Success[types.Listen](stop, "已停止")
}

func (app *App) GetListenData() utils.Result[types.Listen] {
	return utils.Success[types.Listen](types.GetListenData(), "Get listen data successfully")
}

func (app *App) GetLogs() utils.Result[[]types.LogColumn] {
	return utils.Success[[]types.LogColumn](types.GetLogColumns(), "Get logs successfully")
}

func (app *App) GetDetailLog(id int) utils.Result[types.Log] {
	log, err := types.DetailInfo(id)
	if err != nil {
		return utils.Error[types.Log](4001, "Failed to get log, err: "+err.Error())
	}
	return utils.Success[types.Log](log, "Get log successfully")
}

func (app *App) GetVersion() utils.Result[string] {
	return utils.Success[string](types.Version, "OK")
}

func (app *App) CheckRelease() utils.Result[types.ReleaseInfo] {
	release, err := types.CheckRelease()
	if err != nil {
		return utils.Error[types.ReleaseInfo](4001, "检查版本失败: "+err.Error())
	}
	if !release.HasRelease {
		return utils.Success[types.ReleaseInfo](release, "当前已是最新版本")
	}
	return utils.Success[types.ReleaseInfo](release, "有新版本可用")
}

func (app *App) DownloadRelease(url string) utils.Result[types.DownloadResult] {
	result, err := types.DownloadRelease(url, emitUpdateProgress)
	if err != nil {
		return utils.Error[types.DownloadResult](4001, "下载失败: "+err.Error())
	}
	return utils.Success[types.DownloadResult](result, "下载成功")

}

func (app *App) ApplyRelease(setupPath string) utils.Result[bool] {
	emitUpdateProgress(types.DownloadProgress{
		Stage:   "install",
		Message: "开始安装更新",
		Percent: 10,
	})
	if err := types.ApplyRelease(setupPath); err != nil {
		return utils.Error[bool](4001, "准备更新失败: "+err.Error())
	}
	emitUpdateProgress(types.DownloadProgress{
		Stage:   "install",
		Message: "正在安装,即将重启",
		Percent: 60,
	})
	go func() {
		time.Sleep(800 * time.Millisecond)
		emitUpdateProgress(types.DownloadProgress{
			Stage:   "install",
			Message: "重启中",
			Percent: 100,
		})
		time.Sleep(500 * time.Millisecond)
		application.Get().Quit()
		time.Sleep(2 * time.Second)
		os.Exit(0)
	}()
	return utils.Success[bool](true, "正在安装并重启")
}

func emitUpdateProgress(progress types.DownloadProgress) {
	application.Get().Event.Emit("release:progress", progress)
}
