# AirBox · 随手传

[简体中文](README.md) · **English**

**Share photos, files, text, and links between your iPhone and Windows PC over a trusted local network.** AirBox runs on your PC. On your iPhone, all you need is Safari. No cloud account, desktop WeChat login, or dedicated iPhone app is required.

## Why I built AirBox

Sometimes I just want to send a photo, a document, or a video link to my PC. Signing in to WeChat on Windows for one file felt like extra work. So did saving a photo to my camera roll just to upload it again.

With AirBox, the inbox lives on my PC. It can start quietly when I sign in to Windows. When I find something on my phone that I want to use later, I tap **Share → Send to AirBox**. I can open the inbox on my PC whenever I need the file.

## Share directly from iPhone apps

Safari lets you browse your history and send files in both directions. An optional Apple shortcut adds **Send to AirBox** to the iOS share sheet so you can send content without leaving the app you're using.

| What you have | How to send it |
| --- | --- |
| A PDF or photo in WeChat | Choose **Open in Other Apps** or the system Share button when available, then **Send to AirBox**. |
| A webpage, video link, or text | Run the same shortcut. It sends text and makes web links clickable on your PC. |
| Something you can only copy | Copy it and run the shortcut manually with the clipboard fallback enabled. |
| A screenshot or file on your PC | Press `Ctrl+V` in AirBox to send a screenshot, or drag a file into the window. |

**[Set up one shortcut for links, text, photos, and files →](SHORTCUTS.en.md)**

The shortcut appears in the iOS share sheet. WeChat's internal list of contacts is separate. If the source app offers neither sharing nor copying, AirBox cannot read that content directly.

## First-time setup

The AirBox interface is currently in Chinese. This guide includes the labels you'll see on screen.

