//go:build !windows

package main

func detectExplorerDirectory() (string, error) {
	return "", errNotExplorer
}
