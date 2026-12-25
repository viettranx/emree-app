package api

import (
	"context"

	"localai/internal/agent"
	"localai/internal/web"
)

// WebService holds what applies to the web in every conversation: allowed and blocked websites, search services and their keys.
// After a change the event web.changed is sent.
type WebService struct{ core *Core }

func NewWebService(c *Core) *WebService { return &WebService{c} }

// bytes of a page for the setting web.page_size: about two and five sheets of paper
var pageSizes = map[string]int{"short": 8 << 10, "long": 20 << 10}

// internet is what an assistant gets to reach the web. It is nil when the person does not want that at all.
func (c *Core) internet() *agent.Web {
	on := func() bool { return c.settings.Bool("web.enabled") }
	if !on() {
		return nil
	}
	return &agent.Web{Internet: c.web, On: on,
		Refuse:   func() bool { return c.settings.String("web.unknown_sites") == "refuse" },
		PageSize: func() int { return pageSizes[c.settings.String("web.page_size")] },
	}
}

// WebAccess is the page of the settings. Of a key it only says that there is one.
type WebAccess struct {
	Groups  []web.Group  `json:"groups"`
	Blocked []web.Site   `json:"blocked"`
	Sources []web.Source `json:"sources"` // in the order in which they are asked
}

func (s *WebService) GetWebAccess(ctx context.Context) Result[WebAccess] {
	return with(s.core, "GetWebAccess", func() (WebAccess, error) {
		groups, blocked, err := s.core.web.Sites(ctx)
		return WebAccess{groups, blocked, s.core.web.Sources()}, err
	})
}

func (s *WebService) change(call string, f func() error) Result[bool] {
	r := with(s.core, call, func() (bool, error) { return true, f() })
	if r.OK {
		s.core.emit("web.changed", nil)
	}
	return r
}

// AllowSite takes a name such as nvidia.com or a whole address.
func (s *WebService) AllowSite(ctx context.Context, host string, subdomains bool) Result[bool] {
	return s.change("AllowSite", func() error { return s.core.web.Allow(ctx, host, subdomains) })
}

func (s *WebService) BlockSite(ctx context.Context, host string, subdomains bool) Result[bool] {
	return s.change("BlockSite", func() error { return s.core.web.Block(ctx, host, subdomains) })
}

// RemoveSite takes a website off the list it is on, so that it is asked about.
func (s *WebService) RemoveSite(ctx context.Context, host string) Result[bool] {
	return s.change("RemoveSite", func() error { return s.core.web.Remove(ctx, host) })
}

// ResetSites brings the allowed websites of the app back. What is blocked stays blocked.
func (s *WebService) ResetSites(ctx context.Context) Result[bool] {
	return s.change("ResetSites", func() error { return s.core.web.Reset(ctx) })
}

// SetKey puts a key into the keychain of the system. No call gives it back.
func (s *WebService) SetKey(source, key string) Result[bool] {
	return s.change("SetKey", func() error { return s.core.web.Keys().Set(source, key) })
}

func (s *WebService) RemoveKey(source string) Result[bool] {
	return s.change("RemoveKey", func() error { return s.core.web.Keys().Remove(source) })
}
