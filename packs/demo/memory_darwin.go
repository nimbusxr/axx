package demo

import "golang.org/x/sys/unix"

// machineMemory is how much memory the machine has, in bytes: 0 when it
// does not say.
func machineMemory() uint64 {
	n, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0
	}
	return n
}
