package demo

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// machineMemory is how much memory the machine has, in bytes, or the
// container axx runs in where it has less: 0 when neither says.
func machineMemory() uint64 {
	var total uint64
	if f, err := os.Open("/proc/meminfo"); err == nil {
		defer f.Close()
		lines := bufio.NewScanner(f)
		for lines.Scan() {
			if kb, ok := strings.CutPrefix(lines.Text(), "MemTotal:"); ok {
				if n, err := strconv.ParseUint(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(kb), "kB")), 10, 64); err == nil {
					total = n * 1024
				}
				break
			}
		}
	}
	// A container's limit (cgroup v2), where it has one: "max" when not.
	if b, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if n, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64); err == nil && (total == 0 || n < total) {
			total = n
		}
	}
	return total
}
