# PTY mode (`-p`, `--pty`) implementation plan

Branch: `lindeck`, created from `testing` at dd594109.

## Goal

Add a PTY mode that needs no root, no evdev, no X11 and no console devices.
Fenrir starts the user's shell in its own PTY, reads the screen from its
libvterm emulator as `-x` already does, and reads keys as the bytes the
outer terminal sends on stdin.

It is being built for LinDeck (Debian under proot on Android). There,
Fenrir's console mode is impossible: there is no `/dev/vcsa`, no
`/dev/input` and no `/dev/uinput`. Without this mode, users are left with no
screen reader if the X desktop fails. The same mode also works:

- on a real Linux console, as an ordinary user
- in any terminal emulator, on X11 or Wayland
- over SSH

This plan replaces Aaron's `--key-events` patch (from the LinDeck
repository, `app/src/main/assets/distro/fenrir-key-events.patch`) as the
fallback for LinDeck. His raw event stream becomes an optional later upgrade
(see "Later work").

## Decisions already made

- The flag is `-p` / `--pty`. Go's `flag` package needs two separate
  definitions for the short and long names.
- Alt is the Fenrir key, as in tdsr and old Python Fenrir's `-e` mode with
  `pty2.conf`. Alt+key arrives as `ESC` followed by the key's bytes.
- There is one layout, derived from the laptop layout.
- Fenrir+Backspace is "Forward next key" (`pass_next`). Both shipped layouts
  already bind it this way, so this only needs to survive in the PTY layout.
  In PTY mode it is Alt+Backspace, which arrives as `ESC DEL`.
- Anything Fenrir doesn't use goes through to the program, including Alt
  chords with no binding.
- Bypass keeps its current router behaviour in PTY mode, with no
  PTY-specific handling. Bypass is going to be redone later, possibly as an
  I38-style toggle. Because PTY mode goes through the router, it will pick up
  the new behaviour when that lands.
- No double-press or triple-press bindings in PTY mode. Each multi-press
  command either gets its own single chord in `pty.toml` or is dropped.
- Caps Lock is expected to be off in normal use. With it on, Alt+p arrives
  as Alt+P, as with Num Lock and the keypad in the desktop layout. This is
  documented, not worked around.
- Init-system independence (AGENTS.md) holds throughout: no systemd
  assumptions anywhere.

## Constraints of a byte stream

These shape everything else.

1. There are no key releases and no held keys. Caps Lock, Insert and lone
   modifiers send nothing. Each Alt+key arrives as one complete chord.
2. Fenrir cannot see Caps Lock or Num Lock state.
3. Some chords arrive as identical bytes:
   - Ctrl+Shift+letter and Ctrl+letter
   - Ctrl+M and Enter; Ctrl+I and Tab; Ctrl+H and Backspace on some terminals
   - Shift+Enter and Enter
   - keypad keys and the main keys, under normal keypad mode
4. Key autorepeat cannot be told apart from quick repeated presses.
   Holding Alt+I produces the same bytes as tapping it fast. This is why the
   PTY layout has no multi-press bindings.
5. Stdin also carries the terminal's replies to the program's queries:
   cursor position reports, device attributes, OSC colour replies. These are
   not keys and must never run commands or interrupt speech. Some replies
   overlap old key encodings; for example, `CSI 1;5R` is also Ctrl+F3 on
   some terminals.
6. Bracketed paste (`CSI 200~` ... `CSI 201~`) must reach the program
   untouched, even when the pasted text contains `ESC` plus a letter.
7. The Linux console's kernel keymap handles some Alt chords before any bytes
   are produced:
   - Alt+F1 to F12 switch VTs.
   - Alt+Left and Alt+Right switch to the previous and next VT.

   On a console, Fenrir+F-keys and Fenrir+Left/Right therefore never arrive.
   Other terminal emulators or desktops may also take some Alt chords for
   their own shortcuts.

## Architecture

### 1. Split the key source out of `terminal.Session`

Today `Session` assumes X11: `s.x` is always opened, and `State`, `Poll`,
`Capture`, `UpdateModifiers` and `watch` all call `terminal_x_*`. Introduce
an internal key-source interface, roughly:

- the file descriptor to wait on, or none
- the poll step, which yields decisions
- `State` (active, lock bits)
- capture and release
- update modifiers
- close

There are two implementations:

- `x11Keys`: the current code moved behind the interface, with no
  behaviour change.
- `byteKeys`: new, described below.

`Open` (for `-x`) keeps its current checks: `WINDOWID`, `DISPLAY` and
`SHELL`. A new `OpenPTY` needs only `SHELL` and a terminal on stdin. The PTY,
the libvterm emulator, paste, output flushing and child handling are shared
unchanged.

### 2. The byte decoder (`internal/terminal/keybytes`, pure Go)

