//go:build windows

package setup

// Everything the installer's dialogs say, in one place. Like the tray and
// the command line, the dialogs are worded in Go: they show before the
// site exists or after it is gone.
const (
	textInstall   = "安裝"
	textUpdate    = "更新"
	textReinstall = "重新安裝"
	textUninstall = "解除安裝"
	textCancel    = "取消"
	textClose     = "關閉"
	textOpen      = "開啟 hako"
	textKillOld   = "關掉它並繼續"
	textUsePort   = "改用 %d"

	textShowDetails = "詳細資料"
	textHideDetails = "隱藏詳細資料"

	textInstallAsk     = "要把 hako %s 安裝到這台電腦嗎？"
	textInstallBody    = "hako 會裝到 %s，以 Windows 服務在背景執行，開機就會啟動。\n\n按「安裝」後，Windows 會請你確認系統管理員權限。"
	textInstallDetails = "資料：%s\n網址：%s\n防火牆會開放 hako，讓家中網路和 Tailscale 上的好友連得進來。"
	textInstalling     = "正在安裝 hako…"
	textUpdating       = "正在更新 hako…"
	textStepCopy       = "複製程式到 Program Files"
	textStepService    = "建立 Windows 服務"
	textStepFirewall   = "開放防火牆，讓好友連得進來"
	textStepStart      = "啟動 hako"
	textInstalled      = "hako 已經裝好了"
	textInstalledBody  = "右下角會出現 hako 的圖示，開始選單也搜得到 hako。接下來在瀏覽器建立管理員帳號、選好資源資料夾的位置。"
	textDeleteDownload = "關掉這個視窗後，下載的這個 hako.exe 會自己刪除。"
	textInstallFailed  = "hako 沒有裝好"
	textNoAnswer       = "hako 啟動後沒有回應。紀錄檔在 %s。可以再雙擊 hako.exe 試一次。"
	textRolledBack     = "新版啟動不了，已經換回原本的版本"
	textFirewallFailed = "hako 裝好了，但防火牆沒有開放：家中網路和 Tailscale 上的好友可能連不進來，這台電腦自己不受影響"
	textLaunchFailed   = "hako 打不開"

	textUserItemsFailed = "右下角圖示或開始選單捷徑沒有加好"

	textUpdateAsk          = "要把 hako 更新到 %s 嗎？"
	textUpdateBody         = "目前安裝的是 %s。更新時 hako 會重新啟動，正在看或下載的人會中斷一下。\n\n按「更新」後，Windows 會請你確認系統管理員權限。"
	textUpdated            = "hako 已更新到 %s"
	textRepairAsk          = "hako %s 沒有回應，要重新安裝嗎？"
	textRepairBody         = "這台電腦裝的就是這個版本，但 hako 現在沒有回應，可能是程式檔壞了或不見了。重新安裝會把這個檔案放回去並啟動 hako，資料不會動到。\n\n按「重新安裝」後，Windows 會請你確認系統管理員權限。"
	textRepaired           = "hako %s 已重新安裝"
	textNewerInstalled     = "這台電腦已經裝了比較新的 hako %s"
	textNewerInstalledBody = "這個檔案是 %s，比較舊，不會換上去。要退回上一版，請到後台的「設定 → 系統」。"
	textUnknownVersion     = "不明的版本"

	textOldRunning       = "舊的 hako 還在執行"
	textOldRunningBody   = "%d 連接埠被另一個 hako（%s）佔著。關掉它不會動到資料，新的 hako 裝好後會接著用同一份資料。"
	textOldNotClosed     = "關不掉舊的 hako"
	textOldNotClosedBody = "請自己關掉舊 hako 的視窗，再雙擊 hako.exe 一次。"
	textPortTaken        = "%d 連接埠被佔用了"
	textPortTakenBody    = "「%s」正在使用 %d。hako 可以改用 %d，好友在家中網路或 Tailscale 連線時，網址的連接埠也會是這個。"
	textAnotherProgram   = "另一個程式"

	textUninstallAsk      = "要解除安裝 hako 嗎？"
	textFilesOnReboot     = "%s 裡還有檔案被其他程式開著，重新開機後會刪掉。"
	textUninstallBody     = "會移除 hako 的程式、Windows 服務、右下角圖示和開始選單捷徑。\n\n資源資料夾裡的動漫和檔案不會被刪。"
	textPurgeCheck        = "同時刪除 hako 的資料：帳號、觀看紀錄和設定（%s）"
	textUninstalling      = "正在解除安裝 hako…"
	textStepRemoveService = "停止並移除 Windows 服務"
	textStepRemoveItems   = "移除防火牆規則、圖示和捷徑"
	textStepRemoveFiles   = "刪除程式"
	textStepRemoveData    = "刪除資料"
	textUninstalled       = "hako 已解除安裝"
	textDataKept          = "資料留在 %s，之後重新安裝 hako 就會接著用。不需要的話，可以自己刪掉這個資料夾。"
	textDataRemoved       = "資料也一併刪除了。資源資料夾裡的檔案都還在。"
	textPurgeSkipped      = "%s 看起來不是 hako 自己的資料夾，所以沒有刪，請自己確認後再刪。"
	textPurgeLibrary      = "資源資料夾在 %s 裡面，所以資料沒有刪，免得連資源一起刪掉。"
	textUninstallFailed   = "hako 沒有解除安裝完"
)
