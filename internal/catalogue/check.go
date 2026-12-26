package catalogue

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	maxEntries  = 500
	maxFiles    = 128 // an engine may bring many small packages
	maxMirrors  = 4
	maxText     = 500
	maxFileSize = 200 << 30
)

var (
	idShape       = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$`)
	nameShape     = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]{0,126}[A-Za-z0-9])?$`)
	deviceShape   = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)`)
	wordShape     = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	hashShape     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	revisionShape = regexp.MustCompile(`^[0-9A-Za-z._-]{7,64}$`)
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, a...)...)
}

// SafeName says whether a name from the list can be one file or folder name on every system.
func SafeName(s string) bool {
	return nameShape.MatchString(s) && !deviceShape.MatchString(s) && !strings.HasSuffix(strings.ToLower(s), ".part")
}

func (l *List) check() error {
	if l.Serial < 1 {
		return invalid("serial")
	}
	if !date(l.Published) {
		return invalid("published")
	}
	if len(l.Models) > maxEntries || len(l.Engines) > maxEntries {
		return invalid("too many entries")
	}
	seen := map[string]bool{}
	id := func(s string) error {
		if !idShape.MatchString(s) || !SafeName(s) || seen[s] {
			return invalid("id %.80q", s)
		}
		seen[s] = true
		return nil
	}
	for _, e := range l.Engines {
		if err := id(e.ID); err != nil {
			return err
		}
		if !SafeName(e.Version) || !wordShape.MatchString(e.Kind) || e.Licence == "" || !texts(e.Licence) {
			return invalid("engine %s", e.ID)
		}
		if err := checkFiles(e.ID, e.Files, true); err != nil {
			return err
		}
	}
	for i := range l.Models {
		if err := id(l.Models[i].ID); err != nil {
			return err
		}
		if err := l.Models[i].check(); err != nil {
			return err
		}
	}
	return nil
}

func (m *Model) check() error {
	bad := func(what string) error { return invalid("model %s: %s", m.ID, what) }
	c := m.Licence
	switch {
	case m.NameVI == "", !texts(m.NameVI, m.Quant, m.MinEngine, m.Quality.LabelVI, m.Quality.GateRun, c.SPDX, c.URL, c.ReadFrom, c.NoticeFile,
		c.Territory, c.Attribution, c.OutputTerms, c.RevenueLimit, c.CheckedBy, c.CheckedOn):
		return bad("text")
	case !idShape.MatchString(m.Family):
		return bad("family")
	case len(m.Roles) == 0, len(m.Roles) > 8, slices.ContainsFunc(m.Roles, func(r string) bool { return !wordShape.MatchString(r) }):
		return bad("roles")
	case !slices.Contains([]Status{Default, Listed, Provisional, Withdrawn}, m.Status):
		return bad("status")
	case !slices.Contains([]string{"not_run", "passed", "failed"}, m.Quality.Gate), m.Status == Default && m.Quality.Gate != "passed":
		return bad("quality")
	case m.Context.Default < 0, m.Context.Max < m.Context.Default:
		return bad("context")
	case slices.ContainsFunc(m.Unverified, func(u string) bool { return !slices.Contains([]string{"files", "memory", "licence"}, u) }):
		return bad("unverified")
	// A gap must be named. Otherwise an incomplete entry would look like a checked one.
	case !m.lacks("licence") && !c.allowed():
		return bad("the licence check is missing")
	}
	if err := checkFiles(m.ID, m.Files, !m.lacks("files")); err != nil {
		return err
	}
	if !m.memoryOK() {
		return bad("memory")
	}
	return nil
}

func (m *Model) lacks(what string) bool { return slices.Contains(m.Unverified, what) }

func (m *Model) memoryOK() bool {
	mem := m.Memory
	for _, v := range []float64{mem.FileGiB, mem.DeviceGiB, mem.KVGiBPer16K, mem.WorkGiB, mem.VisionWorkGiB, mem.PeakGiB} {
		if v < 0 || v > 1024 {
			return false
		}
	}
	if mem.ExpertLayers < 0 || mem.ExpertGiB < 0 || (mem.ExpertLayers > 0) != (mem.ExpertGiB > 0) || float64(mem.ExpertLayers)*mem.ExpertGiB > mem.FileGiB {
		return false
	}
	if mem.FileGiB > 0 {
		i := slices.IndexFunc(m.Files, func(f File) bool { return f.Part == "main" })
		if i < 0 || math.Abs(mem.FileGiB-float64(m.Files[i].Size)/(1<<30)) > 0.02 {
			return false
		}
	}
	if m.lacks("memory") {
		return true
	}
	known := mem.PeakGiB > 0 || mem.FileGiB > 0 && mem.KVGiBPer16K > 0 && mem.WorkGiB > 0
	return known && slices.Contains([]string{"measured", "published", "calculated"}, mem.Basis)
}

func checkFiles(id string, files []File, complete bool) error {
	if len(files) > maxFiles || complete && len(files) == 0 {
		return invalid("%s: number of files", id)
	}
	names := map[string]bool{}
	for _, f := range files {
		// Compared without case, because most disks do not tell the two apart.
		low := strings.ToLower(f.Name)
		if !SafeName(f.Name) || names[low] || !wordShape.MatchString(f.Part) {
			return invalid("%s: file %.150q", id, f.Name)
		}
		names[low] = true
		if f.Size < 0 || f.Size > maxFileSize || f.SHA256 != "" && !hashShape.MatchString(f.SHA256) || f.Revision != "" && !revisionShape.MatchString(f.Revision) {
			return invalid("%s: figures of %s", id, f.Name)
		}
		if f.URL != "" && !address(f.URL) || len(f.Mirrors) > maxMirrors || slices.ContainsFunc(f.Mirrors, func(a string) bool { return !address(a) }) {
			return invalid("%s: address of %s", id, f.Name)
		}
		if complete && !f.complete() {
			return invalid("%s: %s has gaps", id, f.Name)
		}
	}
	return nil
}

// complete reports whether the file can be fetched and checked.
func (f File) complete() bool {
	return f.URL != "" && f.Revision != "" && f.Size > 0 && f.SHA256 != ""
}

func address(s string) bool {
	u, err := url.Parse(s)
	return err == nil && len(s) <= maxText && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Port() == "" && u.RawQuery == "" && u.Fragment == ""
}

func texts(all ...string) bool {
	return !slices.ContainsFunc(all, func(s string) bool {
		return len(s) > maxText || strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f })
	})
}

func date(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// allowed is the rule of the project: commercial use must be allowed, by the licence itself or by a paid one on file.
func (l Licence) allowed() bool {
	paid := l.PaidLicenceRef != nil && *l.PaidLicenceRef != ""
	return l.SPDX != "" && l.ReadFrom != "" && l.CheckedBy != "" && date(l.CheckedOn) && (l.CommercialUse || paid)
}

// ReadyToSign refuses a list whose licence records have a gap. It is stricter than what the app needs to read a list.
func (l *List) ReadyToSign() error {
	for _, m := range l.Models {
		c := m.Licence
		if !c.allowed() || slices.Contains([]string{c.URL, c.NoticeFile, c.Territory, c.Attribution, c.OutputTerms, c.RevenueLimit}, "") {
			return invalid("model %s: the licence record is not complete, or commercial use is not allowed", m.ID)
		}
	}
	return nil
}