This is a table-driven parser that turns stdin bytes into a list of tokens.
Each token is one of:

- **Key:** a Linux key code, plus the Alt, Ctrl and Shift modifiers, plus the
  exact original bytes.
- **Text:** a printable character or UTF-8 sequence, plus the key code and
  Shift for the router where known, plus the original bytes.
- **Reply:** a terminal reply, passed to the child untouched.
- **Paste:** bracketed paste content, passed through untouched.

It has to handle these inputs:

- **`ESC` prefix:** `ESC x` means Alt plus x.
  - A lone `ESC` becomes the Escape key once a short timeout expires with no
    more bytes. That timeout needs a default and a setting, like vim's
    `ttimeoutlen` or tmux's `escape-time`; propose 25 ms.
  - `ESC ESC [ A` is the older Alt+arrow form.
- **CSI and SS3 sequences:**
  - arrows, Home, End, Insert, Delete, Page Up and Page Down, F1 to F12
  - xterm modifier parameters: 2 = Shift, 3 = Alt, 4 = Shift+Alt, 5 = Ctrl,
    6 = Ctrl+Shift, 7 = Ctrl+Alt, 8 = Ctrl+Shift+Alt
  - Linux console forms: `ESC [[A` to `ESC [[E` for F1 to F5, `ESC [1~` for
    Home and `ESC [4~` for End
  - rxvt forms where cheap
- **Control bytes:** 0x01 to 0x1a become Ctrl+letter, except Tab (0x09),
  Enter (0x0d) and Ctrl+J (0x0a). 0x7f and 0x08 both become Backspace.
- **Shifted characters:** uppercase letters and shifted punctuation become
  Shift plus the base key, using a US map. Other layouts bind by character;
  see open questions.
- **Terminal replies:** CPR (`CSI row;col R`), DA (`CSI ? ... c`, `CSI > ... c`),
  DSR, `CSI ... t`, OSC (to BEL or ST), DCS, APC.
- **Bracketed paste:** start and end markers, with everything between passed
  through.
- **Incomplete sequences:** held until the timeout across reads, then emitted
  as the bytes received.

The decoder is pure Go with no cgo, so it can be tested thoroughly with
table-driven cases.

### 3. `byteKeys` feeds the existing router

The router works on key codes with press and release, and it must stay
unchanged. Console mode and `-x` depend on it. `byteKeys` therefore turns each
token into a short synthetic sequence:

- **Alt chord:** press the virtual Fenrir key, then any Ctrl and Shift, then
  the key; release in reverse order.
  - The virtual Fenrir key is `KEY_LEFTMETA`, configured through the
    router's existing `SUPER` option. The byte decoder must never emit that
    key for an ordinary input token. Insert remains an ordinary terminal key.
  - In PTY mode the router's Fenrir keys are forced to `["SUPER"]`,
    whatever the settings or the layout file say.
- **Other chords and text:** press and release the key with its modifiers,
  so the router produces Interrupt, Typing, Deletion, History and
  WordBoundary as usual.
- **Replies and pastes:** sent straight to the child. No router call and no
  interrupt.

Forwarding rule: when the router decides a token is forwarded, its original
bytes are queued to the child (`s.pending`). Fenrir does not re-encode them,
so the program receives exactly what the terminal sent.

Unbound Alt chords: the router returns `command.Unbound` for Fenrir plus an
unbound key. In PTY mode `byteKeys` forwards the original bytes instead, so
the program still gets every Alt key Fenrir doesn't use (readline's Alt+D,
for example). This needs a small PTY-only branch in `byteKeys`, not a router
change.

Bypass (Fenrir+Backspace): unchanged router behaviour. `PassNext` arms the
router, and whatever the router decides to forward is sent as the chord's
original bytes. `byteKeys` must not add bypass rules of its own, including
in the unbound-chord branch above, so that the planned bypass redo applies
to PTY mode automatically.

Modal UI (menus, forms, the tutorial, learn mode): `Capture(true)` makes the
router return UI decisions. Text comes from the token, not from
`XLookupString`. Capturing and releasing a keyboard grab do nothing in PTY
mode.

Lock state: always reported as off. Fenrir cannot observe it.

### 4. Startup and wiring

- `cmd/fenrir/main.go`:
  - add `-p` and `--pty`
  - reject `-p` together with `-x`
  - `-p` implies foreground, like `-x`
  - reject `keyboard.devices` and `--input-device` with `-p`, as `-x` does
  - log `pty_mode` in the "reader starting" record
- `internal/app/startup.go`: replace the `terminalMode bool` with a mode
  value (console, x11 or pty). Everything that now checks `TerminalMode`
  keeps its current meaning for both PTY-based modes:
  - `scripts.go`
  - `notifications.go`
  - `remote_settings.go`
  - `runtime_settings.go`
  - the clipboard history path
