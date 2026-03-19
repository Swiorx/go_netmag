package main

import (
	"bufio"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/influxdata/go-ping"
)

//go:embed all:frontend/dist
var frontendAssets embed.FS

// --- STRUCTURI PENTRU API-UL WEB (SVELTE) ---
type ScanRequest struct {
	IP     string `json:"ip"`
	Subnet string `json:"subnet"`
	Option string `json:"option"`
}

type WebScanResult struct {
	IP       string `json:"ip"`
	Hostname string `json:"hostname"`
	Time     string `json:"time"`
}

type ScanResponse struct {
	Results      []WebScanResult `json:"results"`
	TotalScanned int             `json:"total_scanned"`
	Duration     string          `json:"duration"`
}

type SubnetRequest struct {
	CIDR string `json:"cidr"`
}

type SubnetInfo struct {
	IPAddress  string `json:"ip"`
	Network    string `json:"network"`
	Broadcast  string `json:"broadcast"`
	SubnetMask string `json:"mask"`
	Hosts      int    `json:"hosts"`
	MinHost    string `json:"min_host"`
	MaxHost    string `json:"max_host"`
}

// --- STRUCTURI PENTRU CLI (TERMINAL) ---
type ScanResult struct {
	IP       string
	Hostname string
	Time     time.Duration
}

// ==========================================
// LOGICA SUBNET CALCULATOR
// ==========================================
func CalculateSubnet(cidr string) (SubnetInfo, error) {
	ip, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return SubnetInfo{}, fmt.Errorf("format IP invalid: folosește formatul IP/PREFIX (ex: 192.168.1.0/24)")
	}

	broadcast := make(net.IP, len(ipnet.IP))
	for i := 0; i < len(ipnet.IP); i++ {
		broadcast[i] = ipnet.IP[i] | ^ipnet.Mask[i]
	}

	maxhost := make(net.IP, len(ipnet.IP))
	copy(maxhost, broadcast[:])
	maxhost[len(maxhost)-1]--

	minhost := make(net.IP, len(ipnet.IP))
	copy(minhost, ipnet.IP[:len(ipnet.IP)])
	minhost[len(minhost)-1]++

	prefixLen, _ := ipnet.Mask.Size()
	hosts := 0
	if prefixLen < 32 {
		hosts = (1 << (32 - prefixLen)) - 2
	}
	if hosts < 0 {
		hosts = 0
	}

	ipOnly := strings.Split(ip.String(), "/")[0]

	return SubnetInfo{
		IPAddress:  ipOnly,
		Network:    ipnet.IP.String(),
		Broadcast:  broadcast.String(),
		SubnetMask: net.IP(ipnet.Mask).String(),
		Hosts:      hosts,
		MinHost:    minhost.String(),
		MaxHost:    maxhost.String(),
	}, nil
}

func subnetHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SubnetRequest
	json.NewDecoder(r.Body).Decode(&req)

	info, err := CalculateSubnet(req.CIDR)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(info)
}

// ==========================================
// LOGICA PING SWEEP
// ==========================================
func incrementIP(ip net.IP) {
	for j := len(ip) - 1; j >= 0; j-- {
		ip[j]++
		if ip[j] > 0 {
			break
		}
	}
}

func getHostname(ip string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()

	var r net.Resolver
	names, err := r.LookupAddr(ctx, ip)
	if err != nil || len(names) == 0 {
		return ""
	}
	return strings.TrimSuffix(names[0], ".")
}

