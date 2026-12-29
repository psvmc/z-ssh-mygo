package terminal

import (
	"testing"
)

func TestParseNginxSSLCertificates(t *testing.T) {
	dump := `
# configuration file /etc/nginx/nginx.conf:
http {
}
# configuration file /etc/nginx/conf.d/a.conf:
server {
    ssl_certificate /etc/letsencrypt/live/a.example/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/a.example/privkey.pem;
}
# configuration file /etc/nginx/conf.d/b.conf:
server {
    ssl_certificate "/etc/ssl/certs/shared.pem";
    ssl_certificate /etc/letsencrypt/live/a.example/fullchain.pem;
}
# configuration file /etc/nginx/conf.d/skip.conf:
server {
    ssl_certificate $ssl_cert;
    ssl_trusted_certificate /etc/ssl/certs/ca.pem;
}
`
	got := parseNginxSSLCertificates(dump, "/etc/nginx")
	if len(got) != 2 {
		t.Fatalf("expected 2 certs, got %d: %#v", len(got), got)
	}
	a := got["/etc/letsencrypt/live/a.example/fullchain.pem"]
	if len(a) != 2 {
		t.Fatalf("expected 2 configs for a.example, got %v", a)
	}
	shared := got["/etc/ssl/certs/shared.pem"]
	if len(shared) != 1 || shared[0] != "/etc/nginx/conf.d/b.conf" {
		t.Fatalf("unexpected shared configs: %v", shared)
	}
}

func TestCertDisplayName(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"/etc/letsencrypt/live/example.com/fullchain.pem", "example.com"},
		{"/etc/ssl/certs/my-site.crt", "my-site"},
		{"/opt/certs/wildcard.pem", "wildcard"},
	}
	for _, c := range cases {
		if got := certDisplayName(c.path); got != c.want {
			t.Fatalf("certDisplayName(%q)=%q, want %q", c.path, got, c.want)
		}
	}
}

func TestParseOpenSSLCertBlock(t *testing.T) {
	body := `notAfter=Dec  1 12:00:00 2026 GMT
subject=CN = example.com
X509v3 Subject Alternative Name:
    DNS:example.com, DNS:www.example.com
STATUS=ok
`
	info := parseOpenSSLCertBlock(body)
	if !info.Valid || info.Expired {
		t.Fatalf("expected valid cert, got %+v", info)
	}
	if info.ExpireAt == "" {
		t.Fatal("expected expire_at")
	}
	if len(info.Domains) != 2 {
		t.Fatalf("expected 2 domains, got %v", info.Domains)
	}
}

func TestParseNginxCertScanNoCert(t *testing.T) {
	dump := `
# configuration file /etc/nginx/nginx.conf:
http {
}
# configuration file /etc/nginx/conf.d/ssl.conf:
server {
    listen 443 ssl;
    ssl_certificate /etc/ssl/a.pem;
}
# configuration file /etc/nginx/conf.d/http-only.conf:
server {
    listen 80;
    server_name example.com;
}
# configuration file /etc/nginx/conf.d/skip.conf:
server {
    ssl_certificate $ssl_cert;
}
`
	certs, noCert := parseNginxCertScan(dump, "/etc/nginx")
	if len(certs) != 1 {
		t.Fatalf("expected 1 cert, got %d: %#v", len(certs), certs)
	}
	if len(noCert) != 2 {
		t.Fatalf("expected 2 no-cert configs, got %v", noCert)
	}
	sorted := uniqueSorted(noCert)
	if sorted[0] != "/etc/nginx/conf.d/http-only.conf" || sorted[1] != "/etc/nginx/conf.d/skip.conf" {
		t.Fatalf("unexpected no-cert list: %v", sorted)
	}
}

func TestNormalizeNginxConfRoot(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "/etc/nginx/conf.d"},
		{"  ", "/etc/nginx/conf.d"},
		{"/etc/nginx/sites-enabled", "/etc/nginx/sites-enabled"},
		{"etc/nginx/conf.d", "/etc/nginx/conf.d"},
		{"/", "/etc/nginx/conf.d"},
	}
	for _, c := range cases {
		if got := NormalizeNginxConfRoot(c.in); got != c.want {
			t.Fatalf("NormalizeNginxConfRoot(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

func TestExtractSSLCertificatePath(t *testing.T) {
	cases := []struct {
		line string
		want string
	}{
		{`ssl_certificate /a/b.pem;`, "/a/b.pem"},
		{`  ssl_certificate "/a/b c.pem";`, "/a/b c.pem"},
		{`ssl_certificate_key /a/key.pem;`, ""},
		{`ssl_certificate $var;`, ""},
		{`# ssl_certificate /a.pem;`, ""},
	}
	for _, c := range cases {
		if got := extractSSLCertificatePath(c.line); got != c.want {
			t.Fatalf("extract(%q)=%q, want %q", c.line, got, c.want)
		}
	}
}
