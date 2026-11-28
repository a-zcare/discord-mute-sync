package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	debugpkg "runtime/debug"
	"unicode/utf8"
)

//go:embed payload.zip
var payload []byte

const version = "v0.1.0-alpha.5"

var debugMode bool

func main() {
	if err := run(); err != nil {
		log.Printf("FATAL: %v", err)
		showMessage(fmt.Sprintf("MuteSync setup failed / Ошибка установки MuteSync:\n\n%s\n\nLog / Журнал: %s", err, installerLogPath()), true)
	}
}

func run() (result error) {
	file, err := openInstallerLog()
	if err != nil {
		showMessage("Could not create the installer log in %TEMP% / Не удалось создать журнал установщика в %TEMP%:\n\n"+err.Error(), true)
		return err
	}
	defer func() {
		if value := recover(); value != nil {
			result = fmt.Errorf("unexpected installer failure: %v", value)
			log.Printf("PANIC: %v\n%s", value, debugpkg.Stack())
		}
		if result != nil {
			log.Printf("RESULT: failed: %v", result)
		} else {
			log.Printf("RESULT: finished")
		}
		_ = file.Sync()
		_ = file.Close()
	}()
	args := os.Args[1:]
	for _, arg := range args {
		if arg == "--debug" {
			debugMode = true
		}
	}
	log.Printf("MuteSync setup %s started / запуск установщика; GOOS=%s GOARCH=%s debug=%t", version, runtime.GOOS, runtime.GOARCH, debugMode)
	log.Printf("Temporary directory: %s", os.TempDir())
	log.Printf("Embedded payload size: %d bytes", len(payload))
	if debugMode {
		if err := diagnosePayload(); err != nil {
			return err
		}
		log.Printf("Debug diagnostics: embedded package files verified; no PowerShell, .NET, Go, Node, Python or VC++ runtime is used by this setup UI")
	}
	if len(args) > 0 && args[0] == "--version" {
		showMessage(version, false)
		return nil
	}
	for i, arg := range args {
		if arg == "--verify-ui" {
			if i+1 >= len(args) {
				return errors.New("--verify-ui requires a result file path")
			}
			controls, err := verifySetupUI()
			if err != nil {
				return err
			}
			return os.WriteFile(args[i+1], []byte(controls), 0600)
		}
	}
	if debugMode {
		log.Printf("Native Windows GUI startup requested")
	}
	action, allowVencord, allowServer, err := showSetup(debugMode)
	if err != nil {
		return fmt.Errorf("installer GUI could not start: %w", err)
	}
	if action == "" {
		log.Printf("User closed setup without choosing an action")
		return nil
	}
	log.Printf("User selected action=%s; confirmed bundled Vencord=%t; confirmed server=%t", action, allowVencord, allowServer)
	if err := apply(action, allowVencord, allowServer); err != nil {
		return err
	}
	showMessage("Done / Готово\n\nDiscord and the Mute Sync dashboard will open.\nОткроются Discord и панель Mute Sync.", false)
	return nil
}

func openInstallerLog() (*os.File, error) {
	path := installerLogPath()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if info, statErr := file.Stat(); statErr != nil {
		_ = file.Close()
		return nil, statErr
	} else if info.Size() == 0 {
		if _, writeErr := file.Write([]byte{0xef, 0xbb, 0xbf}); writeErr != nil {
			_ = file.Close()
			return nil, writeErr
		}
	} else {
		var prefix [3]byte
		_, _ = file.ReadAt(prefix[:], 0)
		if prefix != [3]byte{0xef, 0xbb, 0xbf} {
			if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
				_ = file.Close()
				return nil, seekErr
			}
			previous, readErr := io.ReadAll(file)
			if readErr != nil {
				_ = file.Close()
				return nil, readErr
			}
			if !utf8.Valid(previous) {
				_ = file.Close()
				return nil, errors.New("existing installer log is not valid UTF-8; preserving it unchanged")
			}
			if truncateErr := file.Truncate(0); truncateErr != nil {
				_ = file.Close()
				return nil, truncateErr
			}
			if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
				_ = file.Close()
				return nil, seekErr
			}
			if _, writeErr := file.Write(append([]byte{0xef, 0xbb, 0xbf}, previous...)); writeErr != nil {
				_ = file.Close()
				return nil, writeErr
			}
		}
	}
	if _, err := file.Seek(0, io.SeekEnd); err != nil {
		_ = file.Close()
		return nil, err
	}
	log.SetOutput(file)
	log.SetFlags(log.Ldate | log.Ltime | log.LUTC | log.Lmicroseconds)
	log.Printf("--- installer invocation ---")
	return file, nil
}

func installerLogPath() string { return filepath.Join(os.TempDir(), "MuteSync-Installer.log") }

func diagnosePayload() error {
	if len(payload) == 0 {
		return errors.New("embedded payload is empty; this executable was packaged incorrectly")
	}
	if err := verifyPayloadContents(); err != nil {
		return fmt.Errorf("embedded payload is unreadable: %w", err)
	}
	log.Printf("Embedded package, required renderer files, and upstream Vencord CLI SHA256 passed validation")
	return nil
}

func debugLogf(format string, values ...any) {
	if debugMode {
		log.Printf("DEBUG: "+format, values...)
	}
}
