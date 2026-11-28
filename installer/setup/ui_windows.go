package main

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"syscall"
	"unsafe"
)

const (
	wsOverlapped = 0x00000000
	wsCaption    = 0x00C00000
	wsSysMenu    = 0x00080000
	wsMinimize   = 0x00020000
	wsChild      = 0x40000000
	wsVisible    = 0x10000000
	bsAutoCheck  = 0x00000003
	bsPushButton = 0x00000000
	bstChecked   = 1
	wmDestroy    = 0x0002
	wmCommand    = 0x0111
	wmClose      = 0x0010
	bmGetCheck   = 0x00F0
	bnClicked    = 0
	idAllowVC    = 1001
	idAllowHost  = 1002
	idInstall    = 1010
	idUpdate     = 1011
	idRepair     = 1012
	idUninstall  = 1013
	mbIconError  = 0x00000010
	mbIconInfo   = 0x00000040
	swShow       = 5
	wsTab        = 0x00010000
)

var (
	user32              = syscall.NewLazyDLL("user32.dll")
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	procRegisterClassW  = user32.NewProc("RegisterClassW")
	procCreateWindowW   = user32.NewProc("CreateWindowExW")
	procDefWindowProcW  = user32.NewProc("DefWindowProcW")
	procShowWindow      = user32.NewProc("ShowWindow")
	procUpdateWindow    = user32.NewProc("UpdateWindow")
	procGetMessageW     = user32.NewProc("GetMessageW")
	procTranslateMsg    = user32.NewProc("TranslateMessage")
	procDispatchMsgW    = user32.NewProc("DispatchMessageW")
	procDestroyWindow   = user32.NewProc("DestroyWindow")
	procPostQuit        = user32.NewProc("PostQuitMessage")
	procSendMessageW    = user32.NewProc("SendMessageW")
	procMessageBoxW     = user32.NewProc("MessageBoxW")
	procIsWindowVisible = user32.NewProc("IsWindowVisible")
	procIsWindowEnabled = user32.NewProc("IsWindowEnabled")
	procIsWindow        = user32.NewProc("IsWindow")
	procEnableWindow    = user32.NewProc("EnableWindow")
	procGetModule       = kernel32.NewProc("GetModuleHandleW")
	windowCallback      = syscall.NewCallback(windowProc)
	windowState         *uiState
)

type point struct{ X, Y int32 }
type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}
type wndClass struct {
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
}
type uiState struct {
	window        uintptr
	vencordBox    uintptr
	serverBox     uintptr
	installButton uintptr
	actionButtons map[int]uintptr
	action        string
	allowVencord  bool
	allowServer   bool
	debug         bool
}

