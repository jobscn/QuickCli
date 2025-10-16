//go:build !windows

package main

import "context"

func registerHotkey(_ context.Context, _ func()) error {
	return nil
}