1. **Start AirBox on Windows.** [Build AirBox.exe](#build-on-windows), then double-click it. Ethernet on your PC and Wi-Fi on your phone work together if the devices can reach each other. Allow firewall access only on trusted networks.
2. **Pair your iPhone.** On the PC, select **手机配对** (Pair phone). Scan the QR code labeled **固定入口** (Stable address) with the iPhone camera and open it in Safari. The code works once and expires after three minutes. AirBox pairs one phone at a time. Pairing again replaces the previous credentials and invalidates the old shortcut upload URL.
3. **Add it to your Home Screen.** In a regular Safari tab, choose **Share → Add to Home Screen**. If you see **Open as Web App**, turn it off to reuse Safari's pairing cookie.
4. **Optional: set up sharing.** On your phone, tap **快捷发送** (Quick send) and follow the [shortcut guide](SHORTCUTS.en.md). The private upload URL contains a key. Hide it in screenshots and keep it out of shared shortcuts.

### Start automatically at Windows sign-in

Keep `AirBox.exe` and [Startup.ps1](Startup.ps1) together in a permanent folder. Open PowerShell there and run this once.

```powershell
.\Startup.ps1
```

The script creates a shortcut in the current user's Startup folder. AirBox will start in the background without opening a browser when that user signs in. Run `.\Startup.ps1 -Disable` to disable future launches. The current session will keep running.

### How your iPhone reconnects

Your PC keeps the pairing credentials, and Safari stores a cookie for the paired address. **Tap the Home Screen icon to reconnect without scanning again** while that address is reachable and the cookie remains valid. A configured shortcut can upload directly without opening Safari first.

- **Wi-Fi connects after Windows starts.** AirBox checks network interfaces every 10 seconds. An active page retries when the connection drops.
- **Your PC gets a new IP address.** The stable address uses `computer-name.local:47861`. If local names don't resolve, use the IP address on the pairing screen and consider a DHCP reservation on your router. If you paired an older version by IP, open the original page and choose **快捷发送 → 打开固定地址** to transfer the pairing.
- **Your phone locks or Safari pauses.** Reopen the page to catch up. AirBox has no persistent iPhone background connection or push notifications. Clearing cookies, changing browsers, or letting the credentials expire can require pairing again.

### Can I close the browser?

**Yes.** AirBox keeps receiving files on Windows even after you close the tab or quit the browser. Double-click the executable or open the [desktop inbox](http://127.0.0.1:47861/) on that PC. Choosing **退出** (Quit) stops the service and interrupts transfers. Your PC must be awake and powered on to receive files.

### Why does my phone say “AirBox 已更新”?

After you replace the Windows executable, an old tab may still show the previous interface. The banner invites you to reload the AirBox page and tries to preserve the text in your draft. It does not install an iOS update.

## The Windows inbox

Attachments go to `D:\AirBoxData` by default. On PCs without a D drive, AirBox uses `%LOCALAPPDATA%\AirBox\Files`. Before the first launch, you can set the user environment variable `AIRBOX_DATA_DIR` to an absolute path for a dedicated local folder. Once you have files, changing the path or renaming files in Explorer can break the links in your history.

| Desktop control | What it does |
| --- | --- |
| 打开文件 · Open file | Opens a saved image, document, audio file, or video in its default Windows app without another download. For programs and scripts, use Show in folder. |
| 所在文件夹 · Show in folder | Selects the saved attachment in File Explorer. |
| 移动到… · Move to | Verifies the copy in the selected destination, then removes the inbox file and its message. |
| 另存副本 · Save a copy | Downloads another copy through the browser and keeps the inbox file. |
| 存储管理 · Storage | Shows disk usage and lets you move one or more attachments to the Recycle Bin. |

- **Upgrading from older versions.** AirBox migrates ID-based attachments, checks sizes and SHA-256 hashes, updates the history, and removes the old copies only after verification. Pairing data and history stay in their original location.
- **Filenames.** AirBox keeps the supplied name, replaces invalid Windows characters, and adds `(2)`, `(3)`, and so on for duplicates. When a shortcut sends raw bytes without a name, AirBox uses a timestamp and the detected extension.
- **Retention.** Automatic cleanup is off by default. Choose 7 or 30 days to enable hourly checks. AirBox moves attachments to the Recycle Bin only when both the received and modified dates exceed the limit. It removes the corresponding messages and keeps text messages. Recycled files can still occupy disk space.
- **Editing.** Sending a PC file leaves its source in place. Editing the inbox copy changes what your phone downloads. If an editor replaces the file with a new one under the same name, AirBox refuses to serve the replacement as the original.
- **Phone access.** Your phone can preview and download attachments. Desktop file management and launching Windows apps are available only on the PC.

## Preview and copy images

- Tap a thumbnail to enlarge it. Choose **下载原图** to download the original. Previously received photos work too.
- On the [desktop page](http://127.0.0.1:47861/), pasting a screenshot or dropping a file sends it immediately. For text, press `Enter` to send or `Shift+Enter` for a new line.
- Choose **复制图片** (Copy image), or open the large preview and press `Ctrl+C`. Paste into an editor or chat with `Ctrl+V`. AirBox copies PNG pixels, so animation becomes a still frame. If clipboard access is blocked, try the browser's right-click **Copy image** command.
- Drag a thumbnail or a large preview into an app that accepts browser drops. If the receiving app gets a link, use Copy image or download the original instead.
- JPEG, PNG, GIF, WebP, BMP, and AVIF previews depend on browser support. On Windows, AirBox can use PowerShell and installed image codecs to generate JPEG previews of HEIC files on demand. You can always download the unchanged original.

## Privacy and limits

**Use AirBox only on trusted networks.** HTTP traffic is unencrypted and can be intercepted or altered. AirBox listens on loopback and private IPv4 addresses, including some VPN interfaces. Do not forward its port to the internet. Local browsers can access desktop controls, so AirBox is best suited to a single-user PC.

Unencrypted messages, preferences, and pairing credentials live in `%LOCALAPPDATA%\AirBox`. Check Windows permissions on the separate attachment folder. Chat shows the latest 100 entries. Storage lists all managed attachments. Text is limited to 64 KiB per message. Files stream to disk without an application quota. Interrupted transfers cannot resume.

## Build on Windows

Install the Go version specified in [go.mod](go.mod). Run these commands from the project directory. The first build downloads the QR code dependency.

```powershell
go test ./...
go vet ./...
go build -trimpath -ldflags="-s -w -H windowsgui" -o AirBox.exe .
```

Tests cover pairing, expiration, replay protection, transfers in both directions, restarts, migration, shortcut uploads, and key invalidation. See [QR-LICENSE.txt](QR-LICENSE.txt) and [GO-LICENSE.txt](GO-LICENSE.txt) for third-party licenses.
