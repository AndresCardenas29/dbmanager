//go:build windows && amd64

package updater

import (
	"testing"
	"unsafe"
)

func TestShellExecuteInfoLayout(t *testing.T) {
	var i shellExecuteInfo
	if unsafe.Sizeof(i) != 112 || unsafe.Offsetof(i.hProcess) != 104 || unsafe.Offsetof(i.nShow) != 48 || unsafe.Offsetof(i.hInstApp) != 56 {
		t.Fatalf("layout incorrecto: size=%d", unsafe.Sizeof(i))
	}
}
