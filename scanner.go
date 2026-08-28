package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type PortCheckResult struct {
	Port    int
	Open    bool
	Latency time.Duration
	Details string
}

func CheckPort(ip string, port int) PortCheckResult {
	t0 := time.Now()

	// 1. Direct Web Query
	client := http.Client{Timeout: 3 * time.Second}
	url := fmt.Sprintf("https://portchecker.io/api/v1/query?port=%d&target=%s", port, ip)
	resp, err := client.Get(url)
	if err == nil {
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		bodyStr := strings.ToLower(string(b))
		lat := time.Since(t0)
		if strings.Contains(bodyStr, `"status":true`) || strings.Contains(bodyStr, `"open":true`) || strings.Contains(bodyStr, "open") {
			return PortCheckResult{
				Port:    port,
				Open:    true,
				Latency: lat,
				Details: "reachable (WAN API)",
			}
		}
	}

	// 2. Direct Socket Connection
	d := net.Dialer{Timeout: 1500 * time.Millisecond}
	conn, err := d.Dial("tcp", fmt.Sprintf("%s:%d", ip, port))
	if err == nil {
		conn.Close()
		return PortCheckResult{
			Port:    port,
			Open:    true,
			Latency: time.Since(t0),
			Details: "reachable (direct socket)",
		}
	}

	return PortCheckResult{
		Port:    port,
		Open:    false,
		Latency: time.Since(t0),
		Details: "closed / filtered",
	}
}

func ScanLocalListening() []int {
	commonPorts := []int{
		21, 22, 23, 25, 53, 80, 110, 143, 443, 445, 1194, 1433, 2456, 3306, 3389,
		5173, 5432, 6379, 7860, 8000, 8080, 8188, 8888, 19132, 25565, 27015, 27017, 51820,
	}

	var active []int
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, p := range commonPorts {
		wg.Add(1)
		go func(port int) {
			defer wg.Done()
			ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				mu.Lock()
				active = append(active, port)
				mu.Unlock()
			} else {
				ln.Close()
			}
		}(p)
	}

	wg.Wait()
	return active
}
