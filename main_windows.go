package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
)

func winStr(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func windowsSystemDir() (string, error) {
	var buf [32768]uint16
	n, _, e := kernel32.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		return "", fmt.Errorf("GetSystemDirectoryW: %v", e)
	}
	return syscall.UTF16ToString(buf[:n]), nil
}

func powershell(parent context.Context, limit time.Duration, script string) (string, error) {
	script = `
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
$ProgressPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Stop'
try {
` + script + `
} catch {
  [Console]::Error.WriteLine('ATT_ERROR: ' + ($_.Exception.Message -replace '[\r\n]+', ' '))
  exit 1
}
`
	dir, err := windowsSystemDir()
	if err != nil {
		return "", err
	}
	v := utf16.Encode([]rune(script))
	b := make([]byte, len(v)*2)
	for i, x := range v {
		binary.LittleEndian.PutUint16(b[i*2:], x)
	}
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	c := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-OutputFormat", "Text", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	// Use a neutral working directory and only inbox modules in the
	// elevated process, including inside the opted-in logon task.
	psHome := filepath.Join(dir, "WindowsPowerShell", "v1.0")
	c.Dir = dir
	c.Env = os.Environ()
	c.Env = append(c.Env, "PATH="+dir, "PSModulePath="+filepath.Join(psHome, "Modules"), "PSModuleAnalysisCachePath=NUL")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	// A child inheriting an output handle must not block cancellation.
	c.WaitDelay = 750 * time.Millisecond
	var stderr bytes.Buffer
	c.Stderr = &stderr
	o, err := c.Output()
	out := strings.TrimSpace(strings.TrimPrefix(string(o), "\ufeff"))
	if ctx.Err() == context.Canceled {
		return "", ctx.Err()
	}
	if ctx.Err() == context.DeadlineExceeded {
		return "", errors.New("Windows did not respond in time")
	}
	if err != nil {
		return "", psDiagnostic(stderr.String(), err)
	}
	return out, nil
}

// HIDClass publishes top-level collection usages as hardware IDs. Match only
// the documented digitizer/touchscreen usage and fail closed on ambiguity.
const touchscreen = `$ErrorActionPreference='Stop';
$hid=@(Get-PnpDevice -Class HIDClass -PresentOnly);
$d=@($hid | Where-Object {
  $p=Get-PnpDeviceProperty -InstanceId $_.InstanceId -KeyName 'DEVPKEY_Device_HardwareIds' -ErrorAction SilentlyContinue
  $p.Data -contains 'HID_DEVICE_UP:000D_U:0004'
});
if($d.Count -ne 1){throw "Expected one HID touchscreen (usage 000D:0004); found $($d.Count) among $($hid.Count) present HID devices."}
$id=$d[0].InstanceId;
function State { (Get-PnpDeviceProperty -InstanceId $id -KeyName 'DEVPKEY_Device_ProblemCode').Data }
function WaitState($want) {
  for($i=0;$i -lt 20;$i++) { if((State) -eq $want){return}; Start-Sleep -Milliseconds 100 }
  throw 'Touchscreen change was not confirmed.'
}
$code=State;
if($null -eq $code){throw "Windows did not report a problem code for the touchscreen."};
if($code -notin @(0,22)){throw "Unexpected touchscreen problem code: $code."}
`

func touch(restore bool) (touchState, error) {
	return touchAction(restore, false)
}

func touchAction(restore, readOnly bool) (touchState, error) {
	return runTouch(context.Background(), 25*time.Second, restore, readOnly)
}

func runTouch(ctx context.Context, limit time.Duration, restore, readOnly bool) (touchState, error) {
	s := touchscreen
	if readOnly {
		s += `if($code -eq 22){'OFF'}else{'ON'}`
	} else if restore {
		s += `if($code -eq 22){Enable-PnpDevice -InstanceId $id -Confirm:$false; WaitState 0}; 'ON'`
	} else {
		s += `
if($code -eq 22){Enable-PnpDevice -InstanceId $id -Confirm:$false; WaitState 0; 'ON'}else{
  try {
    Disable-PnpDevice -InstanceId $id -Confirm:$false; WaitState 22; 'OFF'
  }catch{
    try { if((State) -eq 22){Enable-PnpDevice -InstanceId $id -Confirm:$false; WaitState 0} }catch{}
    throw 'Disabling could not be verified; attempted to restore the touchscreen.'
  }
}`
	}
	out, err := powershell(ctx, limit, s)
	if err != nil {
		return touchUnknown, err
	}
	return parseTouchState(out)
}

