package main

import (
	"fmt"
	"net"
)

type SubnetInfo struct {
	IPAddress  string `json:"ip"`
	Network    string `json:"network"`
	Broadcast  string `json:"broadcast"`
	SubnetMask string `json:"mask"`
	Hosts      int    `json:"hosts"`
	MinHost    string `json:"min_host"`
	MaxHost    string `json:"max_host"`
}

func CalculateSubnet(cidr string) (SubnetInfo, error) {
	ip, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return SubnetInfo{}, fmt.Errorf("format IP invalid: formatul IP/PREFIX RETEA")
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

	return SubnetInfo{
		IPAddress:  ip.String(),
		Network:    ipnet.IP.String(),
		Broadcast:  broadcast.String(),
		SubnetMask: net.IP(ipnet.Mask).String(),
		Hosts:      hosts,
		MinHost:    minhost.String(),
		MaxHost:    maxhost.String(),
	}, nil
}

func main() {
	cidr := "192.168.123.0/18"
	subnetInfo, err := CalculateSubnet(cidr)
	if err != nil {
		fmt.Println("Eroare:", err)
		return
	}

	fmt.Printf("IP: %s\n", subnetInfo.IPAddress)
	fmt.Printf("Rețea: %s\n", subnetInfo.Network)
	fmt.Printf("Broadcast: %s\n", subnetInfo.Broadcast)
	fmt.Printf("Masca de rețea: %s\n", subnetInfo.SubnetMask)
	fmt.Printf("Număr de host-uri: %d\n", subnetInfo.Hosts)
	fmt.Printf("Primul host: %s\n", subnetInfo.MinHost)
	fmt.Printf("Ultimul host: %s\n", subnetInfo.MaxHost)
}
