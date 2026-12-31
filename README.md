# game

兩人（到六人）即時對戰小遊戲，Go + WebSocket。網址：https://game.linch.uk/ 。開發與部署說明見 `CLAUDE.md`。

## 查連線紀錄

斷線時，伺服器和玩家的瀏覽器各自記下看到的狀況，兩邊用同一個 `sid` 對起來。

**log 的時間是 UTC，台灣時間要加 8 小時。** 例如台灣 20:30 斷線，要找 `12:30`。

```bash
# 把舊紀錄（部署前存下的）和目前容器的 log 合在一起
ssh linode-server '{ cat ~/game-logs/game.log 2>/dev/null; docker logs game 2>&1; }' > /tmp/game.log

grep 'ws close' /tmp/game.log | tail -30          # 最近的斷線與原因
grep '2026/12/31 12:3' /tmp/game.log              # 某個時段（UTC）發生的所有事
grep 'abc123' /tmp/game.log                       # 同一條連線：open、close、手機回報
grep -E 'slow tick|panic|game listening' /tmp/game.log   # 伺服器卡頓、當掉、重啟
```

即時看（邊玩邊看）：

```bash
ssh linode-server 'docker logs -f --tail 0 game 2>&1' | grep -E 'ws |slow tick'
```

伺服器本身有沒有出事（記憶體不足、被重啟）：

```bash
ssh linode-server 'docker inspect game --format "start={{.State.StartedAt}} restarts={{.RestartCount}} oom={{.State.OOMKilled}}"; docker stats --no-stream game; free -h'
```

`oom=` 與 `restarts=` 只反映目前這個容器，部署後會歸零。

## 三種紀錄

```
ws open sid="abc123" ip="…" play="computer" mode="mobile" ua="…iPhone…"
ws close sid="abc123" reason="no pong for 10s" after=2m5s quiet=10s fighting=true dropped=0
ws client {"sid":"abc123","code":1006,"since_msg":10400,"msg_gap":120,"frame_gap":40,"hidden":false,"hidden_ms":15000,…}
```

`ws close`（伺服器看到的）：

| 欄位 | 意思 |
|---|---|
| `reason` | 斷線原因，見下一節 |
| `after` | 這條連線維持多久 |
| `quiet` | 斷線前多久沒收到手機的任何回應 |
| `fighting` | `true`＝斷在對戰中 |
| `dropped` | 因為手機收得太慢而丟掉的畫面數（每秒 30 張） |

`ws client`（手機看到的；時間單位是毫秒，`open_s` 是秒）：

| 欄位 | 意思 |
|---|---|
| `code` | 瀏覽器看到的關閉代碼，`1006`＝沒有正常道別就斷了 |
| `since_msg` | 最後一次收到伺服器訊息到斷線隔了多久 |
| `msg_gap` | 斷線前 30 秒內，兩張畫面之間最長的間隔（正常約 33） |
| `frame_gap` | 斷線前 30 秒內，手機畫圖最長的停頓（大＝手機忙不過來） |
| `hidden` | 斷線當下網頁是否在背景 |
| `hidden_ms` | 最近一次在背景待了多久 |
| `hidden_ago` | 回到前景後過了多久，`-1`＝沒離開過 |
| `online` | 手機是否認為自己有網路 |
| `net` | 網路類型（`4g` 等）；iPhone 不提供，會是空的 |

手機斷線當下沒網路時，回報會存在瀏覽器裡，等恢復連線或下次開網頁才送，所以 `ws client` 那行的時間可能比斷線晚很多。要用 `sid` 對，不要用時間對。

## 找斷線原因

1. 從 `grep 'ws close'` 找到那個時間、`fighting=true` 的那一行，記下 `sid`。
2. `grep <sid>` 看同一條連線的 `ws open`（哪支手機）和 `ws client`（手機的狀況）。
3. 看同一時間有沒有 `slow tick`、`panic`、`game listening`。
4. 對照下表。

| 看到的狀況 | 原因 | 可以怎麼做 |
|---|---|---|
| `no pong for 10s`，`hidden_ms` 大於約 10000 | 切到背景、鎖屏、接電話超過 10 秒，伺服器主動斷線（`main.go` 的 `pongWait`） | 放寬 `pongWait`，或回到前景時自動重連 |
| `no pong` 或 `1006`，沒切背景，`msg_gap` 很大或 `online:false` | 手機網路中斷或訊號差（Wi-Fi 與行動網路切換也算） | 換網路比對；加自動重連 |
| `dropped` 很大（數百以上），`msg_gap` 大 | 網路跟得上連線、跟不上資料量 | 降低畫面傳送量 |
| `write failed: …i/o timeout` | 送資料超過 5 秒送不出去，通常是手機網路卡住 | 同網路問題 |
| `frame_gap` 很大，`dropped` 也大 | 手機畫圖太忙 | 用 `?lite` 開低畫質 |
| `page closed: … 1001` | 玩家自己重整、換頁或關掉 | 不是問題 |
| 同時間有 `slow tick`（`gap`＝伺服器停頓、`work`＝運算太久） | 伺服器忙 | 看 `docker stats`、`free -h` |
| 同時間有 `game listening` | 伺服器重啟（部署或當掉），所有人一起斷，且沒有 `ws close` | 前面若有 `panic` 是程式錯誤；否則查部署時間與 `oom` |
| 完全沒有對應的 `ws close` | 連線還沒進到遊戲伺服器，或伺服器剛重啟 | 查反向代理：`ssh linode-server 'docker logs --since 1h reverse-proxy 2>&1 \| grep /ws'` |

一次斷線只是線索。同一個原因出現好幾次，再動手改。
