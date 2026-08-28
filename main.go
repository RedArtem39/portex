package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const usageText = `Usage: portex [command|flags]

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

Examples:
  portex list
  portex add 8080
  portex add 80 -to 7860 -desc "Forge WebUI"
  portex del 8080
  portex check 8080
  portex listen 8080
`

var portServices = map[int]string{
	21:    "FTP",
	22:    "SSH",
	23:    "Telnet",
	25:    "SMTP",
	53:    "DNS",
	80:    "HTTP",
	110:   "POP3",
	143:   "IMAP",
	443:   "HTTPS",
	445:   "SMB",
	1194:  "OpenVPN",
	1433:  "MSSQL",
	2456:  "Valheim",
	3306:  "MySQL",
	3389:  "RDP",
	5173:  "Vite/Dev",
	5432:  "PostgreSQL",
	6379:  "Redis",
	7860:  "Forge/WebUI",
	8000:  "HTTP-Alt",
	8080:  "HTTP-Proxy",
	8188:  "ComfyUI",
	8888:  "Jupyter",
	19132: "Minecraft-Bedrock",
	25565: "Minecraft-Java",
	27015: "Source/CS2",
	27017: "MongoDB",
	51820: "WireGuard",
}

func printTable(mappings []Mapping, localIP string) {
	if len(mappings) == 0 {
		fmt.Println("No active UPnP port mappings found.")
		return
	}

	fmt.Printf("%-5s %-6s %-12s %-22s %-6s %s\n", "ID", "PROTO", "WAN PORT", "LAN TARGET", "LEASE", "DESCRIPTION")
	fmt.Println(strings.Repeat("-", 75))

	for _, m := range mappings {
		tag := " "
		if m.InternalIP == localIP {
			tag = "*"
		}
		target := fmt.Sprintf("%s:%d", m.InternalIP, m.InternalPort)
		leaseStr := "inf"
		if m.LeaseSeconds > 0 {
			leaseStr = fmt.Sprintf("%ds", m.LeaseSeconds)
		}
		fmt.Printf("%s%-4d %-6s %-12d %-22s %-6s %s\n",
			tag, m.Index, m.Protocol, m.ExternalPort, target, leaseStr, m.Description)
	}
	fmt.Println(strings.Repeat("-", 75))
	fmt.Printf("Total: %d mapping(s). (* = forwarded to this host)\n", len(mappings))
}

func main() {
	flag.Usage = func() {
		fmt.Print(usageText)
	}

	listFlag := flag.Bool("l", false, "")
	addFlag := flag.Int("a", 0, "")
	toFlag := flag.Int("to", 0, "")
	protoFlag := flag.String("p", "TCP", "")
	descFlag := flag.String("desc", "portex", "")
	leaseFlag := flag.Int("lease", 0, "")
	delFlag := flag.Int("d", 0, "")
	checkFlag := flag.Int("c", 0, "")
	infoFlag := flag.Bool("i", false, "")
	scanFlag := flag.Bool("s", false, "")
	flushFlag := flag.Bool("f", false, "")
	listenFlag := flag.Int("listen", 0, "")

	flag.Parse()

	// Parse subcommands
	args := flag.Args()
	if len(args) > 0 {
		subcmd := strings.ToLower(args[0])
		switch subcmd {
		case "list", "ls":
			*listFlag = true
		case "info", "ip":
			*infoFlag = true
		case "scan":
			*scanFlag = true
		case "flush", "nuke":
			*flushFlag = true
		case "add", "forward":
			if len(args) > 1 {
				p, _ := strconv.Atoi(args[1])
				*addFlag = p
			} else {
				fmt.Fprintln(os.Stderr, "Error: port required. Example: portex add 8080")
				os.Exit(1)
			}
		case "del", "rm", "delete":
			if len(args) > 1 {
				p, _ := strconv.Atoi(args[1])
				*delFlag = p
			} else {
				fmt.Fprintln(os.Stderr, "Error: port required. Example: portex del 8080")
				os.Exit(1)
			}
		case "check":
			if len(args) > 1 {
				p, _ := strconv.Atoi(args[1])
				*checkFlag = p
			} else {
				fmt.Fprintln(os.Stderr, "Error: port required. Example: portex check 8080")
				os.Exit(1)
			}
		case "listen":
			if len(args) > 1 {
				p, _ := strconv.Atoi(args[1])
				*listenFlag = p
			} else {
				*listenFlag = 8080
			}
		case "help", "-h", "--help":
			fmt.Print(usageText)
			return
		default:
			fmt.Fprintf(os.Stderr, "Unknown command: %s\nRun 'portex --help' for usage.\n", args[0])
			os.Exit(1)
		}
	}

	// If no arguments/flags provided, display help and exit
	if len(os.Args) == 1 {
		fmt.Print(usageText)
		return
	}

	// Network actions: local scan does not require gateway discovery
	if *scanFlag {
		active := ScanLocalListening()
		if len(active) == 0 {
			fmt.Println("No common ports actively listening.")
			return
		}
		fmt.Printf("%-8s %-20s %s\n", "PORT", "SERVICE", "STATE")
		fmt.Println(strings.Repeat("-", 40))
		for _, p := range active {
			svc := "Unknown"
			if s, ok := portServices[p]; ok {
				svc = s
			}
			fmt.Printf("%-8d %-20s LISTENING\n", p, svc)
		}
		return
	}

	// Initialize UPnP engine
	engine := NewEngine()
	if !engine.Discover(2 * time.Second) {
		fmt.Fprintln(os.Stderr, "Error: UPnP gateway not found on local network.")
		os.Exit(1)
	}

	if *infoFlag {
		fmt.Printf("Gateway:     %s (%s)\n", engine.Info.FriendlyName, engine.Info.GatewayIP)
		fmt.Printf("WAN IP:      %s\n", engine.Info.ExternalIP)
		fmt.Printf("LAN IP:      %s\n", engine.Info.LocalIP)
		return
	}

	if *listFlag {
		mappings := engine.ListMappings()
		printTable(mappings, engine.Info.LocalIP)
		return
	}

	if *flushFlag {
		deleted := engine.NukeAll()
		fmt.Printf("[OK] Removed %d UPnP mapping(s).\n", deleted)
		return
	}

	if *checkFlag > 0 {
		res := CheckPort(engine.Info.ExternalIP, *checkFlag)
		status := "CLOSED"
		if res.Open {
			status = "OPEN"
		}
		fmt.Printf("Port %d: %s (%s, %v)\n", res.Port, status, res.Details, res.Latency.Round(time.Millisecond))
		return
	}

	if *listenFlag > 0 {
		engine.Add(*listenFlag, *listenFlag, "TCP", "portex", 0)
		RunListener(*listenFlag)
		return
	}

	if *addFlag > 0 {
		target := *toFlag
		if target == 0 {
			target = *addFlag
		}
		ok, msg := engine.Add(*addFlag, target, *protoFlag, *descFlag, *leaseFlag)
		if ok {
			fmt.Printf("[OK] %s\n", msg)
		} else {
			fmt.Fprintf(os.Stderr, "[ERROR] %s\n", msg)
			os.Exit(1)
		}
		return
	}

	if *delFlag > 0 {
		ok, msg := engine.Delete(*delFlag, *protoFlag)
		if ok {
			fmt.Printf("[OK] %s\n", msg)
		} else {
			fmt.Fprintf(os.Stderr, "[ERROR] %s\n", msg)
			os.Exit(1)
		}
		return
	}
}
