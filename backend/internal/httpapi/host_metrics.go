package httpapi

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

type HostMetrics struct {
	CPUCount             int       `json:"cpu_count"`
	LoadAverage          []float64 `json:"load_average,omitempty"`
	UptimeSeconds        float64   `json:"uptime_seconds,omitempty"`
	MemoryTotalBytes     uint64    `json:"memory_total_bytes,omitempty"`
	MemoryAvailableBytes uint64    `json:"memory_available_bytes,omitempty"`
	DiskTotalBytes       uint64    `json:"disk_total_bytes,omitempty"`
	DiskAvailableBytes   uint64    `json:"disk_available_bytes,omitempty"`
	NetworkRXBytes       uint64    `json:"network_rx_bytes,omitempty"`
	NetworkTXBytes       uint64    `json:"network_tx_bytes,omitempty"`
}

// collectHostMetrics reports the metrics visible from inside the container. Every probe is
// best effort: a platform that does not expose /proc (or the root filesystem) simply leaves
// the corresponding field zero instead of failing the whole endpoint.
func collectHostMetrics() HostMetrics {
	m := HostMetrics{CPUCount: runtime.NumCPU()}
	if data, err := os.ReadFile("/proc/loadavg"); err == nil {
		m.LoadAverage = parseLoadAverage(string(data))
	}
	if data, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(data))
		if len(fields) > 0 {
			m.UptimeSeconds, _ = strconv.ParseFloat(fields[0], 64)
		}
	}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		m.MemoryTotalBytes, m.MemoryAvailableBytes = parseMemoryInfo(string(data))
	}
	if data, err := os.ReadFile("/proc/net/dev"); err == nil {
		m.NetworkRXBytes, m.NetworkTXBytes = parseNetworkCounters(string(data))
	}
	m.DiskTotalBytes, m.DiskAvailableBytes = rootFilesystemUsage()
	return m
}

func parseLoadAverage(raw string) []float64 {
	fields := strings.Fields(raw)
	if len(fields) < 3 {
		return nil
	}
	out := make([]float64, 0, 3)
	for _, field := range fields[:3] {
		v, err := strconv.ParseFloat(field, 64)
		if err != nil {
			return nil
		}
		out = append(out, v)
	}
	return out
}

func parseMemoryInfo(raw string) (uint64, uint64) {
	var total, available uint64
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		bytes := value * 1024
		switch strings.TrimSuffix(fields[0], ":") {
		case "MemTotal":
			total = bytes
		case "MemAvailable":
			available = bytes
		}
	}
	return total, available
}

func parseNetworkCounters(raw string) (uint64, uint64) {
	var rx, tx uint64
	for _, line := range strings.Split(raw, "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "Inter-|face" {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) < 9 {
			continue
		}
		r, _ := strconv.ParseUint(fields[0], 10, 64)
		t, _ := strconv.ParseUint(fields[8], 10, 64)
		rx += r
		tx += t
	}
	return rx, tx
}
