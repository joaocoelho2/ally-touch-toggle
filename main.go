package main

import (
	"encoding/base64"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var u = syscall.NewLazyDLL("user32.dll")
var sh = syscall.NewLazyDLL("shell32.dll")

func call(n string, a ...uintptr) uintptr { r, _, _ := u.NewProc(n).Call(a...); return r }
func w(s string) uintptr                  { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }
func ps(s string) (string, error) {
	v := utf16.Encode([]rune(s))
	b := make([]byte, len(v)*2)
	for i, x := range v {
		binary.LittleEndian.PutUint16(b[i*2:], x)
	}
	c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	o, e := c.CombinedOutput()
	return strings.TrimSpace(string(o)), e
}

const device = `$ErrorActionPreference='Stop'; $d=@(Get-PnpDevice -Class HIDClass -PresentOnly | Where-Object { $p=Get-PnpDeviceProperty -InstanceId $_.InstanceId -KeyName 'DEVPKEY_Device_CompatibleIds' -ErrorAction SilentlyContinue; $p.Data -contains 'HID_DEVICE_UP:000D_U:0004' }); if($d.Count -ne 1){throw 'Expected exactly one HID touchscreen'}; $id=$d[0].InstanceId; `

func toggle(restore bool) string {
	s := device + `$off=(Get-PnpDeviceProperty -InstanceId $id -KeyName 'DEVPKEY_Device_ProblemCode').Data -eq 22; `
	if restore {
		s += `$off=$true; `
	}
	s += `if($off){if((Get-PnpDeviceProperty -InstanceId $id -KeyName 'DEVPKEY_Device_ProblemCode').Data -ne 0){Enable-PnpDevice -InstanceId $id -Confirm:$false}; $want=0}else{Disable-PnpDevice -InstanceId $id -Confirm:$false; $want=22}; for($i=0;$i -lt 20;$i++){ $code=(Get-PnpDeviceProperty -InstanceId $id -KeyName 'DEVPKEY_Device_ProblemCode').Data; if($code -eq $want){if($want -eq 22){'OFF'}else{'ON'}; exit 0}; Start-Sleep -Milliseconds 100}; throw 'State not confirmed'`
	o, e := ps(s)
	if e != nil {
		return "ERROR: touchscreen not confirmed"
	}
	if strings.HasSuffix(o, "OFF") {
		return "Touchscreen disabled"
	}
	if strings.HasSuffix(o, "ON") {
		return "Touchscreen enabled"
	}
	return "ERROR: touchscreen not confirmed"
}

// Register an interactive, elevated logon task for the current Windows identity.
func startup(mode string) (string, error) {
	p, e := os.Executable()
	if e != nil {
		return "", e
	}
	q := strings.ReplaceAll(p, "'", "''")
	script := `$ErrorActionPreference='Stop'; $name='AllyTouchToggle'; $user=[Security.Principal.WindowsIdentity]::GetCurrent().Name; `
	switch mode {
	case "on":
		script += `$a=New-ScheduledTaskAction -Execute '` + q + `' -Argument '--startup'; $t=New-ScheduledTaskTrigger -AtLogOn -User $user; $p=New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Highest; $s=New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew; Register-ScheduledTask -TaskName $name -Action $a -Trigger $t -Principal $p -Settings $s -Force | Out-Null; 'ON'`
	case "off":
		script += `Unregister-ScheduledTask -TaskName $name -Confirm:$false; 'OFF'`
	default:
		script += `$t=Get-ScheduledTask -TaskName $name -ErrorAction SilentlyContinue; if($t -and $t.State -ne 'Disabled'){'ON'}else{'OFF'}`
	}
	return ps(script)
}
func setup() {
	state, e := startup("status")
	if e != nil {
		call("MessageBoxW", 0, w("Could not check startup settings."), w("Ally Touch Toggle"), 0x10)
		return
	}
	prompt := "Start Ally Touch Toggle automatically when you sign in? Touch will always be restored at launch."
	if state == "ON" {
		prompt = "Automatic startup is enabled. Keep it enabled? Choose No to remove the startup task."
	}
	r := call("MessageBoxW", 0, w(prompt), w("Ally Touch Toggle - Startup"), 0x23)
	mode := ""
	if r == 6 {
		mode = "on"
	}
	if r == 7 && state == "ON" {
		mode = "off"
	}
	if mode == "" {
		return
	}
	_, e = startup(mode)
	if e != nil {
		call("MessageBoxW", 0, w("Could not change startup settings. Check Task Scheduler."), w("Ally Touch Toggle"), 0x10)
	} else {
		call("MessageBoxW", 0, w("Startup setting saved."), w("Ally Touch Toggle"), 0x40)
	}
}

type msg struct {
	H       uintptr
	M       uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

func main() {
	runtime.LockOSThread()
	r, _, _ := sh.NewProc("IsUserAnAdmin").Call()
	if r == 0 {
		p, _ := os.Executable()
		args := strings.Join(os.Args[1:], " ")
		sh.NewProc("ShellExecuteW").Call(0, w("runas"), w(p), w(args), 0, 1)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--restore" {
		call("MessageBoxW", 0, w(toggle(true)), w("Ally Touch Toggle"), 0)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--setup" {
		setup()
		return
	}
	if call("RegisterHotKey", 0, 1, 0x4000, 0x80) == 0 {
		call("MessageBoxW", 0, w("F17 is already registered or unavailable."), w("Ally Touch Toggle"), 0)
		return
	}
	defer call("UnregisterHotKey", 0, 1)
	if call("RegisterHotKey", 0, 2, 0x4003, 0x7A) == 0 {
		call("MessageBoxW", 0, w("Recovery shortcut unavailable. Use --restore."), w("Ally Touch Toggle"), 0)
	}
	call("RegisterHotKey", 0, 3, 0x4003, 0x79)
	var h, t uintptr
	show := func(s string) {
		if h != 0 {
			call("DestroyWindow", h)
		}
		if t != 0 {
			call("KillTimer", 0, t)
		}
		width := call("GetSystemMetrics", 0)
		h = call("CreateWindowExW", 0x08000088, w("STATIC"), w(s), 0x80000001, width-350, 24, 326, 64, 0, 0, 0, 0)
		if h != 0 {
			font, _, _ := syscall.NewLazyDLL("gdi32.dll").NewProc("GetStockObject").Call(17)
			call("SendMessageW", h, 0x30, font, 1)
			call("ShowWindow", h, 4)
			call("UpdateWindow", h)
		}
		t = call("SetTimer", 0, 0, 2000, 0)
	}
	show(toggle(true))
	if len(os.Args) == 1 {
		setup()
	}
	call("RegisterHotKey", 0, 4, 0x4003, 0x78)
	var m msg
	for {
		r := call("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if m.M == 0x312 {
			if m.W == 4 {
				setup()
				continue
			}
			if m.W == 3 {
				result := toggle(true)
				if result != "Touchscreen enabled" {
					show(result)
					continue
				}
				break
			}
			show(toggle(m.W == 2))
		} else if m.M == 0x113 && m.W == t {
			call("KillTimer", 0, t)
			t = 0
			if h != 0 {
				call("DestroyWindow", h)
				h = 0
			}
		} else {
			call("TranslateMessage", uintptr(unsafe.Pointer(&m)))
			call("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
		}
	}
}