func showSetup(debug bool) (string, bool, bool, error) {
	className, err := syscall.UTF16PtrFromString("MuteSyncAlphaSetupWindow")
	if err != nil {
		return "", false, false, err
	}
	instance, _, _ := procGetModule.Call(0)
	windowState = &uiState{debug: debug, actionButtons: make(map[int]uintptr)}
	class := wndClass{WndProc: windowCallback, Instance: instance, ClassName: className}
	if r, _, callErr := procRegisterClassW.Call(uintptr(unsafe.Pointer(&class))); r == 0 && callErr != syscall.Errno(1410) {
		return "", false, false, fmt.Errorf("RegisterClassW failed: %w", callErr)
	}
	windowTitle, _ := syscall.UTF16PtrFromString("MuteSync Setup · " + version)
	windowState.window, _, _ = procCreateWindowW.Call(
		0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(windowTitle)),
		wsOverlapped|wsCaption|wsSysMenu|wsMinimize,
		0x80000000, 0x80000000, 660, 390, 0, 0, instance, 0,
	)
	if windowState.window == 0 {
		return "", false, false, errors.New("CreateWindowExW failed; Windows could not create the installer window")
	}
	if createControl(windowState.window, "STATIC", "Discord Mute Sync · v0.1.0-alpha.5", 18, 16, 610, 32, 0, 0, instance) == 0 {
		procDestroyWindow.Call(windowState.window)
		return "", false, false, errors.New("could not create the installer title control")
	}
	if createControl(windowState.window, "STATIC",
		"Close Discord completely from the system tray before setup.\r\nПеред установкой полностью закройте Discord через системный трей.\r\n\r\nInstall or update the Mute Sync Vencord plugin. Repair restores its previous backup.\r\nУстановка или обновление плагина Mute Sync. Repair восстанавливает резервную копию.\r\n\r\nAfter setup, Discord and the group dashboard will open for sign-in and invitation.\r\nПосле установки откроются Discord и панель группы для входа и приглашения.",
		20, 58, 610, 128, 0, 0, instance) == 0 {
		procDestroyWindow.Call(windowState.window)
		return "", false, false, errors.New("could not create the installer instructions")
	}
	windowState.vencordBox = createControl(windowState.window, "BUTTON",
		"Allow bundled official Vencord installation / Разрешить установку Vencord", 20, 202, 610, 28, wsTab|bsAutoCheck, idAllowVC, instance)
	windowState.serverBox = createControl(windowState.window, "BUTTON",
		"Allow https://az-mutesync.duckdns.org (friends) / Разрешить сервер", 20, 236, 610, 28, wsTab|bsAutoCheck, idAllowHost, instance)
	if windowState.vencordBox == 0 || windowState.serverBox == 0 {
		procDestroyWindow.Call(windowState.window)
		return "", false, false, errors.New("could not create the consent controls")
	}
	buttons := []struct {
		id   int
		text string
	}{
		{idInstall, "Install"}, {idUpdate, "Update"}, {idRepair, "Repair"}, {idUninstall, "Uninstall"},
	}
	for i, button := range buttons {
		hwnd := createControl(windowState.window, "BUTTON", button.text, uintptr(20+i*156), 300, 145, 38, wsTab|bsPushButton, button.id, instance)
		if hwnd == 0 {
			procDestroyWindow.Call(windowState.window)
			return "", false, false, fmt.Errorf("could not create the %s button", button.text)
		}
		windowState.actionButtons[button.id] = hwnd
		if button.id == idInstall {
			windowState.installButton = hwnd
		}
		if button.id == idInstall || button.id == idUpdate || button.id == idRepair {
			procEnableWindow.Call(hwnd, 0)
		}
	}
	procShowWindow.Call(windowState.window, swShow)
	procUpdateWindow.Call(windowState.window)
	var message msg
	for {
		result, _, callErr := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) == -1 {
			return "", false, false, fmt.Errorf("GetMessageW failed: %w", callErr)
		}
		if result == 0 {
			break
		}
		procTranslateMsg.Call(uintptr(unsafe.Pointer(&message)))
		procDispatchMsgW.Call(uintptr(unsafe.Pointer(&message)))
	}
	return windowState.action, windowState.allowVencord, windowState.allowServer, nil
}

func verifySetupUI() (string, error) {
	className, _ := syscall.UTF16PtrFromString("MuteSyncAlphaSetupVerify")
	instance, _, _ := procGetModule.Call(0)
	state := &uiState{}
	windowState = state
	class := wndClass{WndProc: windowCallback, Instance: instance, ClassName: className}
	if r, _, callErr := procRegisterClassW.Call(uintptr(unsafe.Pointer(&class))); r == 0 && callErr != syscall.Errno(1410) {
		return "", fmt.Errorf("RegisterClassW failed: %w", callErr)
	}
	title, _ := syscall.UTF16PtrFromString("MuteSync UI verification")
	hwnd, _, _ := procCreateWindowW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)), wsOverlapped|wsCaption|wsSysMenu, 0, 0, 640, 360, 0, 0, instance, 0)
	if hwnd == 0 {
		return "", errors.New("CreateWindowExW failed while verifying native controls")
	}
	ids := []string{"Install", "Update", "Repair", "Uninstall"}
	for i, id := range []int{idInstall, idUpdate, idRepair, idUninstall} {
		control := createControl(hwnd, "BUTTON", ids[i], uintptr(20+i*150), 250, 140, 36, wsTab|bsPushButton, id, instance)
		if control == 0 {
			procDestroyWindow.Call(hwnd)
			return "", fmt.Errorf("could not create %s button", ids[i])
		}
		if id == idInstall {
			state.installButton = control
			procEnableWindow.Call(control, 0)
		}
	}
	state.vencordBox = createControl(hwnd, "BUTTON", "Allow Vencord", 20, 200, 500, 28, wsTab|bsAutoCheck, idAllowVC, instance)
	state.serverBox = createControl(hwnd, "BUTTON", "Allow server", 20, 230, 500, 28, wsTab|bsAutoCheck, idAllowHost, instance)
	if state.vencordBox == 0 || state.serverBox == 0 {
		procDestroyWindow.Call(hwnd)
		return "", errors.New("could not create confirmation controls")
	}
	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	if visible == 0 {
		procDestroyWindow.Call(hwnd)
		return "", errors.New("Windows created the controls but did not show the setup window")
	}
	if enabled, _, _ := procIsWindowEnabled.Call(state.installButton); enabled != 0 {
		procDestroyWindow.Call(hwnd)
		return "", errors.New("Install must stay disabled before the confirmations are checked")
	}
	procDestroyWindow.Call(hwnd)
	return strings.Join(ids, ","), nil
}

