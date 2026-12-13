# Ally Touch Toggle v0.3

Experimental Windows 11 x64 utility for handheld gaming PCs. Maps a global F17 hotkey to the physical HID touchscreen, independently of controller drivers. No AutoHotkey required. Uses Windows PowerShell and the built-in PnpDevice module.

## Quick start
1. Keep a USB keyboard or mouse available for recovery.
2. In WinHanced, bind M2 to F17 in the active controller layout.
3. Run AllyTouchToggle.exe and accept the administrator prompt. Leave automatic startup off. The utility attempts to enable touch and displays the confirmed state.
4. Press M2 on the desktop, check touch is disabled, then press again and check touch works. Test in borderless fullscreen after desktop testing.

## Shortcuts
- F17: toggle touch.
- Ctrl+Alt+F11: restore touch.
- Ctrl+Alt+F10: restore touch and exit.
- Recovery: run `AllyTouchToggle.exe --restore` from a keyboard or mouse, or enable HID-compliant touch screen in Device Manager.

The utility refuses to change devices unless exactly one present HID touchscreen is identified by its standard compatible ID. It checks the device problem code after changing it. It does not automatically restore touch after a crash or forced termination. Do not enable startup until both toggle directions have been tested. Notifications are native non-activating text windows on the primary display; exclusive fullscreen can obscure them. No sounds. This initial build uses standard Windows notification-window colors.

## Startup safety
Every normal launch (including scheduled startup at login) attempts to enable the touchscreen, even if it was disabled before shutdown. If already enabled, no device change is made. An error notification means restoration could not be confirmed; use the recovery instructions. This does not restore touch before login or if the startup task fails.

## Optional startup

**For this archived prototype, leave startup off.** Its elevated task can point to an executable in a user-writable folder. Use a newer, reviewed build before opting in to startup. The following describes the original v0.3 behavior.

Run from a permanent local folder. On manual launch the app asks whether to start at login. Choose Yes to register an elevated interactive scheduled task; choose No to remove an existing task. Scheduled launches skip the prompt. Ctrl+Alt+F9 opens startup settings while running; alternatively run `AllyTouchToggle.exe --setup`. The task permits battery operation. Remove startup before moving or deleting the executable. Test both toggle directions before relying on startup.

## Build
Go 1.20+ on Windows, or cross-compile from another OS:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags='-H windowsgui -s -w' -o AllyTouchToggle.exe main.go
```

On Windows PowerShell, set `$env:GOOS='windows'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'` before running the go build command above without the environment prefix.

## Test builds

[GitHub Actions](https://github.com/joaocoelho2/ally-touch-toggle/actions/workflows/windows.yml) packages an unsigned Windows x64 test artifact and a SHA-256 checksum. Use the [Ally X checklist](docs/HANDHELD-TEST.md). An Actions artifact is not a tested release.

## Status
Prototype, cross-compiled but not runtime-tested on Windows or WinHanced. Unsigned executable; Windows may warn. No network access or telemetry is implemented. Source is provided under the [MIT license](LICENSE).
