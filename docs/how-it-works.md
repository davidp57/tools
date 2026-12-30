# How it works

Tools is a native Win32 application written in Go. It calls the Windows API directly
through `golang.org/x/sys/windows` and `syscall`, without cgo, without a GUI framework
and without third-party audio libraries.

## Architecture

```mermaid
flowchart LR
    main[main.go<br>window, message loop] --> tray[tray.go<br>notification icon]
    main --> alert[alert.go<br>FlashAlert runtime]
    main --> keeper[internal/keeper]
    keeper --> power[internal/power]
    keeper --> activity[internal/activity]
    alert --> audio[internal/audio]
    alert --> detector[internal/flashalert]
    alert --> overlay[internal/overlay]
    main --> i18n[internal/i18n]
```

| Path | Role |
|---|---|
| `main.go` | Win32 window, message loop, timers, single instance, commands |
| `tray.go` | Notification icon, tooltip, popup menu, taskbar theme |
| `alert.go` | FlashAlert runtime: polling, device refresh, flash, log file |
| `internal/keeper` | Keep-awake state and nudge rule; no Windows API (unit tested) |
| `internal/power` | Windows power request (`PowerCreateRequest`) |
| `internal/activity` | Session idle time and neutral simulated input |
| `internal/flashalert` | Sound-start detection rules; no Windows API (unit tested) |
| `internal/audio` | Peak meter, mute and volume of the default output device (WASAPI through COM) |
| `internal/overlay` | Flash frame on every monitor |
| `internal/i18n` | User interface texts and language selection |
| `winres/` | Manifest, icons and version information (go-winres) |
| `winres/icons-gen` | Icon generator (separate Go module) |

Everything runs on the UI thread. Three window timers drive the work:

| Timer | Interval | Work |
|---|---|---|
| Keep awake | 1 s | Updates the elapsed time; simulates a neutral input when needed |
| Poll | 40 ms | Reads the peak meter, feeds the detector, refreshes the device every 3 s |
| Blink | 180 ms | Shows or hides the flash frame |

## Single instance

At start, Tools creates the named mutex `Local\Tools`. If the mutex already exists,
the new process finds the window of class `ToolsWindow`, shows it, and exits.
`Local\` limits the instance to the current Windows session.

## Keep awake

Two mechanisms are necessary, because they act on different counters.

1. **Power request.** `PowerCreateRequest` creates a request with a reason string
   (visible in `powercfg /requests`). `PowerSetRequest(PowerRequestSystemRequired)`
   prevents automatic sleep, also when the session is locked. `PowerClearRequest`
   removes it at stop, at **Quit** and at sign-out.
2. **Idle counter.** The power request does not reset the user input idle time
   (`GetLastInputInfo`), which Teams watches to show "Away". When keep awake is on and
   the idle time reaches one minute (`keeper.NudgeAfter`), Tools calls `SendInput` with a
   relative mouse move of 0 × 0 pixels. The pointer does not move and no window receives
   a key, but Windows counts it as an input and resets the idle time.

The automatic session lock also depends on the idle time. This is why it does not occur
while keep awake is on.

## FlashAlert

### Why not SoundSentry

Windows has an accessibility setting, "Show visual alerts for notifications"
(SoundSentry). In practice, it does not react to the notification sounds of the new
Teams. FlashAlert therefore reads the audio signal itself, so it works with any
application.

### Reading the signal (internal/audio)

The package uses the Core Audio COM interfaces directly, through their vtables:

1. `IMMDeviceEnumerator::GetDefaultAudioEndpoint(eRender, eMultimedia)` gives the
   default output device.
2. `IMMDevice::Activate` gives `IAudioMeterInformation` and `IAudioEndpointVolume`.
3. `IAudioMeterInformation::GetPeakValue` returns the peak level of the mixed output,
   from 0 to 1. **This meter measures the signal before the endpoint mute.** It keeps
   reporting sounds when the device is muted.
4. `IAudioEndpointVolume::GetMute` and `GetMasterVolumeLevelScalar` tell whether the
   device is silenced (muted, or volume below 1 %).
5. `IPropertyStore` gives the friendly name of the device (`PKEY_Device_FriendlyName`).

Every 3 seconds, Tools compares the default device ID with the current one and opens the
new device if it changed. After a COM error (device removed, for example), the
interfaces are released and opened again at the next poll.

COM is initialized as a single-threaded apartment (`CoInitializeEx`, STA) on the UI
thread, because all calls come from that thread.

### Detecting the start of a sound (internal/flashalert)

The detector receives one sample every 40 ms: time, peak level, silenced flag.

| Constant | Value | Meaning |
|---|---|---|
| `Threshold` | 0.005 | Above this peak level, the device plays a sound |
| `QuietGap` | 1.5 s | Silence after which a sound counts as a new one |
| `SoundEnd` | 400 ms | Time below the threshold that ends a sound |
| `Cooldown` | 3 s | Minimum time between two flashes |

A sample causes a flash when all these conditions are true:

- the peak level is above `Threshold`;
- no sound is playing, and the last sample above the threshold is older than `QuietGap`;
- the last flash (sound or test) is older than `Cooldown`;
- FlashAlert is not paused;
- the device is silenced, or **Flash even when the sound is on** is selected.

The detector has no Windows dependency: its tests replay sample sequences.

### Showing the flash (internal/overlay)

For each monitor (`EnumDisplayMonitors`), the overlay creates four windows, one per
edge. Each window is:

- `WS_POPUP` with `WS_EX_TOPMOST | WS_EX_TOOLWINDOW` (above other windows, not in the
  taskbar nor in Alt+Tab);
- `WS_EX_LAYERED | WS_EX_TRANSPARENT` (mouse clicks go through);
- `WS_EX_NOACTIVATE` (never takes the focus);
- filled with orange, RGB(255, 140, 0).

The band is 14 pixels thick at 100 % scale, multiplied by the DPI of each monitor. The
windows are created with the per-monitor DPI awareness context (v2), so that the sizes
are exact on mixed-DPI setups. The frame blinks three times (on and off every 180 ms),
then the windows are destroyed.

## Notification icon (tray.go)

`Shell_NotifyIconW` adds the icon with a callback message. The icon and the tooltip are
updated only when the state changes. When Explorer restarts, it broadcasts the
`TaskbarCreated` message, and Tools adds the icon again.

The icon name is `TRAY_<theme><keep><flash>`:

- `<theme>`: `D` for a dark taskbar (white glyph), `L` for a light taskbar (black glyph),
  read from `SystemUsesLightTheme` in
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`;
- `<keep>`: `1` = filled glyph (keep awake on), `0` = hollow glyph;
- `<flash>`: `1` = orange border (FlashAlert on), `0` = no border.

