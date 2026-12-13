# Ally Touch Toggle

**v0.4.0-alpha.4 · Experimental · Unsigned · Awaiting on-device testing**

A lightweight Windows 11 x64 utility for the ROG Xbox Ally X and similar handhelds with a single standards-compliant HID touchscreen. It uses native Windows APIs and the built-in Windows PowerShell, PnpDevice and ScheduledTasks modules. No AutoHotkey, controller driver, separate runtime, account, network access or telemetry. WinHanced is only needed if you want to map your Ally's rear paddle to F17 through it.

## First test on the Ally

1. Keep a working USB keyboard and mouse connected. If v0.3 is already running, disable its startup via Ctrl+Alt+F9 → No, then use Ctrl+Alt+F10 to restore touch and exit. A legacy v0.3 scheduled task, if registered, is called `AllyTouchToggle`; v0.4 does not modify it.
2. Extract the unsigned executable into a local folder. Check the SHA-256 against the build artifact. Only run it if you trust the source. Accept the Windows administrator prompt so the app can change the touchscreen device state.
3. On the desktop, check touch works at launch. Bind **M2 → F17** in WinHanced's active layout. Press M2 once, verify touch is off, and press it again to verify touch is back. Check the red/green notice appears for about two seconds with no sound and no focus change.
4. Toggle off and press **Ctrl+Alt+F11** on the keyboard. Verify touch comes back. Then test **Ctrl+Alt+F10** from off and confirm touch is restored before the tray icon exits. The tray icon may appear in Windows' hidden icons overflow.
5. Repeat the M2 test from a borderless fullscreen game and check the game retains keyboard/controller input. An exclusive-fullscreen game may draw above the notification.
6. Only after passing these checks, enable **Start with Windows** in the tray, accept the prompt, then sign out and back in with the keyboard and mouse available. Verify the app appears in the tray, no extra UAC prompt appears, and touch is enabled at login. Test turning the option back off too.

### If the touchscreen is not detected

In the tray, use **Check touchscreen (read-only)**, then open **Last diagnostic…** if Windows could not confirm the state. You can also run `AllyTouchToggle.exe --diagnose` even while an older instance is running. This check never alters device or startup settings. The alpha.2 build looks for the standard hardware ID and omits Windows PowerShell progress XML from diagnostics.

### Recovery

- **Ctrl+Alt+F11:** enable touch.
- **Ctrl+Alt+F10:** try to restore touch, then quit without prompting, including if Windows returns an error or times out. Touch may still be off if Windows could not restore it; use a keyboard or mouse to relaunch the app or recover touch in Device Manager.
- **Tray → Restore touchscreen**, or run `AllyTouchToggle.exe --restore` from the keyboard/mouse.
- If the app is unavailable: Device Manager → Human Interface Devices → HID-compliant touch screen → Enable device. Do not disable other HID devices.
- A forced quit or crash may leave touch disabled until Windows or another launch restores it. Restoration is attempted when the app launches, including at sign-in if enabled; it cannot protect the Windows sign-in screen before the app starts.

The device code only changes the exact touch-screen HID hardware ID, refuses multiple matching devices, and checks Windows' problem code before reporting success. Unknown/error states are not presented as enabled or disabled, and F17 does not disable from an unknown state; restore first. A held key does not repeat.

## Startup and tray

Right-click the icon for **Toggle touchscreen**, **Restore touchscreen**, **Start with Windows**, and **Restore touch and quit**. For startup settings, you can also press **Ctrl+Alt+F9** or open the app with `--setup` when it is not already running. A startup checkmark reflects the current user's task.

Startup is off by default. If you opt in, the app places a copy of the running executable in a newly created, administrator-controlled folder named `Ally Touch Toggle-<random suffix>` in Program Files. The elevated task runs that protected copy for your current Windows identity at sign-in, never an executable you can replace from Downloads. The app does not overwrite existing files or start automatically without your consent. Turning startup off removes the task; its protected copy remains on disk. When testing a newer candidate, turn startup off, restore touch and exit the old instance, then opt in from the newer executable to update the startup copy. Use the same Windows administrator account you sign in with.

## Automated builds

[GitHub Actions](https://github.com/joaocoelho2/ally-touch-toggle/actions/workflows/windows.yml) packages unsigned Windows x64 test artifacts, a checksum and the [handheld checklist](docs/HANDHELD-TEST.md). An artifact is not a tested release.

## Build and verification

With Go 1.24 or newer:

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go test ./...
go vet ./...
go build -trimpath -buildvcs=false -ldflags '-H windowsgui -s -w' -o AllyTouchToggle.exe .
Get-FileHash -Algorithm SHA256 .\AllyTouchToggle.exe
```

On Linux/macOS, first run `go test ./...` natively, then prefix the `go vet` and `go build` commands with `GOOS=windows GOARCH=amd64 CGO_ENABLED=0`. The checked-in Windows resource contains the app icon and DPI manifest. If you edit the resources, regenerate it with `python3 tools/generate_resources.py`; regeneration uses only Python's standard library. Python is not needed to build or run a source checkout with the resource already present.

Run `AllyTouchToggle.exe --ui-preview` on an interactive Windows desktop to exercise the tray and notifications without elevation or any touchscreen or startup change. In the preview, the app simulates device state and startup in memory. An automated, interactive-desktop-only smoke run is available:

```powershell
$p = Start-Process -FilePath '.\AllyTouchToggle.exe' -ArgumentList '--ui-smoke' -Wait -PassThru
$p.ExitCode
```

Exit 0 means the simulated tray, notification dismissal, recovery and tray icon removal passed. It is not a hardware test. Neither mode creates a task or touches device settings. Do not publish a release or label this build stable until the maintainer has confirmed the real handheld tests above on the target Ally X.

MIT licensed.