func createControl(parent uintptr, kind, text string, x, y, width, height, style uintptr, id int, instance uintptr) uintptr {
	kindPtr, _ := syscall.UTF16PtrFromString(kind)
	textPtr, _ := syscall.UTF16PtrFromString(text)
	hwnd, _, _ := procCreateWindowW.Call(
		0, uintptr(unsafe.Pointer(kindPtr)), uintptr(unsafe.Pointer(textPtr)),
		wsChild|wsVisible|style,
		uintptr(x), uintptr(y), uintptr(width), uintptr(height), parent, uintptr(id), instance, 0,
	)
	return hwnd
}

func isChecked(hwnd uintptr) bool {
	if hwnd == 0 || !isWindow(hwnd) {
		return false
	}
	value, _, _ := procSendMessageW.Call(hwnd, bmGetCheck, 0, 0)
	return value == bstChecked
}

func windowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch uint32(message) {
	case wmCommand:
		id := int(wParam & 0xffff)
		notification := int((wParam >> 16) & 0xffff)
		source := lParam
		if notification == bnClicked && source != 0 && isWindow(source) {
			if id == idAllowVC && source == windowState.vencordBox {
				windowState.allowVencord = isChecked(source)
				updateInstallButtons()
				log.Printf("Vencord confirmation changed: checked=%t", windowState.allowVencord)
				return 0
			}
			if id == idAllowHost && source == windowState.serverBox {
				windowState.allowServer = isChecked(source)
				updateInstallButtons()
				log.Printf("Server confirmation changed: checked=%t", windowState.allowServer)
				return 0
			}
			if action, ok := map[int]string{
				idInstall: "install", idUpdate: "update", idRepair: "repair", idUninstall: "uninstall",
			}[id]; ok && source == windowState.actionButtons[id] {
				windowState.allowVencord = isChecked(windowState.vencordBox)
				windowState.allowServer = isChecked(windowState.serverBox)
				if action != "uninstall" && (!windowState.allowVencord || !windowState.allowServer) {
					log.Printf("Blocked %s: Vencord confirmation=%t, server confirmation=%t", action, windowState.allowVencord, windowState.allowServer)
					updateInstallButtons()
					return 0
				}
				windowState.action = action
				log.Printf("Accepted action=%s from HWND=%#x; Vencord confirmation=%t; server confirmation=%t", action, source, windowState.allowVencord, windowState.allowServer)
				procDestroyWindow.Call(hwnd)
				return 0
			}
		}
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuit.Call(0)
		return 0
	}
	result, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return result
}

func isWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	value, _, _ := procIsWindow.Call(hwnd)
	return value != 0
}

func updateInstallButtons() {
	if windowState == nil {
		return
	}
	enabled := windowState.allowVencord && windowState.allowServer
	for _, id := range []int{idInstall, idUpdate, idRepair} {
		hwnd := windowState.actionButtons[id]
		if hwnd != 0 && isWindow(hwnd) {
			procEnableWindow.Call(hwnd, boolParam(enabled))
		}
	}
}

func boolParam(value bool) uintptr {
	if value {
		return 1
	}
	return 0
}

func showMessage(text string, failure bool) {
	body, _ := syscall.UTF16PtrFromString(text)
	title, _ := syscall.UTF16PtrFromString("MuteSync · " + version)
	flags := uintptr(mbIconInfo)
	if failure {
		flags = mbIconError
	}
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), flags)
}
