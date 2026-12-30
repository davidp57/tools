# Tools

A small Windows tray utility, written in Go, with two features:

- **Keep awake**: prevents automatic sleep and keeps your Teams presence "Available"
  while you need it, without typing anything and without moving the pointer.
- **FlashAlert**: makes the edges of all screens blink when a sound starts (Teams,
  Outlook, system sounds, any application) while the Windows sound is muted.
  Useful in an open-plan office: you keep the sound off and still see every alert.

Tools is a single executable with no dependency, no installer service and no network
access. It runs in the notification area and uses only documented Windows APIs.

## Features

- Notification area icon that shows the state of both features at a glance:
  hollow tool = keep awake off, filled tool = keep awake on, orange border = FlashAlert on.
  The icon follows the light or dark taskbar theme.
- Right-click menu and a small window with the same commands.
- Keep awake through a Windows power request, plus a neutral zero-pixel mouse input
  after one minute of inactivity, so that Teams does not switch to "Away".
- FlashAlert reads the peak meter of the default audio output device. The meter keeps
  measuring the signal when the device is muted, so FlashAlert works with any
  application, including the new Teams (which ignores the Windows "SoundSentry"
  accessibility setting).
- Click-through flash frame on every monitor, DPI aware, no focus stealing.
- User interface in the Windows display language: English and French. Other languages
  fall back to English.
- Single instance per session; starts hidden at sign-in.

## Requirements

- Windows 10 or Windows 11, 64-bit.
- To build: [Go](https://go.dev/dl/) 1.27 or later. No cgo, no C compiler.

## Install

```powershell
git clone https://github.com/davidp57/tools.git
cd tools
.\build.ps1      # Windows resources, tests, then dist\tools.exe
.\install.ps1    # copy, startup shortcut, start
```

`install.ps1` copies `dist\tools.exe` to `%LOCALAPPDATA%\Programs\Tools`, creates the
shortcut `Tools.lnk` in your Startup folder (`tools.exe -tray`), then starts the tool.
Use `.\install.ps1 -Destination <folder>` to install somewhere else. Quit the running
instance before you reinstall.

To uninstall: quit Tools (icon menu, **Quit**), then delete the installation folder and
`Tools.lnk` from `shell:startup`.

## Usage

- Left-click the icon: open the window.
- Right-click the icon: **Open Tools**, **Keep awake**, **Pause FlashAlert**,
  **Flash even when the sound is on**, **Test the flash**, **Quit**.
- Closing the window only hides it. **Quit** stops everything.
- At start, FlashAlert is on and keep awake is off.

Important: while keep awake is on, the automatic session lock does not occur.
Press **Win+L** when you leave your computer.

See the [user guide](docs/user-guide.md) for details and troubleshooting.

## Documentation

- [User guide](docs/user-guide.md): icon states, menu, window, options, log, troubleshooting.
- [How it works](docs/how-it-works.md): architecture, Windows APIs, detection rules,
  tests, icons, translations.

## Limitations

- FlashAlert listens to the default output device (multimedia role) only. If an
  application plays its sounds on another device, there is no flash.
- A continuous low signal (for example a muted video in a browser tab) prevents the
  detection of the start of a new sound.
- When the session is locked, Windows rejects simulated input: only the power request
  remains, so Teams shows "Away" instead of "Offline".
- Windows can block the simulated input when the pointer is over a window that runs as
  administrator (UIPI).
- Options are not saved: each start resets them.

## Build and test

```powershell
.\build.ps1        # go-winres, go test ./..., go build
go test ./...      # tests only
go vet ./...
```

Some tests use the real Windows session (idle counter, audio device, monitors), so they
need an interactive desktop session; they do not run on a headless CI agent.

## License

[MIT](LICENSE). Copyright (c) 2026 David Pierron.

The icons use the "screwdriver-wrench" glyph of [Font Awesome Free](https://fontawesome.com)
6.7.2, licensed under [CC BY 4.0](https://fontawesome.com/license/free). See [NOTICE](NOTICE).
