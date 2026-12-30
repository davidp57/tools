# User guide

Tools runs in the Windows notification area (near the clock). It has two features:
**keep awake** and **FlashAlert**. Both are independent.

## The notification icon

The icon is a screwdriver and a wrench. It shows the state of both features:

| Icon | Keep awake | FlashAlert |
|---|---|---|
| Hollow tool | Off | Paused or unavailable |
| Filled tool | On | Paused or unavailable |
| Hollow tool, orange border | Off | On |
| Filled tool, orange border | On | On |

The tool is white on a dark taskbar and black on a light taskbar. It changes when you
change the Windows theme. The tooltip gives the state in words.

If the icon is not visible, look in the overflow area (the arrow near the clock). You
can drag it to the taskbar to keep it visible.

## Menu (right-click on the icon)

| Item | Action |
|---|---|
| **Open Tools** | Shows the window. A left-click on the icon does the same. |
| **Keep awake** | Starts or stops keep awake. A check mark shows that it is on. |
| **Pause FlashAlert** | Stops or resumes the flashes. |
| **Flash even when the sound is on** | Flashes also when the device is not muted. |
| **Test the flash** | Makes the screen edges blink once, now. |
| **Quit** | Stops keep awake and FlashAlert, removes the icon. |

## Window

The window has the same commands, plus:

- the time since keep awake started (hh:mm:ss);
- the audio output device that FlashAlert listens to.

Closing the window hides it. Both features keep their state. To stop the tool, use
**Quit** in the icon menu.

Starting `tools.exe` again shows the window of the running instance: only one instance
runs per Windows session.

## Keep awake

When keep awake is on:

- Windows does not go to sleep automatically, also when the session is locked.
- After one minute without keyboard or mouse input, Tools simulates a mouse move of
  zero pixels. The pointer does not move and no application receives a keystroke, but
  Windows resets its idle counter. Teams therefore stays "Available".
- While you work, Tools simulates nothing.

Consequence: the screen stays on and the automatic session lock (secure screen saver)
does not occur. **Press Win+L when you leave your computer.** Teams then shows "Away".

When keep awake is off, Windows applies its usual sleep and lock settings.

## FlashAlert

When FlashAlert is on, an orange frame blinks three times on the edges of every screen
when a sound starts:

- only when the default output device is muted or its volume is below 1 %, unless you
  select **Flash even when the sound is on**;
- at most one flash every 3 seconds;
- a sound "starts" after at least 1.5 seconds of silence. A burst of notification
  sounds therefore gives one flash.

The frame lets mouse clicks through and does not take the focus. You can continue to
work while it blinks.

FlashAlert follows the default output device. If you connect a headset and Windows
makes it the default device, FlashAlert listens to the headset within 3 seconds.

**Test the flash** shows the flash without a sound. To test the complete chain: mute
the sound, then play a system sound (Control Panel > Sound > Sounds > Test).

## Options are not saved

**Pause FlashAlert** and **Flash even when the sound is on** reset at each start. At
start, FlashAlert is on and keep awake is off.

## Start at sign-in

`install.ps1` creates the shortcut `Tools.lnk` in your Startup folder. The shortcut starts
`tools.exe -tray`: the tool starts hidden, with the icon only.

- To disable: delete `Tools.lnk` from `shell:startup` (type it in the Run dialog,
  Win+R), or disable "Tools" in Task Manager > Startup apps.
- Without `-tray`, the window shows at start.

## Language

The user interface follows the Windows display language (Settings > Time & language >
Language & region > Windows display language). English and French are available. Other
languages show English. Restart Tools after you change the display language.

## Log file

Tools writes `tools.log` next to `tools.exe`. Each line has a time stamp. The log
records: start and stop, the audio device, each flash (`flash sound` or `flash test`),
each option change, and errors. The same error is written at most once a minute.

The log is in English, whatever the display language.

## Troubleshooting

| Symptom | What to check |
|---|---|
| No flash when Teams rings | Teams may play its sounds on another device (Teams settings > Devices > Secondary ringer, or Speaker). FlashAlert listens to the Windows default output device only. |
| No flash at all | Is FlashAlert paused (no orange border)? Is the sound muted, or is **Flash even when the sound is on** selected? Does **Test the flash** blink? Look for `error` lines in `tools.log`. |
| "FlashAlert unavailable" | The audio system cannot be read. See `tools.log`. Restart Tools after you connect an audio device. |
| No flash for a new sound | A continuous low sound (for example a muted video) can hide the start of a new sound. Stop the other sound. |
| Teams shows "Away" | Is keep awake on (filled icon)? Is the session locked? When the session is locked, Windows rejects simulated input. Is the pointer over a window that runs as administrator? |
| The computer still goes to sleep | Check the power request in an administrator console: `powercfg /requests`, section `SYSTEM`, entry "Tools". A group policy can override it. |
| "is running" when you reinstall | Quit Tools from the icon menu, then run `install.ps1` again. |
