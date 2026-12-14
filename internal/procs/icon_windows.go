//go:build windows

package procs

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32            = windows.NewLazySystemDLL("shell32.dll")
	procSHGetFileInfoW = shell32.NewProc("SHGetFileInfoW")

	user32          = windows.NewLazySystemDLL("user32.dll")
	procGetIconInfo = user32.NewProc("GetIconInfo")
	procDestroyIcon = user32.NewProc("DestroyIcon")

	gdi32                  = windows.NewLazySystemDLL("gdi32.dll")
	procGetObjectW         = gdi32.NewProc("GetObjectW")
	procGetDIBits          = gdi32.NewProc("GetDIBits")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
)

const (
	shgfiIcon      = 0x000000100
	shgfiLargeIcon = 0x000000000
)

type shFileInfo struct {
	Icon        windows.Handle
	IconIndex   int32
	Attributes  uint32
	DisplayName [260]uint16
	TypeName    [80]uint16
}

type iconInfo struct {
	IsIcon   int32
	XHotspot uint32
	YHotspot uint32
	Mask     windows.Handle
	Color    windows.Handle
}

type bitmap struct {
	Type       int32
	Width      int32
	Height     int32
	WidthBytes int32
	Planes     uint16
	BitsPixel  uint16
	Bits       uintptr
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// iconThreadInit sets up COM, which SHGetFileInfo needs.
func iconThreadInit() {
	_ = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
}

// loadIcon asks the shell for the executable's 32x32 icon and converts
// it to PNG.
func loadIcon(path string) []byte {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	var info shFileInfo
	r, _, _ := procSHGetFileInfoW.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), shgfiIcon|shgfiLargeIcon)
	if r == 0 || info.Icon == 0 {
		return nil
	}
	defer procDestroyIcon.Call(uintptr(info.Icon))
	img := iconImage(info.Icon)
	if img == nil {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

func iconImage(icon windows.Handle) image.Image {
	var ii iconInfo
	if r, _, _ := procGetIconInfo.Call(uintptr(icon), uintptr(unsafe.Pointer(&ii))); r == 0 {
		return nil
	}
	if ii.Mask != 0 {
		defer procDeleteObject.Call(uintptr(ii.Mask))
	}
	if ii.Color == 0 {
		return nil // monochrome icon; the picker uses the generic icon
	}
	defer procDeleteObject.Call(uintptr(ii.Color))

	var bm bitmap
	if r, _, _ := procGetObjectW.Call(uintptr(ii.Color), unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		return nil
	}
	w, h := int(bm.Width), int(bm.Height)
	if w <= 0 || h <= 0 || w > 512 || h > 512 {
		return nil
	}
	dc, _, _ := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer procDeleteDC.Call(dc)

	colorBits, ok := dibits(dc, ii.Color, w, h)
	if !ok {
		return nil
	}
	hasAlpha := false
	for i := 3; i < len(colorBits); i += 4 {
		if colorBits[i] != 0 {
			hasAlpha = true
			break
		}
	}
	var maskBits []byte
	if !hasAlpha && ii.Mask != 0 {
		maskBits, _ = dibits(dc, ii.Mask, w, h)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			a := colorBits[i+3]
			if !hasAlpha {
				a = 255
				if maskBits != nil && maskBits[i] != 0 {
					a = 0
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{R: colorBits[i+2], G: colorBits[i+1], B: colorBits[i], A: a})
		}
	}
	return img
}

// dibits copies a bitmap as top-down 32-bit BGRA.
func dibits(dc uintptr, bmp windows.Handle, w, h int) ([]byte, bool) {
	// Header plus room for a colour table, which GetDIBits may write.
	raw := make([]byte, int(unsafe.Sizeof(bitmapInfoHeader{}))+256*4)
	hdr := (*bitmapInfoHeader)(unsafe.Pointer(&raw[0]))
	hdr.Size = uint32(unsafe.Sizeof(bitmapInfoHeader{}))
	hdr.Width = int32(w)
	hdr.Height = -int32(h)
	hdr.Planes = 1
	hdr.BitCount = 32
	bits := make([]byte, w*h*4)
	r, _, _ := procGetDIBits.Call(dc, uintptr(bmp), 0, uintptr(h), uintptr(unsafe.Pointer(&bits[0])), uintptr(unsafe.Pointer(&raw[0])), 0)
	return bits, r != 0
}
