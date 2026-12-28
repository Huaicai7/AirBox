# Send to AirBox from your iPhone

[简体中文](SHORTCUTS.md) · **English** · [Back to the README](README.en.md)

Set up one Apple shortcut to send a photo, file, link, or message from the iOS share sheet. Send one item at a time. Keep AirBox running on an awake PC and connect both devices to the same trusted local network.

## 1. Create the shortcut and enable sharing

1. Open your paired AirBox page in Safari and tap **快捷发送** (Quick send). Copy the entire private upload URL, including everything after the question mark. It looks like `http://computer-name.local:47861/inbox?key=YOUR_UPLOAD_KEY`. Use the address from your own screen.
2. In Apple's Shortcuts app, tap **+** and name the shortcut **Send to AirBox**.
3. Search for **Get Contents of URL** and add it. Dismiss the keyboard and search panel. If you couldn't see the info button in the empty editor, look again after adding this first action.
4. Tap **ⓘ** in the bottom toolbar, enable **Show in Share Sheet**, and tap Done or the checkmark. The top of the editor should now show a Receive action. Keep the default input types if they include images, files, URLs, and text.
5. Optionally change **If there's no input** from **Continue** to **Get Clipboard**. Running the shortcut manually will then upload your clipboard. Check it for passwords or other sensitive content first.

## 2. Route each item automatically

Place **Get Type** and **If** before the upload action. For Get Type, select the original **Shortcut Input** variable. Set If to match **Any** of the three conditions below. Delete any unused condition rows.

| Variable | Condition | Value |
| --- | --- | --- |
| Type | contains | `URL` |
| Type | contains | `Text` |
| Type | contains | `Web Page` |

Type names can vary by language. On a Chinese-language iPhone, use `URL`, `文本`, and `网页`. If an item goes down the wrong branch, temporarily add **Show Result** after Get Type to inspect the label on your device. Keep the conditions linked to Get Type.

Place one **Get Contents of URL** action inside each branch. Use the same private upload URL and set **Method** to **POST** in both. Expand **Headers** and remove every custom row, even rows with empty keys and values.

| Branch | Request Body | What to send |
| --- | --- | --- |
| If | Form | Add one **Text** field. Set the key to `item` and the value to the original **Shortcut Input** variable. |
| Otherwise | File | Change **Request Body** directly to **File**. Press and hold the file input to select **Shortcut Input**. Skip adding form fields. |

Both requests must send the original input. The **Type** variable is only for deciding which branch to run. After **End If**, add **Show Result** and select **If Result**.

If a file field in a form keeps showing “Choose” or goes blank, use the direct File body described above. When iOS omits the filename, AirBox generates one using the time and file type. To preserve plain text files as attachments, append `&raw=1` to the full URL in the file branch only. The older file form field remains available on devices where it works and preserves the original name.

## 3. Test and use it

- **Photos.** Select a picture, tap Share, scroll down, and choose Send to AirBox. Allow local network access if prompted. Look for **已发送到 AirBox** (Sent to AirBox) on your phone and the preview on your PC.
- **WeChat files.** Open the file and look for Open in Other Apps or the system Share button. AirBox cannot appear in WeChat's own contact list.
- **Copy-only content.** Copy the image or link and run the shortcut manually with the clipboard fallback enabled. You can also paste into the AirBox webpage. Content that the source app won't share or copy can't be sent directly.
- **Web links.** If you see `WFURLContentItem produced no file representation`, check that the link goes through the text branch. If Safari shares the entire page, extract its URL before sending it.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| The shortcut is missing from the share sheet | Try Photos first. Verify Show in Share Sheet and the Images input type, then scroll down through the actions. |
| Only `400 Bad Request` appears and the PC shows no upload notice | Remove every custom header row in the affected branch, including blank ones. If there are none, add a fresh Get Contents of URL action from search and enter the URL and POST settings manually. |
| Connection failed | Open AirBox in Safari first. If the hostname fails, use the paired IP page and select **快捷发送 → 切换为当前 IP 地址**. Copy the complete replacement address. |
| Pairing prompt or HTTP 403 | Copy the latest upload URL from your paired page. Pairing again invalidates the previous key. |
| Missing `item` field | In the text branch, check that Request Body is Form, the key is `item`, and the value is a variable. |
| An upload key was exposed | Pair again on a trusted network and replace the URL in both branches. Keep keys out of screenshots and repositories. |

The URL grants upload access only. HTTP traffic is unencrypted. Use a trusted network.

Apple guides: [Create a shortcut](https://support.apple.com/guide/shortcuts/apd84c576f8c/ios) · [Use the share sheet](https://support.apple.com/guide/shortcuts/apd163eb9f95/ios) · [Make a request](https://support.apple.com/guide/shortcuts/apd58d46713f/ios)