- `internal/control/registry_linux.go`: report `KeyboardDriver: "ptyDriver"`
  and no window ID in PTY mode.
- Layout selection: `-p` loads the PTY layout (section 5) unless
  `--keyboard-layout` is given.
- X clipboard commands (Fenrir+F7, Fenrir+F8): keep them working when
  `DISPLAY` and `xclip` exist, otherwise fail with the existing message.

### 5. The PTY layout (`config/keyboard/pty.toml`)

A separate file keeps the help text, tutorial and learn mode accurate, since
they all read the layout. It is derived from `laptop.toml`.

Each laptop binding falls into one of three groups.

**Arrives reliably everywhere** (Alt plus the key):

- the review keys: U, I, O, J, K, L, M, comma, dot, plus their Shift
  variants
- N, Y, F, H, Q, T, X, C, V, S, B, A, slash
- Space, Enter, Backspace
- digits 0 to 9
- Home, End, Page Up and Page Down. On the console these send different
  bytes, but the decoder knows them.
- Alt+Ctrl+letter, which arrives as `ESC` plus a control byte. Survey
  Ctrl+N, E, J, L, U, S and B. Alt+Ctrl+I and Alt+Tab both arrive as
  `ESC TAB`; assign the Ctrl+I command a different chord so Alt+Tab can
  pass through wherever the terminal delivers it.

**Arrives in X and Wayland terminals but not on the Linux console** (the
kernel switches VTs instead):

- Fenrir+F1, F4, F5, F6, F7 and F8
- Fenrir+Left and Right (quick menu entry)
- Fenrir+Ctrl+Left and Right (quick menu category). These are probably fine
  in terminals, but need verifying on the console.

**Cannot be distinguished in a byte stream; needs a new key:**

| Laptop chord | Command | Why it fails |
|---|---|---|
| Fenrir+Ctrl+Shift+X | remove_marks | same as Ctrl+X |
| Fenrir+Ctrl+Shift+C | clear_clipboard | same as Ctrl+C |
| Fenrir+Ctrl+Shift+U | cursor_lineno | same as Ctrl+U |
| Fenrir+Ctrl+Shift+O | cursor_column | same as Ctrl+O |
| Fenrir+Ctrl+Shift+J | cursor_read_line_to_cursor | same as Ctrl+J |
| Fenrir+Ctrl+Shift+L | cursor_read_to_end_of_line | same as Ctrl+L |
| Fenrir+Ctrl+Shift+B | clear_reading_regions | same as Ctrl+B |
| Fenrir+Ctrl+M | review_screen_first_char | same as Enter |
| Fenrir+Shift+Enter | auto_read | same as Enter |
| Fenrir+Ctrl+comma | review_down | no distinct bytes |
| Fenrir+Ctrl+dot | review_screen_last_char | no distinct bytes |
| Fenrir+Ctrl+8 | set_window_application | no distinct bytes |
| Fenrir+keypad minus | toggle_has_attribute | same as `-` |
| Fenrir+Shift+0 to 9 | clear_live_region_N | `! @ #` and so on depend on the keyboard layout |

Also: Fenrir+F1 is the tutorial key, and the tutorial text says "press
Fenrir+F1 or Escape". On the console Alt+F1 switches VTs, so tutorial exit
must not depend on F1. Escape already exits.

I'll propose replacement keys for the table above after the byte survey
(phase 0). Section 6 lists which commands matter most.

### 6. Command priorities

These are for deciding what must have a key that works everywhere, and what
can be console-limited or menu-only.

1. **Must work everywhere:**
   - line, word and character review, including spell and phonetic
   - top, bottom, line start and line end
   - read screen
   - current position
   - follow cursor
   - stop speech: any forwarded key
   - temporary silence
   - pass next key (Alt+Backspace)
   - Fenrir menu
   - help and tutorial
   - quit
2. **Should work everywhere:**
   - mute
   - auto read
   - time and date
   - marks and copying
   - clipboard history navigation
   - paste
   - last notification
   - the quick menu: entries, values, categories
   - character above and below
   - save settings
3. **Fine through the Fenrir menu alone if keys run short:**
   - reading regions and live regions 1 to 10
   - attribute commands
   - progress monitor
   - emoji and spellcheck menus
   - clipboard import and export
   - row and column numbers
   - reading window
   - version

Your call: this ordering is my proposal.

### 7. Settings and UI in PTY mode

- Hide or disable the Fenrir-key and script-key settings in the settings
  menus, and explain why when someone reaches them. Neither has any effect in
  PTY mode.
- Script keys: unavailable, since there is no held modifier.
  - Option 1: scripts are reachable from the Fenrir menu only.
  - Option 2: a later "Alt+Ctrl+Shift" style chord, where the terminal can
    send one.

  Decide later.
