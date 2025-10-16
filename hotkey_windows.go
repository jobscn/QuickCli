package main

import (
	"context"
	"fmt"
	goruntime "runtime"

	"github.com/lxn/win"
)

const hotkeyID = 0x42

func registerHotkey(ctx context.Context, callback func()) error {
	if ctx == nil {
		return fmt.Errorf("nil context")
	}

	go func() {
		goruntime.LockOSThread()
		defer goruntime.UnlockOSThread()

		threadID := win.GetCurrentThreadId()

		unregister := func() {
			win.UnregisterHotKey(0, hotkeyID)
		}

		if !win.RegisterHotKey(0, hotkeyID, win.MOD_CONTROL|win.MOD_SHIFT, win.VK_SPACE) {
			fmt.Println("failed to register global hotkey (Ctrl+Shift+Space)")
			return
		}
		defer unregister()

		go func(id uint32) {
			<-ctx.Done()
			win.PostThreadMessage(id, win.WM_QUIT, 0, 0)
		}(threadID)

		var msg win.MSG
		for {
			ret := win.GetMessage(&msg, 0, 0, 0)
			if ret == 0 || ret == -1 {
				break
			}

			if msg.Message == win.WM_HOTKEY && msg.WParam == uintptr(hotkeyID) {
				callback()
			}
		}
	}()

	return nil
}
