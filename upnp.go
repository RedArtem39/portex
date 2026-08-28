package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ssdpMulticastAddr = "239.255.255.250:1900"
)

type Mapping struct {
	Index        int
	ExternalPort int
	Protocol     string
	InternalIP   string
	InternalPort int
	Description  string
	Enabled      bool
	LeaseSeconds int
}

type RouterInfo struct {
	FriendlyName string
	Manufacturer string
	ModelName    string
	GatewayIP    string
	LocalIP      string
	ExternalIP   string
	ControlURL   string
	ServiceType  string
	ProtocolType string // UPnP or NAT-PMP
}

type Engine struct {
	Info       RouterInfo
	Discovered bool
	mu         sync.Mutex
}

func NewEngine() *Engine {
	e := &Engine{
		Info: RouterInfo{
			FriendlyName: "Generic Router",
			GatewayIP:    "192.168.0.1",
			LocalIP:      "127.0.0.1",
			ExternalIP:   "Unknown",
			ProtocolType: "UPnP IGD",
		},
	}
	e.detectLocalIP()
	return e
}

func (e *Engine) detectLocalIP() string {
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
				if ip4 := ipNet.IP.To4(); ip4 != nil {
					s := ip4.String()
					if strings.HasPrefix(s, "192.168.") || (strings.HasPrefix(s, "10.") && !strings.HasPrefix(s, "100.")) {
						e.Info.LocalIP = s
						parts := strings.Split(s, ".")
						e.Info.GatewayIP = fmt.Sprintf("%s.%s.%s.1", parts[0], parts[1], parts[2])
						return s
					}
				}
			}
		}
	}

	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err == nil {
		defer conn.Close()
		e.Info.LocalIP = conn.LocalAddr().(*net.UDPAddr).IP.String()
	}
	return e.Info.LocalIP
}

func (e *Engine) Discover(timeout time.Duration) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.detectLocalIP()

	// 1. Multicast SSDP Search on all active network interfaces
	msg := "M-SEARCH * HTTP/1.1\r\n" +
		"HOST: 239.255.255.250:1900\r\n" +
		"MAN: \"ssdp:discover\"\r\n" +
		"MX: 2\r\n" +
		"ST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\n\r\n"

	locRegex := regexp.MustCompile(`(?i)LOCATION:\s*(\S+)`)
	var locations []string

	raddr, err := net.ResolveUDPAddr("udp4", ssdpMulticastAddr)
	if err == nil {
		conn, err := net.ListenUDP("udp4", nil)
		if err == nil {
			conn.SetDeadline(time.Now().Add(timeout))
			conn.WriteTo([]byte(msg), raddr)

			buf := make([]byte, 4096)
			for {
				n, _, err := conn.ReadFrom(buf)
				if err != nil {
					break
				}
				match := locRegex.FindStringSubmatch(string(buf[:n]))
				if len(match) > 1 {
					loc := strings.TrimSpace(match[1])
					locations = append(locations, loc)
					break
				}
			}
			conn.Close()
		}
	}

	// 2. Direct Probe of standard Gateway URLs
	gw := e.Info.GatewayIP
	directPaths := []string{
		":1900/rootDesc.xml",
		":1900/igd.xml",
		":49152/rootDesc.xml",
		":49152/igd.xml",
		":5000/rootDesc.xml",
		":5555/rootDesc.xml",
		":2869/gatedesc.xml",
		":80/rootDesc.xml",
		"/rootDesc.xml",
		"/igd.xml",
	}

	for _, p := range directPaths {
		locations = append(locations, "http://"+gw+p)
	}

	for _, loc := range locations {
		if e.parseXMLDescription(loc) {
			e.FetchExternalIP()
			e.Discovered = true
			return true
		}
	}

	if e.Info.ControlURL != "" {
		e.FetchExternalIP()
		e.Discovered = true
		return true
	}

	return false
}

