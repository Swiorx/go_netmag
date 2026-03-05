package main

import (
	"bufio"
	"bytes"
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/influxdata/go-ping"
)

type ScanResult struct {
	IP       string
	Hostname string
	Time     time.Duration
}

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

	fmt.Printf("\nStarting scanning from %s to %s with concurrency limit %d and timeout %v...\n", startIP.String(), endIP.String(), concurrencyLimit, timeout)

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

		time.Sleep(2 * time.Millisecond)
	}

	wg.Wait()

	sort.Slice(results, func(i, j int) bool {
		ip1 := net.ParseIP(results[i].IP)
		ip2 := net.ParseIP(results[j].IP)
		return bytes.Compare(ip1, ip2) < 0
	})

	return results, totalScanned
}

func main() {
	showProgress := flag.Bool("y", false, "show per-ping status messages")
	concurrency := flag.Int("c", 100, "concurrency limit for pings")
	timeoutMs := flag.Int("t", 1000, "ping timeout per host in milliseconds")
	help := flag.Bool("h", false, "show usage")

	flag.Usage = func() {
		fmt.Printf("Usage: %s [options] <IP/CIDR>\n", os.Args[0])
		fmt.Println("Options:")
		flag.VisitAll(func(f *flag.Flag) {
			fmt.Printf("  -%s\t%s (default %q)\n", f.Name, f.Usage, f.DefValue)
		})
	}

	flag.Parse()

	if *help {
		flag.Usage()
		return
	}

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
	fmt.Printf("\nScan completed in: %v\n", durata)
}
