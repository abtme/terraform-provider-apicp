package client

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// capture serves one canned vhost and remembers the last request body.
func capture(t *testing.T, reply string) (*Client, *string) {
	t.Helper()

	var last string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		last = string(b)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)

	return New(srv.URL, "token"), &last
}

func TestCreateVhostSendsAliases(t *testing.T) {
	c, last := capture(t, `{"id":"vh_1","domain":"example.test","aliases":["www.example.test"]}`)

	v, err := c.CreateVhost("example.test", []string{"www.example.test"}, VhostRuntime{})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(*last, `"aliases":["www.example.test"]`) {
		t.Errorf("request body %s lacks the aliases", *last)
	}

	if len(v.Aliases) != 1 || v.Aliases[0] != "www.example.test" {
		t.Errorf("aliases read back as %v", v.Aliases)
	}

	// none given: the field is left out entirely
	if _, err := c.CreateVhost("example.test", nil, VhostRuntime{}); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(*last, "aliases") {
		t.Errorf("request body %s should not mention aliases", *last)
	}
}

// The API replaces the whole list, so a PATCH must always carry it, and an empty list as []: that is how
// the last alias is removed. (Leaving it out would leave the aliases as they were.)
func TestPatchVhostAlwaysSendsTheAliasList(t *testing.T) {
	c, last := capture(t, `{"id":"vh_1","domain":"example.test"}`)

	for name, aliases := range map[string][]string{"nil": nil, "empty": {}, "some": {"a.example.test", "b.example.test"}} {
		if _, err := c.PatchVhost("vh_1", "example.test", aliases, VhostRuntime{}); err != nil {
			t.Fatal(err)
		}

		var body struct {
			Aliases *[]string `json:"aliases"`
		}

		if err := json.Unmarshal([]byte(*last), &body); err != nil {
			t.Fatalf("%s: %v (%s)", name, err, *last)
		}

		if body.Aliases == nil {
			t.Errorf("%s: the PATCH body %s has no aliases list", name, *last)
		} else if len(*body.Aliases) != len(aliases) {
			t.Errorf("%s: sent %v, want %v", name, *body.Aliases, aliases)
		}
	}
}

func TestCertificateNamesAreRead(t *testing.T) {
	c, _ := capture(t, `{"id":"c","vhost_id":"vh_1","domain":"example.test","names":["example.test","www.example.test"]}`)

	cert, err := c.GetCertificate("vh_1")
	if err != nil {
		t.Fatal(err)
	}

	if len(cert.Names) != 2 || cert.Names[1] != "www.example.test" {
		t.Errorf("names = %v", cert.Names)
	}
}

func TestCreateVhostSendsTheNodeRuntimeOnly(t *testing.T) {
	c, last := capture(t, `{"id":"vh_1","domain":"example.test","node_version":"24","app_port":20001}`)

	v, err := c.CreateVhost("example.test", nil, VhostRuntime{NodeVersion: "24", AppEntry: "server.js"})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(*last, `"node_version":"24"`) || !strings.Contains(*last, `"app_entry":"server.js"`) || strings.Contains(*last, "php_version") {
		t.Errorf("request body %s", *last)
	}

	if v.NodeVersion != "24" || v.AppPort != 20001 {
		t.Errorf("read back %+v", v)
	}
}

// Moving from PHP to Node (or back) is one PATCH that must clear the other runtime explicitly.
func TestPatchVhostAlwaysSendsEveryRuntimeField(t *testing.T) {
	c, last := capture(t, `{"id":"vh_1","domain":"example.test"}`)

	if _, err := c.PatchVhost("vh_1", "example.test", nil, VhostRuntime{NodeVersion: "24"}); err != nil {
		t.Fatal(err)
	}

	var body map[string]any
	if err := json.Unmarshal([]byte(*last), &body); err != nil {
		t.Fatal(err)
	}

	for k, want := range map[string]string{"php_version": "", "node_version": "24", "app_entry": ""} {
		if got, ok := body[k]; !ok || got != want {
			t.Errorf("%s = %v (present %v), want %q in %s", k, got, ok, want, *last)
		}
	}
}

