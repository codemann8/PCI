# PCI - PC Interface

<img width="256" height="256" alt="PCI logo" src="https://github.com/user-attachments/assets/b4eb26cc-5207-4774-b416-cf941707376f" />

PCI is an interface that allows applications to read and write the memory of
a PC game running on the computer, so that they can autotrack it.

PCI only ever touches **one** process: the one you pick yourself from a list
in PCI's tray menu. Applications talk to PCI over a [gRPC](https://grpc.io/)
API, the `Processes` and `ProcessMemory` services defined in
[protos/pci/pci.proto](protos/pci/pci.proto).

PCI is cross-platform and is meant to work on Windows, MacOS, and Linux
computers (see [Platform support](#platform-support) for the current status).

PCI's process memory code, and the design of its gRPC protocol, come from
[SNI (Super Nintendo Interface)](https://github.com/alttpo/sni) by **jsd1982**.
See [Credits](#credits).

# For End Users

Simply start `PCI.exe` (Windows) or `./pci` (MacOS/Linux) and leave it running.

PCI runs in the system tray only; it does not open a window when it starts.
If you start it a second time, it tells you that PCI is already running.

Once started, a systray icon will appear. The icon shows the current state:
a grey monitor means nothing is attached, a dark blue monitor with a green
dot means a process is attached, and a dark blue monitor with an orange dot
means PCI is waiting for the attached game to start again.

<img width="660" height="170" alt="PCI tray icons: not attached, attached, waiting to reattach" src="https://github.com/user-attachments/assets/24b2f29f-0c26-4733-a7af-61f56093ea4a" />

The idle icon, as it appears in the Windows notification area (enlarged):

<img width="192" height="192" alt="PCI tray icon in the notification area" src="https://github.com/user-attachments/assets/ccd37d90-e565-4ed7-8f8a-6e25771a7ece" />

Clicking the tray icon will reveal this menu:

<img width="197" height="159" alt="PCI tray menu" src="https://github.com/user-attachments/assets/ce51b0e1-e277-4573-8c5f-91fa9cc1cfc1" />

The top menu item is for informational purposes and shows the current state:
"Not attached", "Attached to <game> (pid <n>)", or
"Waiting for <game> to restart (<n> min left)".

The second menu item shows the address PCI's gRPC server is listening on,
for example "gRPC: 127.0.0.1:8193". If the port could not be opened, it says
"gRPC: not listening" and the reason.

The "Attach to process…" menu item opens the process picker. It lists the
running processes with their icon, name, window title, full path and pid.
Type in the filter box to narrow the list by name, path, window title or
pid. Processes you attached to before are shown at the top, marked ★.
Select the game and click "Attach". This click is what gives applications
access to that game; nothing else can attach PCI to a process.

<img width="762" height="592" alt="PCI process picker" src="https://github.com/user-attachments/assets/a45ab32a-a7c8-40f0-b094-9cc25f384dcc" />

The "Detach" menu item stops all memory access. It is greyed out when
nothing is attached.

The "Settings…" menu item opens the settings window, where you can change
the reattach window and the gRPC port, clear the recent list, and see where
the settings file is and which version of PCI is running. See
[Configuration](#configuration).

<img width="641" height="332" alt="PCI settings window" src="https://github.com/user-attachments/assets/6307ae09-8afa-4179-bb7b-b575bd990e8c" />

The "Quit" menu item exits PCI.

If the attached game closes, PCI waits for it to start again. It looks for a
process with the **same full path and file name** and attaches to it
automatically if it appears within the reattach window (5 minutes by
default). If the window runs out, PCI detaches, and you have to attach again
from the picker.

## Configuration

PCI keeps its settings in a JSON file, `config.json`, in its settings and
logs folder (see [Log Files](#log-files)). You can change the settings from
the Settings window; a new gRPC port or reattach window takes effect as soon
as you click Save. PCI does not read any configuration from environment
variables.

The settings are:

| Setting           | config.json key    | Default | Purpose                                                                                                         |
|-------------------|--------------------|---------|-----------------------------------------------------------------------------------------------------------------|
| gRPC port         | `grpc_port`        | 8193    | port on 127.0.0.1 that PCI listens on for gRPC connections (1 to 65535)                                         |
| Reattach window   | `reattach_minutes` | 5       | minutes PCI waits for a closed game to start again; 0 = detach at once (0 to 1440)                             |
| Recent processes  | `recent`           | empty   | processes you attached to before, newest first (up to 20), shown at the top of the picker; cleared from Settings |

If there is no settings file, PCI uses the defaults. If a value in the file
is out of range (a port outside 1 to 65535, or a reattach window below
0), PCI uses the default for that value.

The default port is 8193 so that PCI can run at the same time as SNI, which
uses port 8191 for gRPC.

## Log Files

PCI logs its activity to `pci.log` in its settings and logs folder, next to
`config.json`. The log from the previous run is kept as `pci.log.old`.

On Windows, this folder is `%AppData%\PCI`.

On MacOS, this folder is `~/Library/Application Support/PCI/`.

On Linux, this folder is `$XDG_CONFIG_HOME/PCI/`, or `~/.config/PCI/` if
`$XDG_CONFIG_HOME` is not set.

# How to Build

PCI needs Go 1.26 or newer and a C compiler, because Fyne uses cgo.

## On Windows
```powershell
.\build.ps1          # add -Test to run the tests first
```

`build.ps1` uses MSYS2's `C:\msys64\mingw64\bin\gcc.exe` when `CC` is not set,
and writes `..\PCI.exe` as a GUI app (`-H=windowsgui`, no console window).

## On MacOS
```shell
./build.sh
```

This writes `../pci`. For a proper .app bundle, use `fyne package`.

## On Linux
```shell
sudo apt-get install -y gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev
./build.sh
```

This writes `../pci`. The tray needs a desktop with
StatusNotifierItem/AppIndicator support.

The version comes from the `VERSION` file. `make build` builds for the
current OS, and `make test` runs `go vet` and `go test`.

A Windows build can be cross-compiled from Linux with `gcc-mingw-w64`
(`CGO_ENABLED=1 GOOS=windows CC=x86_64-w64-mingw32-gcc go build ...`).
Linux and MacOS builds have to be made on those systems (or with their cgo
toolchains and SDKs).

After changing the icon `winres/icon.ico` or the version in
`winres/winres.json`, regenerate the Windows resources in `cmd/pci` with
`make winres`.

# For Developers

PCI offers a [gRPC](https://grpc.io/) API as its means of communication with
application clients.

## Security Model

* **Only the user's click attaches.** The only code that attaches PCI to a
  process is the "Attach" button in the process picker, which opens only
  from the tray menu. That click is the user's approval. The gRPC service
  can check whether a request is allowed, but it cannot attach, detach, or
  choose a process. No flag, file, or API chooses the target.
* **One process.** Every request must name the attached process's pid, or
  pid 0, which means "the attached process". Any other pid is refused with
  `PERMISSION_DENIED`. `ListProcesses` returns only the attached process,
  so a client cannot use PCI to see what else is running.
* **Refused until attached.** Before anything is attached, and while PCI is
  waiting for the game to start again, `Read`, `Write`, `ListModules` and
  `QueryImage` fail with `FAILED_PRECONDITION`. Clients can still connect
  before anything is attached: `ListProcesses` then returns an empty list,
  which a client can treat as "the game is not running". Once a process is
  attached, reads and writes to it are both allowed.
* **Reattach is narrow.** Automatic reattach only accepts a process whose
  executable has the same full path and file name (ignoring case on Windows
  and MacOS), within the reattach window. After the window runs out, the
  user must choose again.
* **Local only.** The server listens on `127.0.0.1` only and also refuses
  any caller whose address is not loopback. There is no gRPC-Web listener.
* **No OS processes.** Operating-system executables (under the Windows
  directory, and under /usr/bin, /System/Library, setuid files and so on on
  Linux/MacOS) never appear in the picker and cannot be opened.
* PCI does not enable SeDebugPrivilege and does not need to run as
  administrator. A game running elevated needs PCI elevated too.

Any program running as your user can still talk to PCI on localhost while a
game is attached; it can only reach the game you chose.

## Generating gRPC Client Code
To get started, choose your favorite programming language and use grpc's
`protoc` tool to generate client code using the provided
[pci.proto](protos/pci/pci.proto) file. Its C# namespace is `PCI`, its Go
package is `pci/protos/pci` and its Java package is `com.github.codemann8.pci`.

There is plenty of existing documentation on grpc's tooling, so we consider
such documentation out of the scope of PCI's documentation.

A great UI tool for ad-hoc testing of gRPC services is [grpcui](https://github.com/fullstorydev/grpcui).

To use `grpcui`, invoke it like this on the command line:

```grpcui -plaintext -port 8192 localhost:8193```

This will open the gRPC web UI at [localhost:8192](http://localhost:8192) and interface with PCI at localhost:8193.

PCI has grpc reflection enabled to allow using such ad-hoc testing tools as
`grpcui` or `grpcurl` (`grpcurl -plaintext localhost:8193 list`).

PCI also only exposes the "insecure" grpc protocol and does not make use of
TLS because it only listens on the local computer.

## gRPC Service
In gRPC terms, a "service" is simply a collection of related methods.

PCI offers two gRPC services:
* `Processes`: `ListProcesses`, `ListModules` and `QueryImage`
* `ProcessMemory`: `Read` and `Write`

Like SNI's proto, pci.proto declares no proto package, so the methods are
`/Processes/ListProcesses`, `/Processes/ListModules`,
`/Processes/QueryImage`, `/ProcessMemory/Read` and `/ProcessMemory/Write`.

By default, connect to `127.0.0.1:8193` with plaintext gRPC.

### pid
`ListModules`, `Read`, `Write` and `QueryImage` take a `pid`. pid 0 means
"the process the user attached PCI to", so clients do not need to look up a
pid. Any other value must be the attached process's pid.

### ListProcesses
Returns the attached process if it matches the request, and an empty list
otherwise, including when nothing is attached or PCI is waiting to
reattach. `executable` filters by file name: empty matches anything, a name
ending in `.exe` also matches the name without it, and otherwise the whole
file name must match, ignoring case. `windows_only` keeps only processes
with a visible top-level window.

### ListModules
Returns the module bases of the process, whether it is 64-bit, and its main
module. An empty module name in `Read` or `Write` means the main module.

### Read and Write
Each request holds a list of ops (at most 256), and each op is independent:
a failed op does not fail the others. An op's start address is
module+offset, or offset alone when `absolute` is set.
`pointer_offsets` is a Cheat Engine style pointer chain: read a pointer at
the current address, add the offset, and repeat; the last offset is added
and not dereferenced (at most 16 levels). One op can read at most 64 KiB.
In the response, `alive` is false when the process is gone or cannot be
opened.

### QueryImage
Returns the full path of the process's executable. It does not read the
process's memory.

# Platform support

| | Windows | Linux | macOS |
|---|---|---|---|
| Tray, picker, settings | built and run | builds; started under Xvfb (no tray host there) | not built yet |
| Memory read/write | SNI code; its tests run against PCI's own process | SNI code (process_vm_readv/writev); not tested on a real game | SNI code (mach_vm; needs task_for_pid rights, i.e. root or a debugger entitlement); not built |
| Process icons | SHGetFileInfo, cached | .desktop + hicolor PNG, generic fallback; SVG-only icons fall back | .app bundle .icns (PNG entries, XML Info.plist only); untested |
| Reattach | yes | yes | yes (untested) |

On Linux, Yama `ptrace_scope=1` (the Ubuntu default) blocks reading a
process that is not a child of PCI. Give PCI `cap_sys_ptrace`
(`sudo setcap cap_sys_ptrace=eip ../pci`) or lower `ptrace_scope`.

# Layout

```
cmd/pci/                 main.go, Windows icon/manifest/version resources (*.syso)
internal/latch/          attach / detach / reattach state machine (+ tests)
internal/server/         gRPC services gated by the latch (+ tests)
internal/pcmemory/       process memory readers, from SNI
internal/procs/          process list for the picker, reattach finder, icons
internal/config/         config.json in os.UserConfigDir()/PCI (+ tests)
internal/ui/             Fyne tray menu, process picker, settings window
protos/pci/              pci.proto and generated Go code
winres/                  icon and version info for the Windows resources
build.ps1 / build.sh / Makefile
```

# Credits

PCI's process memory code (`internal/pcmemory`) comes from
[SNI](https://github.com/alttpo/sni), the Super Nintendo Interface designed
and implemented by **jsd1982**, and its gRPC protocol (`protos/pci`) follows
SNI's conventions. SNI is MIT licensed; its license is included as
[LICENSE.SNI](LICENSE.SNI).

The tray UI is built with [Fyne](https://fyne.io/).
