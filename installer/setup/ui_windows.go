package main

import (
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

//go:embed setup.ps1
var dialogScript string

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	test := len(os.Args) == 3 && os.Args[1] == "--verify-ui"
	words := utf16.Encode([]rune(dialogScript))
	encoded := make([]byte, 2*len(words))
	for i, word := range words {
		binary.LittleEndian.PutUint16(encoded[2*i:], word)
	}
	command := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"),
		"-NoProfile", "-STA", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(encoded))
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	for _, value := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(value), "MUTESYNC_CHECK_GUI=") {
			command.Env = append(command.Env, value)
		}
	}
	if test {
		command.Env = append(command.Env, "MUTESYNC_CHECK_GUI=1")
	}
	raw, err := command.Output()
	if test {
		if err != nil {
			os.Exit(1)
		}
		if err := os.WriteFile(os.Args[2], raw, 0600); err != nil {
			os.Exit(1)
		}
		return
	}
	if err != nil {
		message(fmt.Sprintf("Could not open setup / Не удалось открыть установщик\n%v", err), true)
		return
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 3 {
		return
	}
	if err := apply(fields[0], strings.EqualFold(fields[1], "true"), strings.EqualFold(fields[2], "true")); err != nil {
		message(err.Error(), true)
		return
	}
	message("Done / Готово", false)
}

func message(text string, failure bool) {
	fn := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	body, _ := syscall.UTF16PtrFromString(text)
	title, _ := syscall.UTF16PtrFromString("MuteSync " + version)
	flags := uintptr(0x40)
	if failure {
		flags = 0x10
	}
	fn.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), flags)
}
