//go:build !darwin && !linux && !windows

package demo

// machineMemory is how much memory the machine has: not said here.
func machineMemory() uint64 { return 0 }
