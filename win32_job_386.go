//go:build windows && 386

package main

import "unsafe"

// On 32-bit x86, Go aligns int64/uint64 to 4 bytes whereas Windows MSVC aligns
// LARGE_INTEGER/ULONGLONG to 8 bytes, so JOBOBJECT_BASIC_LIMIT_INFORMATION is
// 48 bytes in Win32 (44 bytes of fields + 4 bytes tail padding) instead of 44.
type jobObjectBasicTailPad [4]byte

// Compile-time check against sizeof(JOBOBJECT_EXTENDED_LIMIT_INFORMATION) on x86.
var _ [112]byte = [unsafe.Sizeof(jobObjectExtendedLimitInformation{})]byte{}
