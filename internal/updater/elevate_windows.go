//go:build windows

package updater

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	swHide                = 0
	errorCancelled        = windows.Errno(1223) // ERROR_CANCELLED: el usuario rechazó el UAC
	helperTimeout         = 2 * time.Minute
)

// shellExecuteInfo replica SHELLEXECUTEINFOW (layout amd64; Go aplica el mismo relleno que C).
type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     windows.Handle
}

var procShellExecuteExW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// runElevatedHelper ejecuta helperExe (el exe nuevo) con el verbo "runas" y sin ventana, como
// "--apply-update <dst> <resultFile>", y espera a que termine.
func runElevatedHelper(helperExe, dst, resultFile string) error {
	os.Remove(resultFile)
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(helperExe)
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString(windows.EscapeArg("--apply-update") + " " + windows.EscapeArg(dst) + " " + windows.EscapeArg(resultFile))
	if err != nil {
		return err
	}
	info := shellExecuteInfo{
		fMask:        seeMaskNoCloseProcess | seeMaskNoAsync,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: args,
		nShow:        swHide,
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		if errors.Is(callErr, errorCancelled) {
			return errors.New("Se canceló el permiso de administrador; la app no se actualizó.")
		}
		return errors.New("no se pudo pedir permiso de administrador: " + callErr.Error())
	}
	if info.hProcess == 0 {
		return errors.New("Windows no devolvió el proceso de actualización")
	}
	defer windows.CloseHandle(info.hProcess)
	ev, err := windows.WaitForSingleObject(info.hProcess, uint32(helperTimeout/time.Millisecond))
	if err != nil {
		return err
	}
	if ev != windows.WAIT_OBJECT_0 {
		return errors.New("la actualización con permisos de administrador tardó demasiado y se canceló la espera")
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.hProcess, &code); err != nil {
		return err
	}
	if code != 0 {
		msg := "código de salida " + strconv.FormatUint(uint64(code), 10)
		if b, err := os.ReadFile(resultFile); err == nil && strings.TrimSpace(string(b)) != "" {
			msg = strings.TrimSpace(string(b))
		}
		return errors.New("no se pudo reemplazar la app con permisos de administrador: " + msg)
	}
	return nil
}
