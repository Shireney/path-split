package types

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

var (
	Version          = "v1.0.9"
	GitHubOwner      = "Shireney"
	GitHubRepo       = "path-split"
	ExitingForUpdate bool
	createNoWindow   = uint32(0x08000000)
)

// ReleaseInfo 版本信息
type ReleaseInfo struct {
	HasRelease     bool   `json:"hasRelease"`
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	DownloadURL    string `json:"downloadURL"`
	ReleaseNotes   string `json:"releaseNotes"`
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	Body    string `json:"body"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

type DownloadResult struct {
	FileName string `json:"fileName"`
	FilePath string `json:"filePath"`
}

type DownloadProgress struct {
	Stage   string `json:"stage"`
	Percent int    `json:"percent"`
	Message string `json:"message"`
}

type ProgressFunc func(p DownloadProgress)

// CheckRelease 检查版本
func CheckRelease() (ReleaseInfo, error) {
	releaseInfo := ReleaseInfo{CurrentVersion: strings.TrimPrefix(Version, "v")}
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", GitHubOwner, GitHubRepo)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return releaseInfo, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "path-split")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return releaseInfo, err
	}
	defer resp.Body.Close()
	all, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return releaseInfo, err
	}
	if resp.StatusCode != http.StatusOK {
		return releaseInfo, fmt.Errorf("github api %d: %s", resp.StatusCode, strings.TrimSpace(string(all)))
	}
	var release githubRelease
	if err := json.Unmarshal(all, &release); err != nil {
		return releaseInfo, err
	}
	latest := strings.TrimPrefix(release.TagName, "v")
	releaseInfo.LatestVersion = latest
	releaseInfo.ReleaseNotes = strings.TrimSpace(release.Body)
	releaseInfo.HasRelease = compareVersion(releaseInfo.CurrentVersion, releaseInfo.LatestVersion) > 0
	// 自动更新下载 NSIS setup，安装时弹出界面（同 DBX）
	for _, asset := range release.Assets {
		name := strings.ToLower(asset.Name)
		if strings.Contains(name, "setup") && strings.HasSuffix(name, ".exe") {
			releaseInfo.DownloadURL = asset.BrowserDownloadURL
			break
		}
	}
	return releaseInfo, nil
}

func DownloadRelease(url string, onProgress ProgressFunc) (DownloadResult, error) {
	result := DownloadResult{}
	if strings.TrimSpace(url) == "" {
		return result, errors.New("下载地址为空")
	}
	emit := func(percent int, msg string) {
		if onProgress != nil {
			if percent < 0 {
				percent = 0
			}
			if percent > 100 {
				percent = 100
			}
			onProgress(DownloadProgress{Stage: "download", Percent: percent, Message: msg})
		}
	}
	emit(0, "开始下载")
	dir := filepath.Join(os.TempDir(), "path-split-release")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return result, err
	}
	name := filepath.Base(strings.Split(url, "?")[0])
	if name == "" || name == "." || name == "/" {
		name = "path-split-setup.exe"
	}
	dest := filepath.Join(dir, name)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return result, err
	}
	req.Header.Set("User-Agent", "path-split")
	client := &http.Client{Timeout: 15 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("download failed: %d", resp.StatusCode)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return result, err
	}
	total := resp.ContentLength
	var written int64
	buf := make([]byte, 32*1024)
	lastPct := -1
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = f.Close()
				_ = os.Remove(tmp)
				return result, werr
			}
			written += int64(n)
			if total > 0 {
				pct := int(written * 100 / total)
				if pct != lastPct {
					lastPct = pct
					emit(pct, "正在下载")
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
			return result, readErr
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return result, err
	}
	_ = os.Remove(dest)
	if err := os.Rename(tmp, dest); err != nil {
		return result, err
	}
	emit(100, "下载完成")
	result.FileName = name
	result.FilePath = dest
	return result, nil
}

// ApplyRelease 复制一份 updater 到 Temp 再启动，避免占用安装目录的 path-split.exe
// 子进程参数：--apply-update <setupPath> <parentPid> <installDir>
func ApplyRelease(setupPath string) error {
	setupPath = strings.TrimSpace(setupPath)
	if setupPath == "" {
		return errors.New("安装路径为空")
	}
	if _, err := os.Stat(setupPath); err != nil {
		return fmt.Errorf("安装包不存在: %w", err)
	}
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return err
	}

	// 必须从 Temp 跑 updater，否则 NSIS 无法覆盖 D:\path-split\path-split.exe
	updater := filepath.Join(os.TempDir(), "path-split-updater.exe")
	if err := copyFile(exePath, updater); err != nil {
		return fmt.Errorf("复制更新进程失败: %w", err)
	}

	cmd := exec.Command(
		updater,
		"--apply-update",
		setupPath,
		strconv.Itoa(os.Getpid()),
		filepath.Dir(exePath),
	)
	ExitingForUpdate = true
	cmd.Dir = os.TempDir()
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
		// CREATE_NO_WINDOW | CREATE_NEW_PROCESS_GROUP | CREATE_BREAKAWAY_FROM_JOB
		CreationFlags: createNoWindow | 0x00000200 | 0x01000000,
	}
	return cmd.Start()
}

// RunApplyUpdate 由 main 在 --apply-update 时调用（独立进程，主程序退出后继续）
func RunApplyUpdate(setupPath, parentPidStr, installDir string) {
	logPath := filepath.Join(os.TempDir(), "path-split-update.log")
	logf := func(format string, args ...any) {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return
		}
		defer f.Close()
		_, _ = fmt.Fprintf(f, time.Now().Format("15:04:05")+" "+format+"\n", args...)
	}

	logf("updater start setup=%s pid=%s dir=%s self=%d", setupPath, parentPidStr, installDir, os.Getpid())
	parentPid, _ := strconv.Atoi(parentPidStr)
	for i := 0; i < 90; i++ {
		if parentPid <= 0 || !pidAlive(parentPid) {
			break
		}
		time.Sleep(time.Second)
	}
	if parentPid > 0 && pidAlive(parentPid) {
		logf("parent still alive, killing pid=%d", parentPid)
		_, _ = runHidden("taskkill", "/F", "/PID", strconv.Itoa(parentPid), "/T")
	}
	logf("parent gone")

	exe := filepath.Join(installDir, "path-split.exe")
	// 不会误杀 Temp 里的 path-split-updater.exe
	killOut, killErr := runHidden("taskkill", "/F", "/IM", "path-split.exe", "/T")
	logf("taskkill im: err=%v out=%s", killErr, killOut)
	unlockExe(exe, logf)

	// 静默装回原目录。/D= 必须是最后一个参数，且不要加引号
	logf("running setup /S /D=%s", installDir)
	cmd := exec.Command(setupPath, "/S", "/D="+installDir)
	cmd.Dir = filepath.Dir(setupPath)
	cmd.SysProcAttr = hiddenProc()
	err := cmd.Run()
	logf("setup done err=%v", err)
	if err != nil {
		logf("setup failed or cancelled, abort restart")
		return
	}

	_ = os.Remove(exe + ".old")
	if _, err := os.Stat(exe); err != nil {
		logf("exe missing after setup: %v", err)
		return
	}
	start := exec.Command(exe)
	start.Dir = installDir
	if err := start.Start(); err != nil {
		logf("restart failed: %v", err)
		return
	}
	logf("restarted ok")
}

func hiddenProc() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

func runHidden(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = hiddenProc()
	b, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(b)), err
}

// unlockExe 等文件句柄释放；仍占用则改名（Windows 允许对正在运行的 exe 改名）
func unlockExe(exe string, logf func(string, ...any)) {
	bak := exe + ".old"
	deadline := time.Now().Add(45 * time.Second)
	for {
		f, err := os.OpenFile(exe, os.O_WRONLY, 0)
		if err == nil {
			_ = f.Close()
			logf("exe writable")
			return
		}
		if os.IsNotExist(err) {
			logf("exe already gone")
			return
		}
		_ = os.Remove(bak)
		if rerr := os.Rename(exe, bak); rerr == nil {
			logf("renamed locked exe to %s", bak)
			return
		}
		if time.Now().After(deadline) {
			logf("exe still locked: %v", err)
			return
		}
		time.Sleep(400 * time.Millisecond)
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}

func compareVersion(current, latest string) int {
	currents, latests := versionParts(current), versionParts(latest)
	c := len(currents)
	if len(latests) > c {
		c = len(latests)
	}
	for i := 0; i < c; i++ {
		var ci, li int
		if i < len(currents) {
			ci = currents[i]
		}
		if i < len(latests) {
			li = latests[i]
		}
		if ci > li {
			return -1
		}
		if ci < li {
			return 1
		}
	}
	return 0
}

func versionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.Index(v, "-+"); i >= 0 {
		v = v[:i]
	}
	segs := strings.Split(v, ".")
	out := make([]int, 0, len(segs))
	for _, seg := range segs {
		atoi, err := strconv.Atoi(seg)
		if err != nil {
			continue
		}
		out = append(out, atoi)
	}
	return out
}
