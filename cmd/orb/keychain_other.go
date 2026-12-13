//go:build !darwin || !cgo

package main

func systemStore() credentials { return nil }
