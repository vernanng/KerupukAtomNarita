//go:build !unix

package main

// Non-Unix hosts use filesystem access controls instead of a POSIX umask.
func protectNewStateFiles() {}
