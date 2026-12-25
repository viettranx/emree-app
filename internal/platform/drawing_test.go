package platform

import "testing"

func TestCardDrawing(t *testing.T) {
	wayland := map[string]string{"WEBKIT_DISABLE_DMABUF_RENDERER": "1", "WAYLAND_DISPLAY": "wayland-0"}
	with := func(name, value string) map[string]string {
		env := map[string]string{name: value}
		for k, v := range wayland {
			if k != name {
				env[k] = v
			}
		}
		return env
	}
	for name, c := range map[string]struct {
		driver string
		env    map[string]string
		fast   bool
	}{
		"new driver on Wayland": {"620.73.04\n", wayland, true},
		"older driver":          {"580.95.05\n", wayland, false},
		"no NVIDIA driver":      {"", wayland, false},
		"another card draws":    {"620.73.04\n", with("WEBKIT_DISABLE_DMABUF_RENDERER", ""), false},
		"X11":                   {"620.73.04\n", with("WAYLAND_DISPLAY", ""), false},
		"turned off by hand":    {"620.73.04\n", with("WEBKIT_FORCE_DMABUF_RENDERER", "0"), false},
	} {
		if got := cardDrawing(c.driver, func(k string) string { return c.env[k] }); (len(got) > 0) != c.fast {
			t.Errorf("%s: got %v", name, got)
		}
	}
	if got := cardDrawing("620.1", func(k string) string { return with("GSK_RENDERER", "gl")[k] }); got["GSK_RENDERER"] != "" {
		t.Error("the choice of the person was replaced")
	}
}
