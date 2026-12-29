package terminal

import (
	"path"
	"sort"
	"testing"
)

func TestParseNginxServersFromDump(t *testing.T) {
	dump := `
# configuration file /etc/nginx/nginx.conf:
http {
}
# configuration file /etc/nginx/conf.d/static.conf:
server {
    listen 80;
    server_name static.example.com;
    root /var/www/static;
}
# configuration file /etc/nginx/conf.d/proxy.conf:
server {
    listen 443 ssl;
    server_name api.example.com;
    location / {
        proxy_pass http://127.0.0.1:8080/api/;
    }
}
# configuration file /etc/nginx/conf.d/other.conf:
server {
    listen 8080;
    return 444;
}
`
	got := parseNginxServersFromDump(dump, "/etc/nginx/conf.d", "/etc/nginx", nil)
	if len(got) != 3 {
		t.Fatalf("expected 3 servers, got %d: %#v", len(got), got)
	}

	byName := map[string]NginxServerInfo{}
	for _, s := range got {
		byName[s.ServerNames[0]] = s
	}

	static := byName["static.example.com"]
	if static.Type != "static" || static.Root != "/var/www/static" {
		t.Fatalf("unexpected static server: %#v", static)
	}

	proxy := byName["api.example.com"]
	if proxy.Type != "proxy" || proxy.ProxyHost != "127.0.0.1" || proxy.ProxyPort != "8080" {
		t.Fatalf("unexpected proxy server: %#v", proxy)
	}

	other := byName["_"]
	if other.Type != "other" {
		t.Fatalf("unexpected other server: %#v", other)
	}
}

func TestBuildNginxServerInfoLocationRoot(t *testing.T) {
	block := `
server {
    listen 80;
    server_name www.example.com;
    location / {
        root /usr/share/nginx/html;
    }
}
`
	info := buildNginxServerInfo(block, "/etc/nginx/conf.d/site.conf", "/etc/nginx", nil)
	if info.Type != "static" || info.Root != "/usr/share/nginx/html" {
		t.Fatalf("unexpected server info: %#v", info)
	}
}

func TestParseNginxProxyTarget(t *testing.T) {
	cases := []struct {
		raw          string
		host, port   string
		display      string
	}{
		{"http://127.0.0.1:8080/", "127.0.0.1", "8080", "127.0.0.1:8080"},
		{"http://192.168.1.10:3000/api", "192.168.1.10", "3000", "192.168.1.10:3000"},
		{"http://backend", "backend", "", "backend"},
		{"unix:/var/run/php.sock", "", "", "unix:/var/run/php.sock"},
	}
	for _, c := range cases {
		host, port, display := parseNginxProxyTarget(c.raw)
		if host != c.host || port != c.port || display != c.display {
			t.Fatalf("parseNginxProxyTarget(%q) = (%q,%q,%q), want (%q,%q,%q)",
				c.raw, host, port, display, c.host, c.port, c.display)
		}
	}
}

func TestMergeNginxServersHTTPAndHTTPS(t *testing.T) {
	dump := `
# configuration file /etc/nginx/conf.d/site.conf:
server {
    listen 80;
    server_name xhwebtest.xhkjedu.com;
    return 301 https://$host$request_uri;
}
server {
    listen 443 ssl;
    server_name xhwebtest.xhkjedu.com;
    root /data/web_front/xh_webtest/xhwebtest;
}
`
	servers := parseNginxServersFromDump(dump, "/etc/nginx/conf.d", "/etc/nginx", nil)
	servers = mergeNginxServers(servers)
	if len(servers) != 1 {
		t.Fatalf("expected 1 merged server, got %d: %#v", len(servers), servers)
	}
	s := servers[0]
	if s.Type != "static" {
		t.Fatalf("expected static type, got %q", s.Type)
	}
	if len(s.Sites) != 1 {
		t.Fatalf("expected 1 site line, got %d: %#v", len(s.Sites), s.Sites)
	}
	if s.Sites[0].Target != "/data/web_front/xh_webtest/xhwebtest" {
		t.Fatalf("unexpected site target: %q", s.Sites[0].Target)
	}
	if len(s.Listen) != 2 || s.Listen[0] != "80" || s.Listen[1] != "443 ssl" {
		t.Fatalf("unexpected listen: %#v", s.Listen)
	}
}