`WM_SETTINGCHANGE` triggers an update, so the icon follows a theme change.

## Icons (winres/icons-gen)

The icons are PNG files in `winres/`, generated by a separate Go module, so that its
dependencies (`oksvg`, `rasterx`) do not enter the application:

```powershell
cd winres\icons-gen
go run .
```

The generator renders the Font Awesome "screwdriver-wrench" SVG at 16, 20, 24 and 32
pixels. The hollow glyph is computed by erosion of the filled glyph: a pixel stays
opaque only when it is near the outer edge. Stroking the SVG path gives wrong results,
because the glyph contains overlapping sub-paths and the stroke width ignores the scale
transform. The application icon (`APP`) is a white glyph on a navy rounded square with an
orange border.

`go-winres` embeds the icons, the manifest (visual styles, per-monitor DPI awareness v2)
and the version information in `rsrc_windows_amd64.syso`, which `go build` links. Icon
groups are sorted by name, so `APP` comes first and Explorer uses it for `tools.exe`.

## Translations (internal/i18n)

`i18n.Text` holds every user interface text. `i18n.System()` calls
`GetUserDefaultUILanguage` and selects the texts by the primary language ID:
French (`0x0C`) gives French; any other language gives English. The log file stays in
English.

To add a language:

1. Add a `Text` value in `internal/i18n/i18n.go` with every field set.
2. Add its primary language ID to `For`.
3. Run `go test ./internal/i18n`: the test fails if a field is empty.

## Log file

`tools.log` is next to `tools.exe`. `alert.go` writes one line per event with a time
stamp. To keep the file small, the same error message is written at most once a minute.

## Tests

| Package | What the tests check |
|---|---|
| `internal/keeper` | Start, stop, elapsed time, nudge rule, error handling (fake requester and presence) |
| `internal/flashalert` | Detection rules on replayed samples |
| `internal/i18n` | Language selection; no empty text |
| `internal/power` | A real power request can be created, set and cleared |
| `internal/activity` | The zero-pixel input resets the real idle counter (skipped if you type during the test) |
| `internal/audio` | The real default device can be opened and read |
| `internal/overlay` | The frame windows are created on the real monitors, without being shown |

The last four packages need an interactive Windows session. Run all tests with
`go test ./...`.

Manual checks:

- Power request: `powercfg /requests` (administrator console), section `SYSTEM`.
- Teams presence: start keep awake, leave the computer for six minutes, then look at the
  presence status.
- FlashAlert: mute the sound, play a system sound, check the flash and the `flash sound`
  line in `tools.log`.