- "Echo on Caps Lock" and the Shift+Caps Lock gesture do not apply.
  Announcing lock changes does not apply either.
- Key names in learn mode and help should say Alt where the layout says
  FENRIR in PTY mode, or the layout should name ALT directly. Decide while
  building `pty.toml`.

## Phases

Each phase ends with `go build`, `go test ./...`, `go vet ./...` and
`golangci-lint run ./...`. Phases that change messages also run
`go run ./tools/translations update` and then `check`.

**Phase 0: byte survey, before any code.** Build a tiny recorder: a test
helper or a `tools/` program that puts the terminal in raw mode and prints
the bytes of each key in a readable form. Use it to record the bytes for
every chord in section 5 on:

- a Linux text console (Arch here)
- xterm
- one modern terminal: foot or kitty
- LinDeck's console terminal (Aaron)

Also check, on the console:

- `setmetamode` reports the Escape-prefix mode
- how Ctrl+Alt+letter arrives

The result settles the decoder tables and the replacement keys. It also
tells Aaron whether LinDeck's terminal sends Alt as `ESC`.

**Phase 1: key-source refactor.** Move the X11 code behind the interface, with
no behaviour change.

- Run all existing terminal tests: `mutt`, `application_override`,
  `paste`, `output`, `locks`, `vterm`, and so on.
- Check `-x` by hand.

**Phase 2: decoder.** Write `keybytes` with table-driven tests covering:

- every survey sequence
- lone `ESC` with and without a timeout
- split reads
- replies inside typing
- pastes that contain `ESC` plus a letter
- invalid UTF-8
- control bytes
- sequences that might be ambiguous

**Phase 3: `byteKeys` and `OpenPTY`.** Wire the decoder to the router. Add an
integration test in the style of the existing ones: open a PTY pair, write
bytes, and check both what the child reads and which commands ran. Cases:

- typed text reaches the shell
- Alt+I runs `current_line` and sends nothing to the shell
- Alt+Backspace followed by Alt+I sends `ESC i` to the shell
- Alt+Backspace pressed twice behaves as in console mode (today the second
  press is forwarded, as `ESC DEL`)
- an unbound Alt key is forwarded
- plain Insert and Alt+Tab reach the child unchanged
- a CPR reply reaches the shell and does not interrupt speech
- a bracketed paste arrives intact
- the modal UI receives text

**Phase 4: flag, startup and registry.** Add `-p` and `--pty`, the mode
value and the validation, with tests in `cmd/fenrir` and `internal/app` for
the flag combinations.

**Phase 5: `pty.toml` and UI adjustments.** Add the layout, hide the modifier
settings, and check help and tutorial text.

**Phase 6: docs.**

- `docs/user.md`: a new "PTY mode" section with the key table, the console
  limitations and the LinDeck use case
- the options table
- `README.md` runtime notes
- regenerate the man page with `docs/create_manpage.sh`
- `docs/user.txt`, if it is generated the same way

## Manual testing before merge

New behaviour, on a Linux console as an ordinary user, in xterm, in one
Wayland terminal, over SSH, and on LinDeck:

- start `fenrir -p`
- review commands
- the menu and forms
- typing echo and interrupt
- pass-through
- quitting restores the terminal

Regressions to check:

- **`-x`:** every key path, Caps Lock as Fenrir key, the lock
  announcements, modal capture, paste, application overrides (mutt, rogue,
  ninjam)
- **Console mode:** startup, layouts, the modifier settings dialog,
  `ignored_vts`
- **Both:** the remote control registry, as seen by tools that read it

## Later work (not in this branch unless decided)

These are upgrades to the same PTY core, each a new key source.

- **Raw event stream:** Aaron's `--key-events` idea, reworked:
  - it lives behind the key-source interface
  - xkbcommon is loaded with `dlopen`
  - FIFO reconnects are handled
  - held keys reset when the feeder disconnects

  This gives LinDeck real Caps Lock and the full laptop layout.
- **Raw VT keyboard** (`KDSKBMODE` `K_MEDIUMRAW`) for the Linux console
  without root, with a watchdog that restores the keyboard mode.
- **The kitty keyboard protocol**, in terminals that support it.
- **Loading libX11 with `dlopen`**, as libvterm already is, so a system
  without X libraries can run `-p` and console mode.

## To discover while building

These are left open on purpose and will be settled during the work:

1. Shift+punctuation and Shift+digits: use a US map in the first version, or
   bind by character (affects the live-region clear commands).
2. The Escape timeout: whether 25 ms works on the console, over SSH and on
   LinDeck, and whether it needs to be a setting.
3. Whether `-p` should refuse to start when stdin is not a terminal, or
   allow pipes for testing.
4. Single-chord homes, or dropping, for each multi-press command: spell and
   phonetic line, spell and phonetic word, phonetic character, date, clear
   reading window.
