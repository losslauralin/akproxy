package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestTrayLifecycleNeedsLinuxAndATrayHost(t *testing.T) {
	for _, test := range []struct {
		goos string
		host bool
		want bool
	}{
		{"linux", true, true},
		{"linux", false, false},
		{"darwin", true, false},
		{"windows", true, false},
		{"freebsd", true, false},
	} {
		if got := trayLifecycleAvailable(test.goos, test.host); got != test.want {
			t.Errorf("trayLifecycleAvailable(%q, %t) = %t, want %t", test.goos, test.host, got, test.want)
		}
	}
}

func TestTrayLabelsFollowTheInterfaceLanguage(t *testing.T) {
	if show, quit := trayLabels(false); show != "显示主窗口" || quit != "退出 akproxy" {
		t.Errorf("trayLabels(false) = %q, %q", show, quit)
	}
	if show, quit := trayLabels(true); show != "Show main window" || quit != "Quit akproxy" {
		t.Errorf("trayLabels(true) = %q, %q", show, quit)
	}
}

// The tray publishes one frame per icon, so the frame itself has to be big
// enough for a scaled panel: 128x128, 65,536 bytes once Wails turns the PNG into
// the ARGB pixmap the StatusNotifierItem carries.
func TestTrayIconFrameIs128PixelsSquare(t *testing.T) {
	src := solidPNG(t, 1024, 1024, color.NRGBA{R: 18, G: 52, B: 86, A: 255})
	img, err := png.Decode(bytes.NewReader(trayIcon(src)))
	if err != nil {
		t.Fatal(err)
	}
	size := img.Bounds().Size()
	if size != image.Pt(128, 128) {
		t.Fatalf("frame = %v, want 128x128", size)
	}
	if got := 4 * size.X * size.Y; got != 65536 {
		t.Fatalf("ARGB payload = %d bytes, want 65536", got)
	}
	if got := color.NRGBAModel.Convert(img.At(64, 64)); got != (color.NRGBA{R: 18, G: 52, B: 86, A: 255}) {
		t.Fatalf("centre pixel = %v", got)
	}
}

func TestTrayIconUpscalesASmallSourceToTheFrame(t *testing.T) {
	small := solidPNG(t, 64, 64, color.NRGBA{R: 1, G: 2, B: 3, A: 255})
	img, err := png.Decode(bytes.NewReader(trayIcon(small)))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got != image.Pt(128, 128) {
		t.Fatalf("frame = %v, want 128x128", got)
	}
}

func TestTrayIconLeavesInvalidPNGUntouched(t *testing.T) {
	src := []byte("not a PNG")
	if got := trayIcon(src); !bytes.Equal(got, src) {
		t.Fatal("invalid PNG changed")
	}
}