func (e *Engine) parseXMLDescription(descURL string) bool {
	client := http.Client{Timeout: 1200 * time.Millisecond}
	req, err := http.NewRequest("GET", descURL, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "PortEx/2.0")

	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false
	}

	parsedURL, err := url.Parse(descURL)
	if err != nil {
		return false
	}
	baseURL := fmt.Sprintf("%s://%s", parsedURL.Scheme, parsedURL.Host)
	e.Info.GatewayIP = parsedURL.Hostname()

	decoder := xml.NewDecoder(bytes.NewReader(body))
	var currentElement string
	var serviceType, controlURL string

	for {
		t, err := decoder.Token()
		if err != nil {
			break
		}
		switch se := t.(type) {
		case xml.StartElement:
			currentElement = se.Name.Local
		case xml.CharData:
			text := strings.TrimSpace(string(se))
			if text == "" {
				continue
			}
			if currentElement == "friendlyName" && e.Info.FriendlyName == "Generic Router" {
				e.Info.FriendlyName = text
			}
			if currentElement == "manufacturer" && e.Info.Manufacturer == "" {
				e.Info.Manufacturer = text
			}
			if currentElement == "modelName" && e.Info.ModelName == "" {
				e.Info.ModelName = text
			}
			if currentElement == "serviceType" {
				serviceType = text
			}
			if currentElement == "controlURL" {
				controlURL = text
			}
		case xml.EndElement:
			if se.Name.Local == "service" {
				if strings.Contains(serviceType, "WANIPConnection") || strings.Contains(serviceType, "WANPPPConnection") {
					e.Info.ServiceType = serviceType
					if strings.HasPrefix(controlURL, "http") {
						e.Info.ControlURL = controlURL
					} else if strings.HasPrefix(controlURL, "/") {
						e.Info.ControlURL = baseURL + controlURL
					} else {
						e.Info.ControlURL = baseURL + "/" + controlURL
					}
					return true
				}
				serviceType = ""
				controlURL = ""
			}
		}
	}
	return false
}

func (e *Engine) soapRequest(action string, args map[string]string) ([]byte, error) {
	if e.Info.ControlURL == "" || e.Info.ServiceType == "" {
		return nil, fmt.Errorf("UPnP router not initialized")
	}

	var bodyBuilder strings.Builder
	for k, v := range args {
		bodyBuilder.WriteString(fmt.Sprintf("<%s>%s</%s>", k, v, k))
	}

	soapMsg := fmt.Sprintf(`<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
<s:Body>
<u:%s xmlns:u="%s">
%s
</u:%s>
</s:Body>
</s:Envelope>`, action, e.Info.ServiceType, bodyBuilder.String(), action)

	req, err := http.NewRequestWithContext(context.Background(), "POST", e.Info.ControlURL, strings.NewReader(soapMsg))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", fmt.Sprintf(`"%s#%s"`, e.Info.ServiceType, action))
	req.Header.Set("User-Agent", "PortEx/2.0")

	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	return io.ReadAll(resp.Body)
}

func (e *Engine) FetchExternalIP() string {
	resp, err := e.soapRequest("GetExternalIPAddress", nil)
	if err == nil {
		re := regexp.MustCompile(`<NewExternalIPAddress>(.*?)</NewExternalIPAddress>`)
		if match := re.FindSubmatch(resp); len(match) > 1 {
			ip := string(match[1])
			if ip != "0.0.0.0" && ip != "" {
				e.Info.ExternalIP = ip
				return ip
			}
		}
	}

	// Fallback to global web check
	resolvers := []string{
		"https://api.ipify.org",
		"https://icanhazip.com",
		"https://ifconfig.me/ip",
	}

	client := http.Client{Timeout: 2 * time.Second}
	for _, rURL := range resolvers {
		r, err := client.Get(rURL)
		if err == nil {
			defer r.Body.Close()
			b, _ := io.ReadAll(r.Body)
			ip := strings.TrimSpace(string(b))
			if ip != "" && !strings.Contains(ip, "<") {
				e.Info.ExternalIP = ip
				return ip
			}
		}
	}

	return e.Info.ExternalIP
}

