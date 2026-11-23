// Package wmi builds the PowerShell scripts that read and write the registry and start
// processes through WMI. Packaged apps such as the Claude desktop app (MSIX) run their
// children inside the package container, where writes to HKCU go to a private hive that
// Explorer never reads and child processes stay in the container. WMI runs in the WMI
// service, outside the container, so what it writes is real. The package only builds
// strings; callers run them with powershell.exe, so tests never touch the machine.
package wmi

import (
	"strconv"
	"strings"
)

const (
	// HKCU and HKU are the hDefKey values of StdRegProv.
	HKCU uint32 = 0x80000001
	HKU  uint32 = 0x80000003
)

// Quote returns s as a PowerShell single-quoted string, doubling any single quote.
// Nothing else is special inside single quotes.
func Quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// Args are the arguments of powershell.exe that run script.
func Args(script string) []string {
	return []string{"-NoProfile", "-NonInteractive", "-Command", script}
}

const prelude = `$ErrorActionPreference='Stop'; `

func regCall(method string, hive uint32, subKey, name, extra string) string {
	args := "hDefKey=[uint32]" + strconv.FormatUint(uint64(hive), 10) + "; sSubKeyName=" + subKey + "; sValueName=" + Quote(name) + extra
	return `$r = Invoke-CimMethod -Namespace root/default -ClassName StdRegProv -MethodName ` + method + ` -Arguments @{` + args + `}; `
}

func fail(what string) string {
	return `throw (` + Quote(what+" failed: ") + ` + $r.ReturnValue)`
}

// SetString writes a REG_SZ value.
func SetString(hive uint32, subKey, name, value string) string {
	return prelude + regCall("SetStringValue", hive, Quote(subKey), name, "; sValue="+Quote(value)) +
		`if ($r.ReturnValue -ne 0) { ` + fail("SetStringValue") + ` }`
}

// DeleteValue deletes a value. A value that is already gone is not an error.
func DeleteValue(hive uint32, subKey, name string) string {
	return prelude + regCall("DeleteValue", hive, Quote(subKey), name, "") +
		`if ($r.ReturnValue -ne 0 -and $r.ReturnValue -ne 2) { ` + fail("DeleteValue") + ` }`
}

// Found and Missing are the first line of the output of GetCurrentUserString. After
// Found comes the value on the next line.
const (
	Found   = "found"
	Missing = "missing"
)

// GetCurrentUserString reads a REG_SZ value from the real hive of the current user,
// through HKEY_USERS\<SID>, so the answer does not depend on HKCU redirection. Return
// value 1 is a missing value in an existing key and 2 a missing key; both are Missing.
func GetCurrentUserString(subKey, name string) string {
	return prelude + `$sid = [System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value; ` +
		regCall("GetStringValue", HKU, `($sid + `+Quote(`\`+subKey)+`)`, name, "") +
		`if ($r.ReturnValue -eq 0) { ` + Quote(Found) + `; $r.sValue } elseif ($r.ReturnValue -eq 1 -or $r.ReturnValue -eq 2) { ` + Quote(Missing) + ` } else { ` + fail("GetStringValue") + ` }`
}

// CreateProcess starts commandLine hidden, in dir, as a child of the WMI service.
func CreateProcess(commandLine, dir string) string {
	return prelude + `$s = New-CimInstance -ClassName Win32_ProcessStartup -ClientOnly -Property @{ShowWindow=[uint16]0}; ` +
		`$r = Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{CommandLine=` + Quote(commandLine) +
		`; CurrentDirectory=` + Quote(dir) + `; ProcessStartupInformation=$s}; ` +
		`if ($r.ReturnValue -ne 0) { ` + fail("Win32_Process.Create") + ` }`
}
