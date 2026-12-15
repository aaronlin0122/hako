# hako

## 安裝（Windows）

1. 從 Releases 下載 `hako.exe`，雙擊它。
2. 按「安裝」，Windows 問是否允許變更時按「是」。

   hako 會裝到 `C:\Program Files\hako`，以 Windows 服務執行：開機自動啟動，當掉會自己重開。右下角會出現 hako 圖示，開始選單也搜得到 hako。
3. 裝好後按「開啟 hako」，在瀏覽器建立管理員帳號並選好資源資料夾的位置。下載的 `hako.exe` 可以刪掉。

之後 hako 會在後台的「設定 → 系統」自己更新。資料（資料庫、紀錄檔）放在 `%ProgramData%\hako`，只有系統管理員打得開。hako 沒辦法啟動時，原因會寫在「事件檢視器 → Windows 記錄 → 應用程式」，來源是 hako。

後台只能在家裡開：用這台電腦、家中網路或 Tailscale。從家裡用 http 開時，網址請用這台電腦的 IP、電腦名稱、`localhost` 或 Tailscale 名稱，例如 `http://192.168.1.20:8080`，不要用網域名稱。

好友從外面連，請用 hako 自己的 https 網址。Tailscale Funnel、cloudflared 或反向代理（在這台電腦上，或家裡、tailnet 裡的其他電腦上）轉進來的連線，hako 都當作來自網路；這台電腦上的 `tailscale serve` 給自己 tailnet 裡的裝置用沒問題。`netsh interface portproxy` 或 `tailscale serve --tcp` 這類只轉 TCP、不加標頭的轉送，hako 分不出連線從哪來，會當成這台電腦自己，請不要用。

移除：「設定 → 應用程式 → 已安裝的應用程式」找到 hako，按「解除安裝」。資料預設保留，要一起刪就勾選；資源資料夾裡的檔案不會被刪。

## 開發

規則和指令都在 [CLAUDE.md](CLAUDE.md)。
