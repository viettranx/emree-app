package platform

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

// leastDriver is the oldest NVIDIA driver on which the fast way of drawing was seen to work.
const leastDriver = 620

// drawOnCard lets the web view of Linux hand its picture to the window on the graphics card. Wails and WebKit both turn that off for NVIDIA,
// because older drivers gave blank windows; then the processor copies the whole window for every frame, about 12 a second on a 4K screen.
// It has to run before the first window. Setting WEBKIT_FORCE_DMABUF_RENDERER=0 outside the app keeps the slow way.
func drawOnCard(driver string) {
	if runtime.GOOS != "linux" {
		return
	}
	for name, value := range cardDrawing(driver, os.Getenv) {
		_ = os.Setenv(name, value)
	}
}

// cardDrawing is what to set for the fast way, or nothing where it is not known to work.
func cardDrawing(driver string, getenv func(string) string) map[string]string {
	major, _, _ := strings.Cut(strings.TrimSpace(driver), ".")
	n, err := strconv.Atoi(major)
	switch {
	case err != nil || n < leastDriver,
		getenv("WEBKIT_DISABLE_DMABUF_RENDERER") != "1", // Wails sets it only when NVIDIA draws
		getenv("WEBKIT_FORCE_DMABUF_RENDERER") != "",
		getenv("WAYLAND_DISPLAY") == "" || strings.HasPrefix(getenv("GDK_BACKEND"), "x11"):
		return nil
	}
	set := map[string]string{"WEBKIT_DISABLE_DMABUF_RENDERER": "0", "WEBKIT_FORCE_DMABUF_RENDERER": "1"}
	if getenv("GSK_RENDERER") == "" {
		set["GSK_RENDERER"] = "ngl" // with Vulkan, GTK copies the picture on the processor again
	}
	return set
}
