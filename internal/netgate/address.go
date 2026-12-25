package netgate

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

const maxAddress = 2000 // letters

// Address is a web address that passed the rules: https, port 443, a name instead of a number, nobody's credentials in it.
type Address struct {
	URL  string // as it is requested
	Host string // small letters, ASCII form
	Key  string // the same for all ways to write this address
}

// names that only mean something inside a home or an office.
var inside = []string{".localhost", ".local", ".internal", ".intranet", ".lan", ".home", ".corp", ".private", ".home.arpa"}

// ParseAddress reads an address that a person, a page or a model wrote. http and no scheme at all become https.
// It gives ErrLocal for a place inside this network and ErrRefused for everything else that never opens. Nothing is looked up.
func ParseAddress(text string) (Address, error) {
	text = strings.Trim(text, " \t\r\n\"'`“”<>")
	if text == "" || len(text) > maxAddress {
		return Address{}, ErrRefused
	}
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	u, err := url.Parse(text)
	if err != nil {
		return Address{}, ErrRefused
	}
	if u.Scheme = strings.ToLower(u.Scheme); u.Scheme == "http" {
		u.Scheme = "https"
	}
	host, err := Host(u.Hostname())
	if err != nil {
		return Address{}, err
	}
	u.Host = host
	if p := portOf(text); p != "" && p != "443" {
		return Address{}, ErrRefused
	}
	u.Fragment, u.RawFragment, u.ForceQuery = "", "", false
	if u.Path == "" {
		u.Path = "/"
	}
	if err := check(u); err != nil {
		return Address{}, err
	}
	return Address{URL: u.String(), Host: host, Key: host + strings.TrimRight(u.Path, "/") + "?" + u.RawQuery}, nil
}

func portOf(text string) string {
	u, err := url.Parse(text)
	if err != nil {
		return ""
	}
	return u.Port()
}

// Host brings the name of a website into the form that is compared, or says why it never opens.
func Host(name string) (string, error) {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if ip, err := netip.ParseAddr(name); err == nil {
		if !public(ip) {
			return "", ErrLocal
		}
		return "", ErrRefused
	}
	name, err := idna.Lookup.ToASCII(name)
	if err != nil || name == "" || len(name) > 253 {
		return "", ErrRefused
	}
	last := name[strings.LastIndexByte(name, '.')+1:]
	if last == name { // "router", and numbers such as 2130706433, which some systems read as 127.0.0.1
		return "", ErrLocal
	}
	if _, err := strconv.ParseUint(last, 0, 64); err == nil { // 127.1 and 0x7f.0.0.0x1
		return "", ErrLocal
	}
	for _, end := range inside {
		if strings.HasSuffix(name, end) {
			return "", ErrLocal
		}
	}
	return name, nil
}

// check is the last look at an address before it is requested, whoever made it.
func check(u *url.URL) error {
	if u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Port() != "" && u.Port() != "443" {
		return ErrRefused
	}
	host, err := Host(u.Hostname())
	if err == nil && host != u.Hostname() {
		return ErrRefused
	}
	return err
}

var (
	// Not public although netip has no word for them.
	reserved = prefixes("0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20")
	globalV6 = netip.MustParsePrefix("2000::/3")
	// Networks that only have IPv6 reach the old addresses through this one. The old address is in its last four bytes.
	translated = netip.MustParsePrefix("64:ff9b::/96")
)

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, s := range list {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

// public says whether an address belongs to the open internet.
func public(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if translated.Contains(ip) {
		b := ip.As16()
		return public(netip.AddrFrom4([4]byte(b[12:])))
	}
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !globalV6.Contains(ip) {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
