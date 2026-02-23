//рабочая

package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const workers = 100

type Device struct {
	IP   string
	MAC  string
	Name string
}

type NetInfo struct {
	Net   *net.IPNet
	Iface string
}

func main() {
	sysHostname, _ := os.Hostname()

	fmt.Println("=== Мой компьютер ===")
	localIPs := make(map[string]Device)

	// Собираем все локальные IP с их MAC и интерфейсом
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || len(i.HardwareAddr) == 0 {
			continue
		}

		addrs, _ := i.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}
			ip := ipnet.IP.String()

			name := getHostname(ip)
			if name == "Unknown" {
				name = sysHostname
			}
			if name == ip || name == "" {
				name = "Local-Machine"
			}

			localIPs[ip] = Device{
				IP:   fmt.Sprintf("%s (%s)", ip, i.Name),
				MAC:  i.HardwareAddr.String(),
				Name: name,
			}

			fmt.Printf("%-22s %-20s %s\n", localIPs[ip].IP, localIPs[ip].MAC, localIPs[ip].Name)
		}
	}

	fmt.Println("\n=== Устройства в сети ===")

	// Собираем все IP для сканирования
	var allIPs []string
	for _, n := range getNetworks() {
		for _, ip := range hosts(n.Net) {
			if _, exists := localIPs[ip]; !exists {
				allIPs = append(allIPs, ip+"|"+n.Iface)
			}
		}
	}

	results := make(chan Device, len(allIPs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)

	// Запускаем воркеры для проверки адресов
	for _, entry := range allIPs {
		wg.Add(1)
		sem <- struct{}{}

		go func(entry string) {
			defer wg.Done()
			defer func() { <-sem }()

			parts := strings.Split(entry, "|")
			ip, iface := parts[0], parts[1]

			if isAlive(ip) {
				mac := getMAC(ip)
				if mac != "" {
					results <- Device{
						IP:   fmt.Sprintf("%s (%s)", ip, iface),
						MAC:  mac,
						Name: getHostname(ip),
					}
				}
			}
		}(entry)
	}

	// Закрываем канал, когда все горутины отработают
	go func() {
		wg.Wait()
		close(results)
	}()

	// Выводим результаты по мере их поступления
	for d := range results {
		fmt.Printf("%-22s %-20s %s\n", d.IP, d.MAC, d.Name)
	}
}

func getNetworks() []NetInfo {
	var nets []NetInfo
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				nets = append(nets, NetInfo{
					Net:   ipnet,
					Iface: i.Name,
				})
			}
		}
	}
	return nets
}

func isAlive(ip string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	// macOS/Linux: один ping-пакет
	cmd := exec.CommandContext(ctx, "ping", "-c", "1", ip)
	return cmd.Run() == nil
}

func getMAC(ip string) string {
	// macOS/Linux: arp -n <ip>
	cmd := exec.Command("arp", "-n", ip)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}

	for _, f := range strings.Fields(string(out)) {
		if strings.Count(f, ":") == 5 {
			return f
		}
	}

	return ""
}

func getHostname(ip string) string {
	names, err := net.LookupAddr(ip)
	if err == nil && len(names) > 0 {
		return strings.TrimSuffix(names[0], ".")
	}
	return "Unknown"
}

func hosts(n *net.IPNet) []string {
	var ips []string
	ip := n.IP.Mask(n.Mask)
	for ip = inc(ip); n.Contains(ip); ip = inc(ip) {
		ips = append(ips, ip.String())
	}
	if len(ips) > 2 {
		return ips[1 : len(ips)-1]
	}
	return ips
}

func inc(ip net.IP) net.IP {
	ip = append(net.IP(nil), ip...)
	for j := len(ip) - 1; j >= 0; j-- {
		ip[j]++
		if ip[j] > 0 {
			break
		}
	}
	return ip
}
