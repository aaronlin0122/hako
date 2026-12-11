// Command hako is the whole application: the web server, the Windows service
// wrapper and the tray icon, in one executable.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/aaronlin0122/hako/internal/api"
	"github.com/aaronlin0122/hako/internal/app"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/backup"
	"github.com/aaronlin0122/hako/internal/config"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/tray"
	"github.com/aaronlin0122/hako/internal/update"
	"github.com/aaronlin0122/hako/internal/winsvc"
)

// version is set at build time with -ldflags "-X main.version=v0.1.0".
var version = "dev"

const usage = `hako %s

用法：
  hako [run] [--data 資料夾] [--addr 位址] [--https-addr 位址]
                                              在前景執行網站
  hako service install [--data …] [--addr …] [--https-addr …]
                                              安裝成 Windows 服務（需系統管理員）
  hako service uninstall|start|stop|restart   管理 Windows 服務
  hako tray [--addr …]                        顯示系統匣圖示
  hako two-factor off 帳號 [--data …]         關掉這個帳號的兩步驟驗證（手機和復原碼都不見時）
  hako restore 備份資料夾 [--data …]          把資料庫換回這份備份（先停掉 hako；換下的檔案會留著）
  hako openapi                                輸出 API 的 OpenAPI 文件
  hako version                                顯示版本
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hako:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "run"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "run":
		cfg, err := parseConfig("run", args)
		if err != nil {
			return err
		}
		return serve(cfg)
	case "service":
		return serviceCmd(args)
	case "tray":
		cfg, err := parseConfig("tray", args)
		if err != nil {
			return err
		}
		return tray.Run(tray.LocalURL(cfg.Addr))
	case "two-factor":
		return twoFactorCmd(args)
	case "restore":
		return restoreCmd(args)
	case "relaunch":
		return relaunchCmd(args)
	case "openapi":
		return printOpenAPI()
	case "version":
		fmt.Println(version)
		return nil
	case "help", "-h", "--help":
		fmt.Printf(usage, version)
		return nil
	default:
		fmt.Fprintf(os.Stderr, usage, version)
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func parseConfig(name string, args []string) (config.Config, error) {
	cfg := config.Default()
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.StringVar(&cfg.DataDir, "data", cfg.DataDir, "資料庫、快取與紀錄檔的資料夾")
	fs.StringVar(&cfg.Addr, "addr", cfg.Addr, "網站監聽的位址（這台電腦、家中網路、Tailscale）")
	fs.StringVar(&cfg.HTTPSAddr, "https-addr", cfg.HTTPSAddr, "對外 HTTPS 監聽的位址；空字串表示不開")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	abs, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return cfg, err
	}
	cfg.DataDir = abs
	return cfg, nil
}

// serve runs the site under the service manager when started by it, and in
// the foreground until Ctrl+C otherwise.
func serve(cfg config.Config) error {
	isService, err := winsvc.IsService()
	if err != nil {
		return err
	}
	runApp := func(ctx context.Context) error { return app.Run(ctx, cfg, version) }
	if isService {
		return winsvc.Run(runApp)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runApp(ctx)
}

func serviceCmd(args []string) error {
	if len(args) == 0 {
		return errors.New("service needs one of: install, uninstall, start, stop, restart")
	}
	switch args[0] {
	case "install":
		cfg, err := parseConfig("service install", args[1:])
		if err != nil {
			return err
		}
		if err := winsvc.Install(
			[]string{"run", "--data", cfg.DataDir, "--addr", cfg.Addr, "--https-addr", cfg.HTTPSAddr},
			[]string{"tray", "--addr", cfg.Addr},
		); err != nil {
			return err
		}
		if err := winsvc.Start(); err != nil {
			return err
		}
		fmt.Printf("已安裝並啟動 hako 服務。請在這台電腦打開 %s 完成第一次設定。\n", tray.LocalURL(cfg.Addr))
		return nil
	case "uninstall":
		return winsvc.Uninstall()
	case "start":
		return winsvc.Start()
	case "stop":
		return winsvc.Stop()
	case "restart":
		return restartCmd(args[1:])
	default:
		return fmt.Errorf("unknown service command %q", args[0])
	}
}

// restartCmd restarts the service. An update runs it from the new hako.exe
// with --previous, the file it replaced, to be put back if the new one does
// not start.
func restartCmd(args []string) error {
	fs := flag.NewFlagSet("service restart", flag.ContinueOnError)
	previous := fs.String("previous", "", "更新前的 hako.exe；新版本啟動不了時換回它")
	if err := fs.Parse(args); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return winsvc.Restart(rollbackTo(exe, *previous))
}

// relaunchCmd is how an update restarts a hako that runs in a console:
// the old process starts it from the new hako.exe and exits, and it starts
// hako again with the old process's arguments once that one has ended.
func relaunchCmd(args []string) error {
	fs := flag.NewFlagSet("relaunch", flag.ContinueOnError)
	previous := fs.String("previous", "", "更新前的 hako.exe；新版本啟動不了時換回它")
	pid := fs.Int("pid", 0, "要等它結束的舊 hako")
	if err := fs.Parse(args); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return winsvc.Relaunch(*pid, exe, fs.Args(), rollbackTo(exe, *previous))
}

// rollbackTo puts previous back in exe's place, moving exe aside where the
// next start reports it; nil without a previous file.
func rollbackTo(exe, previous string) func() error {
	if previous == "" {
		return nil
	}
	return func() error {
		return errors.Join(os.Rename(exe, update.FailedName(exe)), os.Rename(previous, exe))
	}
}

// twoFactorCmd turns two-step verification off for an account, for an
// owner who lost both the phone and the recovery codes. Running it needs
// access to this computer, which is the proof of ownership.
func twoFactorCmd(args []string) error {
	if len(args) < 2 || args[0] != "off" {
		return errors.New("用法：hako two-factor off 帳號 [--data 資料夾]")
	}
	cfg, err := parseConfig("two-factor off", args[2:])
	if err != nil {
		return err
	}
	if _, err := os.Stat(cfg.DBPath()); err != nil {
		return fmt.Errorf("找不到資料庫 %s，請用 --data 指定 hako 的資料夾", cfg.DBPath())
	}
	conn, err := db.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()
	// Removing needs no sealed key, so no Box.
	if err := auth.NewService(conn, nil).RemoveTwoFactor(context.Background(), args[1]); err != nil {
		return err
	}
	fmt.Printf("已關掉 %s 的兩步驟驗證，現在只要密碼就能登入。\n", args[1])
	return nil
}

// restoreCmd puts a backup in place while hako is stopped, for when it
// cannot start to do it from the admin page.
func restoreCmd(args []string) error {
	if len(args) < 1 || args[0] == "" || args[0][0] == '-' {
		return errors.New("用法：hako restore 備份資料夾 [--data 資料夾]（備份資料夾像 D:\\hako 備份\\database\\2026-12-11_040000-daily）")
	}
	cfg, err := parseConfig("restore", args[1:])
	if err != nil {
		return err
	}
	from, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(from, "hako.db")); err != nil {
		return fmt.Errorf("%s 裡沒有 hako.db，請指定 database 底下的某一份備份", from)
	}
	if err := backup.SchedulePending(context.Background(), cfg.DataDir, from, filepath.Base(from)); err != nil {
		return fmt.Errorf("這份備份不能用：%w", err)
	}
	r, err := backup.ApplyPending(cfg.DataDir, cfg.CertDir())
	if err != nil {
		return fmt.Errorf("沒有還原（hako 還在執行嗎？請先停掉服務或關掉視窗）：%w", err)
	}
	fmt.Printf("已還原 %s。換下來的檔案留在 %s。\n", r.Name, r.Aside)
	return nil
}

// printOpenAPI writes the API description used to generate the web client's
// TypeScript types.
func printOpenAPI() error {
	spec := api.New(http.NewServeMux(), api.Deps{Version: version}).OpenAPI()
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(spec)
}
