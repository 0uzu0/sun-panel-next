package httpapi

import "testing"

func TestParseHostProcMetrics(t *testing.T) {
	load := parseLoadAverage("0.15 0.20 0.30 1/100 1234")
	if len(load) != 3 || load[0] != 0.15 || load[2] != 0.30 {
		t.Fatalf("unexpected load averages: %v", load)
	}
	total, available := parseMemoryInfo("MemTotal: 2048 kB\nMemAvailable: 1024 kB\n")
	if total != 2*1024*1024 || available != 1024*1024 {
		t.Fatalf("unexpected memory bytes: %d %d", total, available)
	}
	rx, tx := parseNetworkCounters("Inter-| Receive | Transmit\n face |bytes packets errs drop fifo frame compressed multicast|bytes packets errs drop fifo colls carrier compressed\n eth0: 100 1 0 0 0 0 0 0 250 2 0 0 0 0 0 0\n")
	if rx != 100 || tx != 250 {
		t.Fatalf("unexpected network counters: %d %d", rx, tx)
	}
}
