//go:build unix

package main

import "syscall"

// Apply this once at startup so SQLite and its sidecars inherit the same policy.
func protectNewStateFiles() {
	previous := syscall.Umask(0o777)
	syscall.Umask(previous | 0o077)
}