func TestMergeNginxServersByFileMixed(t *testing.T) {
	dump := `
# configuration file /etc/nginx/conf.d/mixed.conf:
server {
    listen 443 ssl;
    server_name web.example.com;
    root /var/www/web;
}
server {
    listen 443 ssl;
    server_name api.example.com;
    location / {
        proxy_pass http://127.0.0.1:8080/;
    }
}
`
	servers := parseNginxServersFromDump(dump, "/etc/nginx/conf.d", "/etc/nginx", nil)
	servers = mergeNginxServers(servers)
	if len(servers) != 1 {
		t.Fatalf("expected 1 merged file record, got %d: %#v", len(servers), servers)
	}
	s := servers[0]
	if s.Type != "all" {
		t.Fatalf("expected all type, got %q", s.Type)
	}
	if len(s.Sites) != 2 {
		t.Fatalf("expected 2 site lines, got %d: %#v", len(s.Sites), s.Sites)
	}
	var staticSite, proxySite *NginxServerSiteLine
	for i := range s.Sites {
		switch s.Sites[i].Type {
		case "static":
			staticSite = &s.Sites[i]
		case "proxy":
			proxySite = &s.Sites[i]
		}
	}
	if staticSite == nil || staticSite.Target != "/var/www/web" {
		t.Fatalf("unexpected static site: %#v", staticSite)
	}
	if proxySite == nil || len(proxySite.Targets) != 1 || proxySite.Targets[0] != "127.0.0.1:8080" {
		t.Fatalf("unexpected proxy site: %#v", proxySite)
	}
}

func TestBuildNginxServerInfoLocationAlias(t *testing.T) {
	block := `
server {
    listen 80;
    server_name dev-zystatic.xhlyedu.com;
    listen 443 ssl;
    error_page 404 /404.html;
    location = /404.html {
        root /etc/nginx/html;
        internal;
    }
    location ~ /\. {
        deny all;
    }
    location / {
        alias /data/srv/dev/xhzy/shared/uploads/;
        try_files $uri =404;
    }
    location ~* \.(pdf|zip|rar)$ {
        deny all;
    }
    location /download/ {
        alias /data/srv/dev/xhzy/shared/uploads/;
        try_files $uri =404;
    }
}
`
	info := buildNginxServerInfo(block, "/etc/nginx/conf.d/static.conf", "/etc/nginx", nil)
	if info.Type != "static" {
		t.Fatalf("expected static type, got %q", info.Type)
	}
	wantRoot := "/data/srv/dev/xhzy/shared/uploads"
	if info.Root != wantRoot {
		t.Fatalf("unexpected root: %q, want %q", info.Root, wantRoot)
	}
}

func TestBuildNginxServerInfoIgnoreErrorPageRoot(t *testing.T) {
	block := `
server {
    listen 80;
    server_name example.com;
    root /var/www/main;
    error_page 404 /404.html;
    location = /404.html {
        root /etc/nginx/html;
        internal;
    }
    location = /50x.html {
        root html;
    }
    location / {
        root /var/www/main;
        try_files $uri $uri/ /index.html;
    }
}
`
	info := buildNginxServerInfo(block, "/etc/nginx/conf.d/site.conf", "/etc/nginx", nil)
	if info.Type != "static" {
		t.Fatalf("expected static type, got %q", info.Type)
	}
	if info.Root != "/var/www/main" {
		t.Fatalf("unexpected root: %q", info.Root)
	}
}

func TestBuildNginxServerInfoOnlyErrorPageRoot(t *testing.T) {
	block := `
server {
    listen 8080;
    server_name _;
    error_page 404 /404.html;
    location = /404.html {
        root /etc/nginx/html;
        internal;
    }
}
`
	info := buildNginxServerInfo(block, "/etc/nginx/conf.d/error.conf", "/etc/nginx", nil)
	if info.Type != "other" {
		t.Fatalf("expected other type, got %q", info.Type)
	}
	if info.Root != "" {
		t.Fatalf("unexpected root: %q", info.Root)
	}
}

