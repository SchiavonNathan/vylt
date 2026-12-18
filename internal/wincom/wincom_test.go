//go:build windows

package wincom

import "testing"

func TestHStringRoundTrip(t *testing.T) {
	want := "Vylt WinRT Test ⚡"
	hs, err := CreateHString(want)
	if err != nil {
		t.Fatalf("CreateHString: %v", err)
	}
	defer DeleteHString(hs)

	if got := HStringToString(hs); got != want {
		t.Fatalf("HStringToString = %q, want %q", got, want)
	}
}

func TestNilObjectSafety(t *testing.T) {
	var obj *Object
	if hr := obj.Call(0); hr != ePointer {
		t.Fatalf("expected E_POINTER, got 0x%X", hr)
	}
	obj.Release()
	if got := Call(0, 0); got != ePointer {
		t.Fatalf("expected E_POINTER from Call(0, 0), got 0x%X", got)
	}
	if got := ReadUTF16(0, 16); got != "" {
		t.Fatalf("expected empty string from ReadUTF16(0), got %q", got)
	}
	if got := SliceBytes(0, 16); got != nil {
		t.Fatalf("expected nil from SliceBytes(0)")
	}
}
