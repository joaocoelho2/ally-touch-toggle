# Ally X test checklist

Use only the candidate you intend to verify. Record its version and SHA-256, Windows version, WinHanced version, and game/display mode. A successful build alone does not pass this checklist.

1. Connect a USB keyboard or mouse and verify it works. Extract the ZIP to a local folder. If Windows warns about an unsigned build, verify the SHA-256 against the supplied checksum before deciding whether to run it. Do not disable SmartScreen globally.
2. On the desktop, map M2 to F17 in WinHanced's active controller layout. Launch Ally Touch Toggle, accept its admin prompt, and leave **Start with Windows** off. Check that the touchscreen is working.
3. Press M2 once and confirm touch stops working while the sticks and buttons still work. Press it again and confirm touch returns. The banner should disappear after about two seconds without taking focus or making a sound.
4. Switch touch off again and press **Ctrl+Alt+F11** on the keyboard. Touch should return. Repeat using **Ctrl+Alt+F10** and make sure touch returns, the tray icon disappears, and the process exits. If Windows cannot restore touch, the app should still exit without a prompt. Keep a working USB keyboard or mouse connected so you can recover touch. To recover independently, use Device Manager → Human Interface Devices → HID-compliant touch screen → Enable device, or run the same trusted executable with `--restore`.
5. With a save point loaded in GTA V, repeat M2 on and off in borderless fullscreen. Check the game keeps controller input and does not lose focus. Exclusive fullscreen can hide a desktop banner; verify that separately if you use it.
6. If the build has a tray icon, try Toggle, Restore, Start with Windows and Exit (restores touch). Check green means enabled and red means disabled. Only opt in to startup once all earlier tests pass. Restart, sign in, verify touch and M2 are working without a second admin prompt, and check that switching startup off actually stops it on the next sign-in.

Stop and restore touch if any device state is unexpected. Report the first failing step and exact error; don't mark any version stable until the target handheld passes.