func (e *Engine) ListMappings() []Mapping {
	var mappings []Mapping

	for i := 0; i < 200; i++ {
		resp, err := e.soapRequest("GetGenericPortMappingEntry", map[string]string{
			"NewPortMappingIndex": strconv.Itoa(i),
		})
		if err != nil || strings.Contains(string(resp), "errorCode") || strings.Contains(string(resp), "713") {
			break
		}

		extPortRe := regexp.MustCompile(`<NewExternalPort>(.*?)</NewExternalPort>`)
		protoRe := regexp.MustCompile(`<NewProtocol>(.*?)</NewProtocol>`)
		intIPRe := regexp.MustCompile(`<NewInternalClient>(.*?)</NewInternalClient>`)
		intPortRe := regexp.MustCompile(`<NewInternalPort>(.*?)</NewInternalPort>`)
		descRe := regexp.MustCompile(`<NewPortMappingDescription>(.*?)</NewPortMappingDescription>`)
		leaseRe := regexp.MustCompile(`<NewLeaseDuration>(.*?)</NewLeaseDuration>`)

		extMatch := extPortRe.FindSubmatch(resp)
		if len(extMatch) < 2 {
			break
		}
		extP, _ := strconv.Atoi(string(extMatch[1]))
		if extP == 0 {
			break
		}

		proto := "TCP"
		if m := protoRe.FindSubmatch(resp); len(m) > 1 {
			proto = strings.ToUpper(string(m[1]))
		}

		intIP := e.Info.LocalIP
		if m := intIPRe.FindSubmatch(resp); len(m) > 1 {
			intIP = string(m[1])
		}

		intP := extP
		if m := intPortRe.FindSubmatch(resp); len(m) > 1 {
			intP, _ = strconv.Atoi(string(m[1]))
		}

		desc := "PortEx Forward"
		if m := descRe.FindSubmatch(resp); len(m) > 1 {
			desc = string(m[1])
		}

		lease := 0
		if m := leaseRe.FindSubmatch(resp); len(m) > 1 {
			lease, _ = strconv.Atoi(string(m[1]))
		}

		mappings = append(mappings, Mapping{
			Index:        i,
			ExternalPort: extP,
			Protocol:     proto,
			InternalIP:   intIP,
			InternalPort: intP,
			Description:  desc,
			Enabled:      true,
			LeaseSeconds: lease,
		})
	}

	return mappings
}

func (e *Engine) Add(extPort int, intPort int, protocol string, description string, leaseSec int) (bool, string) {
	if intPort == 0 {
		intPort = extPort
	}
	protocol = strings.ToUpper(protocol)
	if protocol != "TCP" && protocol != "UDP" {
		protocol = "TCP"
	}

	args := map[string]string{
		"NewRemoteHost":             "",
		"NewExternalPort":           strconv.Itoa(extPort),
		"NewProtocol":               protocol,
		"NewInternalPort":           strconv.Itoa(intPort),
		"NewInternalClient":         e.Info.LocalIP,
		"NewEnabled":                "1",
		"NewPortMappingDescription": description,
		"NewLeaseDuration":          strconv.Itoa(leaseSec),
	}

	resp, err := e.soapRequest("AddPortMapping", args)
	if err != nil {
		return false, err.Error()
	}

	if strings.Contains(string(resp), "<errorCode>") {
		errDescRe := regexp.MustCompile(`<errorDescription>(.*?)</errorDescription>`)
		if m := errDescRe.FindSubmatch(resp); len(m) > 1 {
			return false, string(m[1])
		}
		return false, "Router rejected UPnP port mapping."
	}

	return true, fmt.Sprintf("Forwarded %d (%s) -> %s:%d", extPort, protocol, e.Info.LocalIP, intPort)
}

func (e *Engine) Delete(extPort int, protocol string) (bool, string) {
	protocol = strings.ToUpper(protocol)
	args := map[string]string{
		"NewRemoteHost":   "",
		"NewExternalPort": strconv.Itoa(extPort),
		"NewProtocol":     protocol,
	}

	resp, err := e.soapRequest("DeletePortMapping", args)
	if err != nil {
		return false, err.Error()
	}

	if strings.Contains(string(resp), "<errorCode>") {
		errDescRe := regexp.MustCompile(`<errorDescription>(.*?)</errorDescription>`)
		if m := errDescRe.FindSubmatch(resp); len(m) > 1 {
			return false, string(m[1])
		}
		return false, "Failed to delete port mapping."
	}

	return true, fmt.Sprintf("Deleted port mapping %d (%s)", extPort, protocol)
}


func (e *Engine) NukeAll() int {
	mappings := e.ListMappings()
	deleted := 0
	for _, m := range mappings {
		if ok, _ := e.Delete(m.ExternalPort, m.Protocol); ok {
			deleted++
		}
	}
	return deleted
}