func TestBuildNginxServerInfoMixedStaticAndProxy(t *testing.T) {
	block := `
server {
    listen 80;
    listen 443 ssl;
    server_name dev-mistake-al-show.xhlyedu.com;
    root /data/srv/dev/mistake/frontend/mistake_ai_show/;
    location / {
        root /data/srv/dev/mistake/frontend/mistake_ai_show/;
        try_files $uri $uri/ /index.html;
    }
    location /aibaseurl/ {
        proxy_pass https://ark.cn-beijing.volces.com/api/coding/v3/;
        proxy_set_header Host ark.cn-beijing.volces.com;
    }
}
`
	info := buildNginxServerInfo(block, "/etc/nginx/conf.d/mixed.conf", "/etc/nginx", nil)
	if info.Type != "all" {
		t.Fatalf("expected all type, got %q", info.Type)
	}
	if info.Root != "/data/srv/dev/mistake/frontend/mistake_ai_show" {
		t.Fatalf("unexpected root: %q", info.Root)
	}
	if len(info.ProxyBackends) != 1 || info.ProxyBackends[0] != "ark.cn-beijing.volces.com" {
		t.Fatalf("unexpected proxy backends: %#v", info.ProxyBackends)
	}

	merged := finalizeNginxServerRecord(info)
	if merged.Type != "all" {
		t.Fatalf("expected merged all type, got %q", merged.Type)
	}
	if len(merged.Sites) != 2 {
		t.Fatalf("expected 2 site lines, got %d: %#v", len(merged.Sites), merged.Sites)
	}
	var staticSite, proxySite *NginxServerSiteLine
	for i := range merged.Sites {
		switch merged.Sites[i].Type {
		case "static":
			staticSite = &merged.Sites[i]
		case "proxy":
			proxySite = &merged.Sites[i]
		}
	}
	if staticSite == nil || staticSite.Targets[0] != "/data/srv/dev/mistake/frontend/mistake_ai_show" {
		t.Fatalf("unexpected static site: %#v", staticSite)
	}
	if proxySite == nil || proxySite.Targets[0] != "ark.cn-beijing.volces.com" {
		t.Fatalf("unexpected proxy site: %#v", proxySite)
	}
}

func TestSortNginxServersByConfigFileName(t *testing.T) {
	servers := []NginxServerInfo{
		{ConfigFile: "/etc/nginx/conf.d/z-site.conf", ServerNames: []string{"z.example.com"}},
		{ConfigFile: "/etc/nginx/conf.d/a-site.conf", ServerNames: []string{"a.example.com"}},
		{ConfigFile: "/etc/nginx/conf.d/m-site.conf", ServerNames: []string{"m.example.com"}},
	}
	sort.SliceStable(servers, func(i, j int) bool {
		a := path.Base(servers[i].ConfigFile)
		b := path.Base(servers[j].ConfigFile)
		if a != b {
			return a < b
		}
		return servers[i].ConfigFile < servers[j].ConfigFile
	})
	if path.Base(servers[0].ConfigFile) != "a-site.conf" ||
		path.Base(servers[1].ConfigFile) != "m-site.conf" ||
		path.Base(servers[2].ConfigFile) != "z-site.conf" {
		t.Fatalf("unexpected sort order: %#v", servers)
	}
}

func TestParseNginxUpstreamsFromDump(t *testing.T) {
	dump := `
upstream backend2 {
    server 192.168.1.10:8080 weight=2;
    server 192.168.1.11:8080;
    server 127.0.0.1:9000 backup;
}
# configuration file /etc/nginx/conf.d/proxy.conf:
server {
    listen 80;
    server_name api.example.com;
    location / {
        proxy_pass http://backend2/;
    }
}
`
	upstreams := parseNginxUpstreamsFromDump(dump)
	backs, ok := upstreams["backend2"]
	if !ok || len(backs) != 3 {
		t.Fatalf("unexpected upstream backend2: %#v", upstreams)
	}
	if backs[0] != "127.0.0.1:9000" || backs[1] != "192.168.1.10:8080" || backs[2] != "192.168.1.11:8080" {
		t.Fatalf("unexpected backend order: %v", backs)
	}

	servers := parseNginxServersFromDump(dump, "/etc/nginx/conf.d", "/etc/nginx", upstreams)
	if len(servers) != 1 {
		t.Fatalf("expected 1 server, got %d", len(servers))
	}
	if servers[0].ProxyTarget != "127.0.0.1:9000, 192.168.1.10:8080, 192.168.1.11:8080" {
		t.Fatalf("unexpected proxy target: %q", servers[0].ProxyTarget)
	}
	if len(servers[0].ProxyBackends) != 3 {
		t.Fatalf("unexpected proxy backends: %#v", servers[0].ProxyBackends)
	}
}

func TestExtractNginxUpstreamName(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"http://backend2/", "backend2"},
		{"http://backend2", "backend2"},
		{"http://127.0.0.1:8080/", ""},
		{"http://192.168.1.1:3000", ""},
		{"unix:/var/run/php.sock", ""},
	}
	for _, c := range cases {
		if got := extractNginxUpstreamName(c.raw); got != c.want {
			t.Fatalf("extractNginxUpstreamName(%q)=%q, want %q", c.raw, got, c.want)
		}
	}
}

func TestIsNginxFileUnderRoot(t *testing.T) {
	if !isNginxFileUnderRoot("/etc/nginx/conf.d/a.conf", "/etc/nginx/conf.d") {
		t.Fatal("expected file under root")
	}
	if isNginxFileUnderRoot("/etc/nginx/nginx.conf", "/etc/nginx/conf.d") {
		t.Fatal("expected file outside root")
	}
}
