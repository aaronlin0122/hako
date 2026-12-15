// Command hako is the whole application: the web server, the Windows service
// wrapper and the tray icon, in one executable.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/aaronlin0122/hako/internal/api"
	"github.com/aaronlin0122/hako/internal/app"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/backup"
	"github.com/aaronlin0122/hako/internal/comic"
	"github.com/aaronlin0122/hako/internal/config"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/setup"
	"github.com/aaronlin0122/hako/internal/tray"
	"github.com/aaronlin0122/hako/internal/update"
	"github.com/aaronlin0122/hako/internal/winsvc"
)

// version is set at build time with -ldflags "-X main.version=v0.1.0".
var version = "dev"

const usage = `hako %s

在 Windows 上，雙擊 hako.exe 就會安裝（或更新、打開）hako；移除請到「設定 → 應用程式」。

用法：
  hako service start|stop|restart             啟動、停止或重新啟動 hako 服務（需系統管理員）
  hako two-factor off 帳號 [--data …]         關掉這個帳號的兩步驟驗證（手機和復原碼都不見時）
  hako restore 備份資料夾 [--password 備份密碼] [--data …]
                                              把資料庫換回這份備份（先停掉 hako 服務；
                                              別台電腦或重灌前的備份要加上備份密碼）
  hako openapi                                輸出 API 的 OpenAPI 文件
  hako version                                顯示版本
  hako run [--data 資料夾] [--addr 位址] [--https-addr 位址]
                                              執行網站（Windows 上由服務執行；開發時在前景執行）
`

func main() {
	attachConsole()
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hako:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 && runtime.GOOS == "windows" {
		return setup.Launch(version, config.Default())
	}
	cmd := "run"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "install":
		cfg, err := parseConfig("install", args)
		if err != nil {
			return err
		}
		return setup.Install(version, cfg)
	case "uninstall":
		return setup.Uninstall(config.Default())
	case "remove":
		return removeCmd(args)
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
		setup.KeepShortcut()
		return tray.Run(tray.LocalURL(cfg.Addr))
	case "two-factor":
		return twoFactorCmd(args)
	case "restore":
		return restoreCmd(args)
	case comic.ChildCommand: // hako's own, to make a manga volume's view apart
		return comic.RunChild(args)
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

func parseConfig(name string, args []string, more ...func(*flag.FlagSet)) (config.Config, error) {
	cfg := config.Default()
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	for _, f := range more {
		f(fs)
	}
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

// serve runs the site: on Windows only as the service, elsewhere in the
// foreground until Ctrl+C.
func serve(cfg config.Config) error {
	isService, err := winsvc.IsService()
	if err != nil {
		return err
	}
	runApp := func(ctx context.Context) error { return app.Run(ctx, cfg, version) }
	if isService {
		return winsvc.Run(runApp)
	}
	if runtime.GOOS == "windows" {
		return errors.New("hako 在 Windows 上只以服務執行：雙擊 hako.exe 安裝")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runApp(ctx)
}

func serviceCmd(args []string) error {
	if len(args) == 0 {
		return errors.New("service needs one of: start, stop, restart")
	}
	switch args[0] {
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
	// The new file stays once the site answers as this version, which may
	// take minutes after an update changes the database.
	ready := func() bool { return setup.Answers(version) }
	if err := winsvc.Restart(ready, rollbackTo(exe, *previous)); err != nil {
		return err
	}
	// The new one stays running, or the previous one is back in its place:
	// either way the file is no longer needed.
	if *previous != "" {
		_ = os.Remove(*previous)
	}
	return nil
}

// removeCmd is the administrator part of uninstalling (see setup.Remove).
func removeCmd(args []string) error {
	fs := flag.NewFlagSet("remove", flag.ContinueOnError)
	wait := fs.Int("wait", 0, "要等它結束的解除安裝程式")
	purge := fs.Bool("purge", false, "連資料一起刪")
	data := fs.String("data", config.Default().DataDir, "hako 的資料夾")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return setup.Remove(*wait, *purge, *data)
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

// errNeedsAdmin: hako's data folder is open to administrators only.
var errNeedsAdmin = errors.New("需要系統管理員權限：請在開始選單的「命令提示字元」按右鍵 →「以系統管理員身分執行」，再執行一次")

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
	if _, err := os.Stat(cfg.DBPath()); errors.Is(err, fs.ErrPermission) {
		return errNeedsAdmin
	} else if err != nil {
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
		return errors.New("用法：hako restore 備份資料夾 [--password 備份密碼] [--data 資料夾]（備份資料夾像 D:\\hako 備份\\database\\2026-12-11_040000-daily）")
	}
	var passphrase string
	cfg, err := parseConfig("restore", args[1:], func(fs *flag.FlagSet) {
		fs.StringVar(&passphrase, "password", "", "備份密碼（別台電腦或重灌前做的備份才需要）")
	})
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
	held, err := app.HoldDataDir(cfg.DataDir)
	switch {
	case errors.Is(err, app.ErrDataDirInUse):
		return errors.New("hako 還在執行，請先用 hako service stop 停掉服務，再還原")
	case errors.Is(err, fs.ErrPermission):
		return errNeedsAdmin
	case err != nil:
		return err
	}
	defer held.Close()
	// Scheduled only once nothing else runs on the folder: a running hako
	// would put it in place at its next start, unasked.
	switch err := backup.SchedulePending(context.Background(), cfg.DataDir, from, filepath.Base(from), passphrase); {
	case errors.Is(err, fs.ErrPermission):
		return errNeedsAdmin
	case errors.Is(err, backup.ErrRestorePending):
		return errors.New("後台已經排了一次還原，hako 下次啟動時會做；要改用這份，請先在後台取消那一次")
	case errors.Is(err, backup.ErrPassphraseNeeded):
		return errors.New("這份備份是在別台電腦（或重灌前）做的，請加上 --password 備份密碼")
	case errors.Is(err, backup.ErrPassphraseWrong):
		return errors.New("備份密碼不對")
	case errors.Is(err, backup.ErrCopyNewer):
		return errors.New("這份備份是比較新版的 hako 做的，請先把 hako 更新到最新版再還原")
	case errors.Is(err, backup.ErrKeyElsewhere):
		return errors.New("這份備份是在別台電腦（或重灌前）做的，而且當時還沒設定備份密碼，這台電腦打不開它的金鑰")
	case err != nil:
		return fmt.Errorf("這份備份不能用：%w", err)
	}
	r, err := backup.ApplyPending(cfg.DataDir, cfg.CertDir(), cfg.CoverDir())
	if err != nil {
		return fmt.Errorf("沒有還原：%w", err)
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