// http_redirect is sent only when set, so an older apicp (which does not know the field) sees the same request;
// an answer without it (older apicp) reads as nil, which the resource treats as true.
func TestHTTPRedirectSentOnlyWhenSet(t *testing.T) {
	c, last := capture(t, `{"id":"vh_1","domain":"example.test","proxy_port":8096}`)

	v, err := c.CreateVhost("example.test", nil, VhostRuntime{ProxyPort: 8096})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(*last, "http_redirect") {
		t.Errorf("create without the setting sent it: %s", *last)
	}
	if v.HTTPRedirect != nil {
		t.Errorf("an answer without the field read as %v, want nil", *v.HTTPRedirect)
	}

	f := false
	if _, err := c.CreateVhost("example.test", nil, VhostRuntime{ProxyPort: 8096, HTTPRedirect: &f}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(*last, `"http_redirect":false`) {
		t.Errorf("create with false did not send it: %s", *last)
	}

	if _, err := c.PatchVhost("vh_1", "example.test", nil, VhostRuntime{ProxyPort: 8096}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(*last, "http_redirect") {
		t.Errorf("patch without the setting sent it: %s", *last)
	}
	if _, err := c.PatchVhost("vh_1", "example.test", nil, VhostRuntime{ProxyPort: 8096, HTTPRedirect: &f}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(*last, `"http_redirect":false`) {
		t.Errorf("patch with false did not send it: %s", *last)
	}

	c2, _ := capture(t, `{"id":"vh_1","domain":"example.test","proxy_port":8096,"http_redirect":false}`)
	v2, err := c2.GetVhost("vh_1")
	if err != nil {
		t.Fatal(err)
	}
	if v2.HTTPRedirect == nil || *v2.HTTPRedirect {
		t.Errorf("http_redirect false read back as %v", v2.HTTPRedirect)
	}
}

// redirect_aliases is sent only when set, so an older apicp sees the same request; an answer without it reads false.
func TestRedirectAliasesSentOnlyWhenSet(t *testing.T) {
	c, last := capture(t, `{"id":"vh_1","domain":"example.test"}`)
	v, err := c.CreateVhost("example.test", []string{"www.example.test"}, VhostRuntime{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(*last, "redirect_aliases") {
		t.Errorf("unset redirect_aliases was sent: %s", *last)
	}
	if v.RedirectAliases {
		t.Error("an answer without the field read as true")
	}
	on := true
	if _, err := c.PatchVhost("vh_1", "example.test", []string{"www.example.test"}, VhostRuntime{RedirectAliases: &on}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(*last, `"redirect_aliases":true`) {
		t.Errorf("redirect_aliases true not sent: %s", *last)
	}
	c2, _ := capture(t, `{"id":"vh_1","domain":"example.test","aliases":["www.example.test"],"redirect_aliases":true}`)
	v2, err := c2.GetVhost("vh_1")
	if err != nil || !v2.RedirectAliases {
		t.Errorf("redirect_aliases true read back as %v (%v)", v2, err)
	}
}

// http2 is sent only when set; an answer without it (apicp before 0.13.0) reads as nil, which the resource treats as true.
func TestHTTP2SentOnlyWhenSet(t *testing.T) {
	c, last := capture(t, `{"id":"vh_1","domain":"example.test"}`)
	v, err := c.CreateVhost("example.test", nil, VhostRuntime{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(*last, "http2") || v.HTTP2 != nil {
		t.Errorf("unset http2: sent %s, read %v", *last, v.HTTP2)
	}
	off := false
	if _, err := c.PatchVhost("vh_1", "example.test", nil, VhostRuntime{HTTP2: &off}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(*last, `"http2":false`) {
		t.Errorf("http2 false not sent: %s", *last)
	}
}
