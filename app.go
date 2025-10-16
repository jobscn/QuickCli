package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	runtime2 "github.com/wailsapp/wails/v2/pkg/runtime"
)

// CommandResult captures stdout/stderr + metadata for executed commands.
type CommandResult struct {
	Output      string `json:"output"`
	ErrorOutput string `json:"errorOutput"`
	ExitCode    int    `json:"exitCode"`
	WorkingDir  string `json:"workingDir"`
	DurationMS  int64  `json:"durationMs"`
}

// App struct
type App struct {
	ctx          context.Context
	currentDir   string
	dirMu        sync.RWMutex
	windowActive bool
	windowMu     sync.Mutex
}

// NewApp creates a new App application struct
func NewApp() *App {
	dir, err := os.Getwd()
	if err != nil {
		dir, _ = os.UserHomeDir()
	}

	return &App{
		currentDir: dir,
	}
}

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	if err := registerHotkey(ctx, a.toggleLauncher); err != nil {
		fmt.Printf("global hotkey registration failed: %v\n", err)
	}
}

// toggleLauncher is invoked whenever the global hotkey fires.
func (a *App) toggleLauncher() {
	if a.ctx == nil {
		return
	}

	dir, err := detectExplorerDirectory()
	if err == nil && dir != "" {
		a.setCurrentDir(dir)
	}

	runtime2.RunOnMain(a.ctx, func() {
		a.windowMu.Lock()
		defer a.windowMu.Unlock()

		if a.windowActive {
			_ = runtime2.WindowHide(a.ctx)
			a.windowActive = false
			runtime2.EventsEmit(a.ctx, "launcher:hidden", nil)
			return
		}

		runtime2.WindowSetAlwaysOnTop(a.ctx, true)
		runtime2.WindowSetSize(a.ctx, 640, 140)
		runtime2.WindowCenter(a.ctx)
        runtime2.WindowShow(a.ctx)
		runtime2.WindowFocus(a.ctx)
		a.windowActive = true
		state := map[string]interface{}{
			"workingDir": a.currentDirSafe(),
		}
		runtime2.EventsEmit(a.ctx, "launcher:shown", state)
	})
}

// Hide hides the launcher window when the UI requests it.
func (a *App) Hide() {
	if a.ctx == nil {
		return
	}

	runtime2.RunOnMain(a.ctx, func() {
		a.windowMu.Lock()
		defer a.windowMu.Unlock()
		_ = runtime2.WindowHide(a.ctx)
		a.windowActive = false
		runtime2.WindowSetAlwaysOnTop(a.ctx, false)
	})
}

// CurrentWorkingDir returns the launcher's working directory.
func (a *App) CurrentWorkingDir() string {
	return a.currentDirSafe()
}

// RunCommand executes a shell command using the launcher's working directory.
func (a *App) RunCommand(command string) (*CommandResult, error) {
	cmdline := strings.TrimSpace(command)
	if cmdline == "" {
		return nil, errors.New("empty command")
	}

	shell, args := buildShellCommand(cmdline)

	cmd := exec.Command(shell, args...)
	cmd.Dir = a.currentDirSafe()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	err := cmd.Run()
	duration := time.Since(start)

	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	// When the command completed successfully, we keep the current working directory.
	// Future enhancement: parse `cd` operations and update currentDir.

	go func() {
		if a.ctx == nil {
			return
		}
		runtime2.RunOnMain(a.ctx, func() {
			runtime2.WindowSetAlwaysOnTop(a.ctx, false)
			runtime2.WindowSetSize(a.ctx, 900, 600)
		})
	}()

	return &CommandResult{
		Output:      stdout.String(),
		ErrorOutput: stderr.String(),
		ExitCode:    exitCode,
		WorkingDir:  a.currentDirSafe(),
		DurationMS:  duration.Milliseconds(),
	}, err
}

func (a *App) setCurrentDir(dir string) {
	a.dirMu.Lock()
	defer a.dirMu.Unlock()
	a.currentDir = dir
}

func (a *App) currentDirSafe() string {
	a.dirMu.RLock()
	defer a.dirMu.RUnlock()
	return a.currentDir
}

func buildShellCommand(cmdline string) (string, []string) {
	if runtime.GOOS == "windows" {
		return "cmd.exe", []string{"/C", cmdline}
	}

	return "/bin/bash", []string{"-lc", cmdline}
}