func FastICMPPingSweep(startIP, endIP net.IP, timeout time.Duration, concurrencyLimit int, showProgress bool) ([]ScanResult, int) {
	var results []ScanResult
	var wg sync.WaitGroup
	var mu sync.Mutex
	totalScanned := 0

	concurrentProcesses := make(chan struct{}, concurrencyLimit)

	if showProgress {
		fmt.Printf("\nStarting scanning from %s to %s with concurrency limit %d and timeout %v...\n", startIP.String(), endIP.String(), concurrencyLimit, timeout)
	}

	currIP := make(net.IP, len(startIP))
	copy(currIP, startIP)

	for bytes.Compare(currIP, endIP) <= 0 {
		targetIP := currIP.String()
		wg.Add(1)
		totalScanned++

		go func(ip string) {
			defer wg.Done()

			concurrentProcesses <- struct{}{}
			defer func() { <-concurrentProcesses }()

			pinger, err := ping.NewPinger(ip)
			if err != nil {
				return
			}

			pinger.SetPrivileged(true)

			pinger.Count = 2
			pinger.Interval = 20 * time.Millisecond
			pinger.Timeout = timeout

			pinger.Run()

			if showProgress {
				fmt.Printf("\nPinging: %s ", ip)
			}

			if pinger.Statistics().PacketsRecv > 0 {
				name := getHostname(ip)
				mu.Lock()
				results = append(results, ScanResult{IP: ip, Hostname: name, Time: pinger.Statistics().AvgRtt})
				mu.Unlock()
			}
		}(targetIP)

		incrementIP(currIP)
		time.Sleep(2 * time.Millisecond) // Pacing pentru stabilitate
	}

	wg.Wait()

	sort.Slice(results, func(i, j int) bool {
		ip1 := net.ParseIP(results[i].IP).To4()
		ip2 := net.ParseIP(results[j].IP).To4()
		return bytes.Compare(ip1, ip2) < 0
	})

	return results, totalScanned
}

func scanHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ScanRequest
	json.NewDecoder(r.Body).Decode(&req)

	ipStr := strings.TrimSpace(req.IP)
	ipStr = strings.TrimSuffix(ipStr, ".")
	dots := strings.Count(ipStr, ".")
	for dots < 3 {
		ipStr += ".0"
		dots++
	}

	fullCIDR := fmt.Sprintf("%s/%s", ipStr, req.Subnet)
	ip, ipnet, err := net.ParseCIDR(fullCIDR)
	if err != nil {
		http.Error(w, "Format IP invalid", http.StatusBadRequest)
		return
	}
	ip = ip.To4()
	networkIP := ipnet.IP.To4()
	mask := ipnet.Mask

	startOfNet := make(net.IP, 4)
	copy(startOfNet, networkIP)
	if startOfNet[3] == 0 {
		startOfNet[3]++
	}

	bcast := make(net.IP, 4)
	for i := 0; i < 4; i++ {
		bcast[i] = networkIP[i] | ^mask[i]
	}
	endOfNet := make(net.IP, 4)
	copy(endOfNet, bcast)
	if endOfNet[3] == 255 {
		endOfNet[3]--
	}

	var startIP, endIP net.IP
	switch req.Option {
	case "1":
		startIP = make(net.IP, 4)
		copy(startIP, ip)
		endIP = make(net.IP, 4)
		copy(endIP, endOfNet)
	case "2":
		startIP = make(net.IP, 4)
		copy(startIP, startOfNet)
		endIP = make(net.IP, 4)
		copy(endIP, endOfNet)
	case "3":
		startIP = make(net.IP, 4)
		copy(startIP, ip)
		endIP = make(net.IP, 4)
		copy(endIP, ip)
	default:
		http.Error(w, "Opțiune invalidă", http.StatusBadRequest)
		return
	}

	startTime := time.Now()

	rawResults, totalScanned := FastICMPPingSweep(startIP, endIP, 800*time.Millisecond, 100, false)

	var webResults []WebScanResult
	for _, res := range rawResults {
		name := res.Hostname
		if name == "" {
			name = "N/A"
		}
		webResults = append(webResults, WebScanResult{
			IP:       res.IP,
			Hostname: name,
			Time:     res.Time.String(),
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ScanResponse{
		Results:      webResults,
		TotalScanned: totalScanned,
		Duration:     time.Since(startTime).String(),
	})
}

// ==========================================
// FUNCȚIA MAIN (RUTARE CLI vs SERVER WEB)
// ==========================================
func main() {
	showProgress := flag.Bool("y", false, "show per-ping status messages")
	concurrency := flag.Int("c", 100, "concurrency limit for pings")
	timeoutMs := flag.Int("t", 1000, "ping timeout per host in milliseconds")
	help := flag.Bool("h", false, "show usage")
	serverMode := flag.Bool("server", false, "Porneste serverul Web (Svelte UI)")

	flag.Usage = func() {
		fmt.Printf("Usage: %s [options] <IP/CIDR>\n", os.Args[0])
		fmt.Println("Options:")
		flag.VisitAll(func(f *flag.Flag) {
			fmt.Printf("  -%s\t%s (default %v)\n", f.Name, f.Usage, f.DefValue)
		})
	}

	flag.Parse()

	if *help {
		flag.Usage()
		return
	}

	// --- MODUL SERVER WEB ---
	if *serverMode {
		distFS, err := fs.Sub(frontendAssets, "frontend/dist")
		if err != nil {
			fmt.Println("Error extracting frontend assets:", err)
			return
		}

		http.Handle("/", http.FileServer(http.FS(distFS)))
		http.HandleFunc("/scan", scanHandler)
		http.HandleFunc("/subnet", subnetHandler)

		fmt.Println("Server started at http://localhost:8080")
		err = http.ListenAndServe(":8080", nil)
		if err != nil {
			fmt.Println("Eroare la pornirea serverului:", err)
		}
		return
	}

	// --- MODUL CLI CLASIC ---
	input := "192.168.11.0/24"
	if flag.NArg() > 0 {
		input = flag.Arg(0)
	}

	concurrencyLimit := *concurrency
	timeout := *timeoutMs

	input = strings.TrimSpace(input)
	var ipStr, maskStr string

	if strings.Contains(input, "/") {
		parts := strings.Split(input, "/")
		ipStr, maskStr = parts[0], parts[1]
	} else {
		ipStr, maskStr = input, "24"
	}

	ipStr = strings.TrimSuffix(ipStr, ".")
	dots := strings.Count(ipStr, ".")
	for dots < 3 {
		ipStr += ".0"
		dots++
	}

	normalizedInput := fmt.Sprintf("%s/%s", ipStr, maskStr)
	ip, ipnet, err := net.ParseCIDR(normalizedInput)
	if err != nil {
		fmt.Printf("Error parsing: %v\n", err)
		return
	}
	ip = ip.To4()

	startOfNet := make(net.IP, len(ipnet.IP))
	copy(startOfNet, ipnet.IP)
	if startOfNet[len(startOfNet)-1] == 0 {
		startOfNet[len(startOfNet)-1]++
	}

	bcast := make(net.IP, len(ipnet.IP))
	for i := 0; i < len(ipnet.IP); i++ {
		bcast[i] = ipnet.IP[i] | ^ipnet.Mask[i]
	}
	endOfNet := make(net.IP, len(bcast))
	copy(endOfNet, bcast)
	if endOfNet[len(endOfNet)-1] == 255 {
		endOfNet[len(endOfNet)-1]--
	}

	var startIP, endIP net.IP

	if ip.Equal(ipnet.IP) {
		startIP, endIP = startOfNet, endOfNet
	} else {
		fmt.Printf("\nTarget: %s (Network: %s)\n", ip.String(), ipnet.String())
		fmt.Println("1. Sweep from this IP to the end of the subnet")
		fmt.Println("2. Scan the entire network")
		fmt.Println("3. Scan only this IP")
		fmt.Print("Choice: ")

		reader := bufio.NewReader(os.Stdin)
		alegere, _ := reader.ReadString('\n')
		alegere = strings.TrimSpace(alegere)

		switch alegere {
		case "1":
			startIP, endIP = ip, endOfNet
		case "2":
			startIP, endIP = startOfNet, endOfNet
		case "3":
			startIP, endIP = ip, ip
		default:
			fmt.Println("Invalid choice. Exiting...")
			return
		}
	}

	start := time.Now()
	results, totalScanned := FastICMPPingSweep(startIP, endIP, (time.Duration(timeout) * time.Millisecond), concurrencyLimit, *showProgress)
	durata := time.Since(start)

	fmt.Println("\n\nActive Hosts:")
	if len(results) == 0 {
		fmt.Println("No active hosts found.")
	}
	for _, res := range results {
		if res.Hostname != "" {
			fmt.Printf(" - %-10s %s time=%-5v\n", res.IP, res.Hostname, res.Time)
		} else {
			fmt.Printf(" - %-10s time=%-5v\n", res.IP, res.Time)
		}
	}
	fmt.Printf("\nSummary: Scanned %d IP addresses, found %d active hosts.\n", totalScanned, len(results))
	fmt.Printf("Scan completed in: %v\n", durata)
}
