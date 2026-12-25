package hardware

import (
	"errors"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// linuxParts reads the text files Linux keeps about the machine. It has no build tag, so that it is tested on every system.
func linuxParts(root fs.FS) []part {
	read := func(name, file string, fill func(p *Profile, text string)) part {
		return part{name, func() (func(*Profile), error) {
			if root == nil {
				return nil, errUnsupported
			}
			b, err := fs.ReadFile(root, file)
			return func(p *Profile) { fill(p, string(b)) }, err
		}}
	}
	return []part{
		read(PartOS, "etc/os-release", func(p *Profile, text string) {
			v := pairs(text, "=")
			p.OS.Name, p.OS.Version = strings.Trim(v["NAME"], `"`), strings.Trim(v["VERSION_ID"], `"`)
		}),
		read(PartCPU, "proc/cpuinfo", func(p *Profile, text string) { p.CPU = parseCPUInfo(text) }),
		read(PartRAM, "proc/meminfo", func(p *Profile, text string) {
			v := pairs(text, ":")
			p.RAM = Memory{kib(v["MemTotal"]), kib(v["MemAvailable"])}
		}),
		{PartGPU, func() (func(*Profile), error) {
			if root == nil {
				return nil, errUnsupported
			}
			gpus, err := sysGPUs(root)
			return func(p *Profile) { p.GPUs = append(p.GPUs, gpus...) }, err
		}},
	}
}

// pairs reads lines of the form "key: value". The first line with a key counts.
func pairs(text, sep string) map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(text) {
		if k, v, ok := strings.Cut(line, sep); ok {
			if k = strings.TrimSpace(k); out[k] == "" {
				out[k] = strings.TrimSpace(v)
			}
		}
	}
	return out
}

func kib(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(s, "kB")), 10, 64)
	return n << 10
}

func parseCPUInfo(text string) CPU {
	c := CPU{Name: pairs(text, ":")["model name"]}
	cores := map[string]bool{}
	for block := range strings.SplitSeq(strings.TrimSpace(text), "\n\n") {
		if v := pairs(block, ":"); v["processor"] != "" {
			c.Threads++
			if v["core id"] != "" {
				cores[v["physical id"]+"/"+v["core id"]] = true
			}
		}
	}
	c.Cores = len(cores)
	return c
}

// sysGPUs lists the graphics cards on the PCI bus, also those that no driver has taken: the person needs to hear about them.
// Only the AMD driver publishes the memory there; for others it stays unknown.
func sysGPUs(root fs.FS) ([]GPU, error) {
	classes, err := fs.Glob(root, "sys/bus/pci/devices/*/class")
	if err != nil {
		return nil, err
	}
	text := func(name string) string {
		b, _ := fs.ReadFile(root, name)
		return strings.TrimSpace(string(b))
	}
	number := func(name string) int64 {
		n, _ := strconv.ParseInt(text(name), 0, 64)
		return n
	}
	var out []GPU
	for _, file := range classes {
		if number(file)>>16 != 0x03 {
			continue // not a display controller
		}
		dir := path.Dir(file)
		maker, device := uint32(number(dir+"/vendor")), uint32(number(dir+"/device"))
		g := GPU{ID: pciID(maker, device), Vendor: vendorOf(maker), Name: text(dir + "/product_name")}
		if g.Vendor == NVIDIA { // its driver has a folder of its own
			if g.Name = pairs(text("proc/driver/nvidia/gpus/"+path.Base(dir)+"/information"), ":")["Model"]; g.Name == "Unknown" {
				g.Name = ""
			}
			g.Driver = text("sys/module/nvidia/version")
		}
		if g.Memory.Total = number(dir + "/mem_info_vram_total"); g.Memory.Total > 0 {
			g.Memory.Free = max(0, g.Memory.Total-number(dir+"/mem_info_vram_used"))
		}
		g.Kind = kindOf(g.Vendor, g.Name, g.Memory.Total)
		g.Estimated = g.Memory.Total == 0
		out = append(out, g)
	}
	if len(out) == 0 {
		return nil, errors.New("the bus lists no graphics card")
	}
	return out, nil
}
