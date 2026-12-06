# click

Highlights everything clickable in your browser — links, buttons, text boxes, checkboxes, tabs, menus — so you can see at a glance what you can click.

## Download

### **[⬇ Download click.exe](https://github.com/b-neless/click/releases/latest/download/click.exe)**

Windows 10/11 (64-bit). Just run it — no install. It sits in the system tray and keeps itself up to date from this repo.

> Windows may say "Windows protected your PC" the first time because the exe isn't code-signed. Click **More info → Run anyway**.

## How to use

- Open Chrome, Edge, Firefox, Brave, Opera, Vivaldi, Arc (or most other browsers) — clickable things get a box:
  - **yellow** = something you can click
  - **blue** = a text field you can type in
- **Ctrl + Alt + H** turns highlighting on/off (or left-click the tray icon).
- **Right-click the tray icon** to check for updates, open this page, or exit.

Boxes disappear while you scroll and come back when the page settles.

## Auto-update

When it starts, and every 6 hours after, click checks this repo's **latest release**. If the release is newer than the running version it downloads the new `click.exe`, swaps itself out and restarts — nothing to do by hand.

**Publishing an update:** bump the number in [`VERSION`](VERSION) (e.g. `1.0.0` → `1.0.1`) and push to `main`. The GitHub Action builds `click.exe` and publishes release `v1.0.1`; every running copy picks it up.

(No releases at all? click falls back to a `click.exe` committed to the root of this repo and updates whenever that file changes.)

## Build it yourself

Needs [Go](https://go.dev/dl/) 1.23+ (works from any OS):

```sh
GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui -X main.version=$(cat VERSION)" -o click.exe .
```

Builds without `-X main.version=…` are "dev builds" and don't auto-update (use *Check for updates* from the tray menu to force it). Run with `--no-update` to turn updates off.

## How it works

click uses Windows UI Automation (the same accessibility API screen readers use) to ask the browser window you're looking at for every on-screen element that can be invoked, toggled, expanded or selected, then draws a click-through, always-on-top overlay with a box around each one. No browser extension, no admin rights, nothing sent anywhere except the GitHub update check.

Log file: `%LOCALAPPDATA%\click\click.log`
