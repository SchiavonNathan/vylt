//go:build windows

package ui

var (
	procGetCurrentProcess        = modKernel.NewProc("GetCurrentProcess")
	procSetProcessWorkingSetSize = modKernel.NewProc("SetProcessWorkingSetSize")
)

// trimWorkingSet hands unused pages back to Windows so Vylt's idle RAM footprint stays minimal.
func trimWorkingSet() {
	if procGetCurrentProcess.Find() != nil || procSetProcessWorkingSetSize.Find() != nil {
		return
	}
	hProc, _, _ := procGetCurrentProcess.Call()
	if hProc != 0 {
		neg1 := ^uintptr(0)
		procSetProcessWorkingSetSize.Call(hProc, neg1, neg1)
	}
}
