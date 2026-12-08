# hako

在自己一直開著的 Windows 電腦上架的小型影音與資源網站：放動漫給朋友看，也放檔案給朋友下載。

## 安裝（Windows）

1. 從 Releases 下載 `hako.exe`，放到固定的位置，例如 `C:\Program Files\hako\`。
2. 用系統管理員身分開啟終端機，執行：

   ```
   hako.exe service install
   hako.exe service start
   ```

   hako 會以 Windows 服務執行，開機自動啟動，當掉會自己重開。登入後右下角會出現 hako 圖示。
3. 在這台電腦打開 <http://localhost:8080>，建立管理員帳號並選好媒體庫的位置。

資料（資料庫、紀錄檔）放在 `%ProgramData%\hako`。可以用環境變數 `HAKO_DATA` 和 `HAKO_ADDR` 改位置和連接埠。

移除：`hako.exe service stop`，再 `hako.exe service uninstall`。

## 開發

規則和指令都在 [CLAUDE.md](CLAUDE.md)。
