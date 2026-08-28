# PortEx

PortEx is a standalone, lightweight command-line utility written in Go for managing UPnP IGD port mappings and performing network diagnostics.

## Features

- Zero external runtime dependencies (single static binary).
- Direct SSDP multicast discovery and gateway control over UPnP IGD SOAP protocol.
- Port forwarding (add, list, delete, flush) with protocol and lease duration support.
- Local listening port inspection.
- External WAN port reachability verification.
- Temporary TCP listener for connectivity testing.

## Installation

### One-line Install (PowerShell)
```powershell
irm https://github.com/RedArtem39/portex/releases/latest/download/install.ps1 | iex
```

### Manual / Build from Source
Requires Go 1.20+:
```bash
git clone https://github.com/RedArtem39/portex.git
cd portex
go build -ldflags="-s -w" -o portex.exe .
```

To install to User PATH, run `install.bat` or `install.ps1`.
To uninstall, run `uninstall.bat` or `uninstall.ps1`.


## Usage

```text
portex [command|flags]

Commands:
  list, ls                     List active UPnP port mappings
  add, forward <port>          Forward external port to local host
  del, rm <port>               Delete external port mapping
  check <port>                 Check external WAN port reachability
  scan                         Scan local listening TCP ports
  listen <port>                Start temporary TCP test listener
  info, ip                     Show Gateway, LAN and WAN IP info
  flush, nuke                  Flush all UPnP port mappings on gateway

Options:
  -l                           List active UPnP port mappings
  -a <port>                    External port to forward
  -to <port>                   Internal destination port (default: same as -a)
  -p <tcp|udp>                 Protocol (default: tcp)
  -desc <text>                 Description label (default: portex)
  -lease <sec>                 Lease duration in seconds (default: 0 = permanent)
  -d <port>                    Delete port mapping
  -c <port>                    Check WAN port reachability
  -s                           Scan local listening ports
  -f                           Flush all UPnP mappings
  -listen <port>               Start temporary TCP test listener
  -i                           Show network info
  -h, --help                   Show this help message
```

## Examples

### View Network Information
```bash
$ portex info
Gateway:     Archer C64 AC1200 MU-MIMO Wi-Fi Router (192.168.0.1)
WAN IP:      134.249.85.87
LAN IP:      192.168.0.239
```

### List Active Port Mappings
```bash
$ portex list
ID    PROTO  WAN PORT     LAN TARGET             LEASE  DESCRIPTION
---------------------------------------------------------------------------
*0    UDP    62123        192.168.0.239:41641    7200s  tailscale-portmap
 1    UDP    39531        192.168.0.117:39531    7200s  WebTorrent Torrent
 2    TCP    39531        192.168.0.117:39531    7200s  WebTorrent Torrent
*3    UDP    51543        192.168.0.239:51543    inf    Teredo
---------------------------------------------------------------------------
Total: 4 mapping(s). (* = forwarded to this host)
```

### Forward Port
```bash
# Forward external TCP port 8080 to local port 8080
$ portex add 8080

# Forward external port 80 to internal port 7860 with description
$ portex add 80 -to 7860 -desc "Forge WebUI"

# Forward UDP port with temporary lease (2 hours)
$ portex add 51820 -p udp -lease 7200 -desc "WireGuard"
```

### Delete Port Mapping
```bash
$ portex del 8080
[OK] Deleted port mapping 8080 (TCP)
```

### Check External WAN Reachability
```bash
$ portex check 8080
Port 8080: OPEN (reachable (direct socket), 42ms)
```

### Scan Local Listening Ports
```bash
$ portex scan
PORT     SERVICE              STATE
----------------------------------------
445      SMB                  LISTENING
7860     Forge/WebUI          LISTENING
```

### Test Listener
```bash
$ portex listen 8080
Listening on 0.0.0.0:8080 (TCP). Press Ctrl+C to stop.
[2026-08-28 21:30:00] Connection #1 from 192.168.0.1:54321
```

## Exit Codes

- `0`: Success
- `1`: Error (gateway unreachable, invalid arguments, router rejected request)

## License

Dedicated to the public domain under the [Creative Commons CC0 1.0 Universal](LICENSE) License.
