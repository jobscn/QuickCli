package main

import (
	"errors"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func detectExplorerDirectory() (string, error) {
	hwnd := win.GetForegroundWindow()
	if hwnd == 0 {
		return "", errors.New("unable to resolve foreground window")
	}

	className := make([]uint16, 256)
	length := win.GetClassName(hwnd, &className[0], int32(len(className)))
	if length == 0 {
		return "", errors.New("class name lookup failed")
	}

	class := windows.UTF16ToString(className[:length])
	if class != "CabinetWClass" && class != "ExploreWClass" {
		return "", errNotExplorer
	}

	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil && err != ole.S_OK && err != ole.S_FALSE {
		return "", err
	}
	defer ole.CoUninitialize()

	var (
		shellObject *ole.IUnknown
		err         error
	)
	shellObject, err = oleutil.CreateObject("Shell.Application")
	if err != nil {
		return "", err
	}
	defer shellObject.Release()

	shellDispatch, err := shellObject.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return "", err
	}
	defer shellDispatch.Release()

	windowsDispatchRaw, err := oleutil.GetProperty(shellDispatch, "Windows")
	if err != nil {
		return "", err
	}
	defer windowsDispatchRaw.Clear()

	windowsDispatch := windowsDispatchRaw.ToIDispatch()
	countRaw, err := oleutil.GetProperty(windowsDispatch, "Count")
	if err != nil {
		return "", err
	}
	count := int(countRaw.Val)
	countRaw.Clear()

	for i := 0; i < count; i++ {
		itemRaw, err := oleutil.CallMethod(windowsDispatch, "Item", i)
		if err != nil {
			continue
		}
		item := itemRaw.ToIDispatch()
		if item == nil {
			itemRaw.Clear()
			continue
		}

		windowHwndRaw, err := oleutil.GetProperty(item, "HWND")
		if err != nil {
			item.Release()
			itemRaw.Clear()
			continue
		}

		if uintptr(windowHwndRaw.Val) != uintptr(hwnd) {
			windowHwndRaw.Clear()
			item.Release()
			itemRaw.Clear()
			continue
		}

		locationRaw, err := oleutil.GetProperty(item, "LocationURL")
		if err != nil {
			windowHwndRaw.Clear()
			item.Release()
			itemRaw.Clear()
			continue
		}

		location := locationRaw.ToString()
		windowHwndRaw.Clear()
		locationRaw.Clear()
		item.Release()
		itemRaw.Clear()

		cleaned := strings.TrimPrefix(location, "file:///")
		if cleaned == location {
			return "", errors.New("unsupported explorer location")
		}

		decoded, err := url.PathUnescape(cleaned)
		if err != nil {
			return "", err
		}

		path := filepath.FromSlash(decoded)
		return path, nil
	}

	return "", errors.New("no matching explorer window")
}