// A highest-privilege task must not point into Downloads or another folder
// whose executable an unelevated process can replace. Each opt-in makes a
// new protected copy. Never overwrite or execute a pre-existing copy here.
func protectedCopy() (string, error) {
	guid := syscall.GUID{Data1: 0x905e63b6, Data2: 0xc1bf, Data3: 0x494e, Data4: [8]byte{0xb2, 0x9c, 0x65, 0xb7, 0x32, 0xd3, 0xd2, 0x1a}}
	var folder *uint16
	h, _, _ := shell32.NewProc("SHGetKnownFolderPath").Call(uintptr(unsafe.Pointer(&guid)), 0, 0, uintptr(unsafe.Pointer(&folder)))
	if int32(h) < 0 || folder == nil {
		return "", fmt.Errorf("locating Program Files: 0x%08x", uint32(h))
	}
	defer ole32.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(folder)))
	n := 0
	for n < 32768 && *(*uint16)(unsafe.Add(unsafe.Pointer(folder), 2*n)) != 0 {
		n++
	}
	if n == 32768 {
		return "", errors.New("invalid Program Files path")
	}
	root := syscall.UTF16ToString(unsafe.Slice(folder, n))
	if !filepath.IsAbs(root) || strings.HasPrefix(root, "\\") {
		return "", errors.New("Program Files is not local")
	}

	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", err
	}
	dir := filepath.Join(root, appName+"-"+hex.EncodeToString(suffix[:]))
	var sd uintptr
	// Administrators and SYSTEM own/write; Users may read and execute only.
	sddl := winStr("O:BAG:BAD:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;0x1200a9;;;BU)")
	r, _, e := advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW").Call(uintptr(unsafe.Pointer(sddl)), 1, uintptr(unsafe.Pointer(&sd)), 0)
	runtime.KeepAlive(sddl)
	if r == 0 {
		return "", fmt.Errorf("creating protected permissions: %w", e)
	}
	defer kernel32.NewProc("LocalFree").Call(sd)
	sa := syscall.SecurityAttributes{Length: uint32(unsafe.Sizeof(syscall.SecurityAttributes{})), SecurityDescriptor: sd}
	d := winStr(dir)
	r, _, e = kernel32.NewProc("CreateDirectoryW").Call(uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&sa)))
	runtime.KeepAlive(d)
	runtime.KeepAlive(sa)
	if r == 0 {
		return "", fmt.Errorf("creating private Program Files folder: %w", e)
	}

	dest := filepath.Join(dir, "AllyTouchToggle.exe")
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(dest)
			_ = os.Remove(dir)
		}
	}()
	src, err := os.Executable()
	if err != nil {
		return "", err
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, cpErr := io.Copy(out, in)
	closeErr := out.Close()
	if err := errors.Join(cpErr, closeErr); err != nil {
		return "", err
	}
	ok = true
	return dest, nil
}

const task = `$ErrorActionPreference='Stop';
$identity=[Security.Principal.WindowsIdentity]::GetCurrent();
$user=$identity.User.Value;
$name='AllyTouchToggle-'+$user;
`

func startup(ctx context.Context, mode string) (bool, error) {
	s := task
	target := ""
	switch mode {
	case "on":
		var err error
		target, err = protectedCopy()
		if err != nil {
			return false, err
		}
		q := strings.ReplaceAll(target, "'", "''")
		s += `$a=New-ScheduledTaskAction -Execute '` + q + `' -Argument '--startup';
$t=New-ScheduledTaskTrigger -AtLogOn -User $user;
$p=New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Highest;
$c=New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew;
Register-ScheduledTask -TaskPath '' -TaskName $name -Action $a -Trigger $t -Principal $p -Settings $c -Force | Out-Null;
if((Get-ScheduledTask -TaskPath '' -TaskName $name).Actions.Execute -ne '` + q + `'){throw 'Startup registration was not confirmed.'}; 'ON'`
	case "off":
		s += `$t=Get-ScheduledTask -TaskPath '' -TaskName $name -ErrorAction SilentlyContinue;
if($t){Unregister-ScheduledTask -InputObject $t -Confirm:$false}; 'OFF'`
	default:
		s += `$t=Get-ScheduledTask -TaskPath '' -TaskName $name -ErrorAction SilentlyContinue;
if($t -and $t.State -ne 'Disabled' -and (Test-Path -LiteralPath $t.Actions.Execute -PathType Leaf)){'ON'}else{'OFF'}`
	}
	o, err := powershell(ctx, 25*time.Second, s)
	// If Task Scheduler's response was uncertain, keep its executable and
	// let the user check/remove the task. Do not leave a task with no target.
	if err != nil {
		return false, err
	}
	switch o {
	case "ON":
		return true, nil
	case "OFF":
		return false, nil
	default:
		return false, fmt.Errorf("unexpected startup result: %q", o)
	}
}

func main() {
	runtime.LockOSThread()
	arg := ""
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}
	switch arg {
	case "--version":
		fmt.Println(appName, version)
		return
	case "--ui-smoke":
		if err := runSmoke(); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "--diagnose":
		// Read-only, with no elevation, hotkeys, tray mutex or startup change.
		state, err := touchAction(false, true)
		if err != nil {
			dialog(0, "Read-only touchscreen check\r\n\r\n"+err.Error(), 0x30)
		} else {
			dialog(0, "Read-only touchscreen check\r\n\r\n"+state.label(), 0x40)
		}
		return
	case "--ui-preview":
		// Windows smoke test: no elevation, PnP changes, or startup changes.
		if err := runPreview(); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "", "--restore", "--setup", "--startup":
	default:
		dialog(0, "Unknown command-line argument.", 0x10)
		return
	}
	if admin, _, _ := shell32.NewProc("IsUserAnAdmin").Call(); admin == 0 {
		p, err := os.Executable()
		if err != nil {
			dialog(0, err.Error(), 0x10)
			return
		}
		verb, name, args := winStr("runas"), winStr(p), winStr(arg)
		r, _, _ := shell32.NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(args)), 0, 1)
		runtime.KeepAlive(verb)
		runtime.KeepAlive(name)
		runtime.KeepAlive(args)
		if r <= 32 && r != 5 {
			dialog(0, "Windows could not start the app as administrator.", 0x10)
		}
		return
	}
	if arg == "--restore" {
		state, err := touch(true)
		if err != nil {
			dialog(0, state.label()+". "+err.Error(), 0x10)
		} else {
			dialog(0, state.label(), 0x40)
		}
		return
	}
	if err := runApp(arg == "--setup"); err != nil {
		dialog(0, err.Error(), 0x10)
	}
}
