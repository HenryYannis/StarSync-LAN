//go:build windows && amd64

package main

import "unsafe"

type jobObjectBasicTailPad [0]byte

// Compile-time check against sizeof(JOBOBJECT_EXTENDED_LIMIT_INFORMATION) on x64.
var _ [144]byte = [unsafe.Sizeof(jobObjectExtendedLimitInformation{})]byte{}
