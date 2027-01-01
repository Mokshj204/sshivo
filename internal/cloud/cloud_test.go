package cloud

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// fake replaces the internet: it answers every request with f and never touches the network.
type fake func(r *http.Request, body string) (int, string)

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	code, out := f(r, string(body))
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Header: http.Header{}, Body: io.NopCloser(strings.NewReader(out)), Request: r}, nil
}

func use(t *testing.T, f fake) {
	t.Helper()
	old := httpc.Transport
	httpc.Transport = f
	t.Cleanup(func() { httpc.Transport = old })
}

func TestDigitalOcean(t *testing.T) {
	use(t, func(r *http.Request, _ string) (int, string) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("auth header %q", r.Header.Get("Authorization"))
		}
		if r.URL.Query().Get("page") == "2" {
			return 200, `{"droplets":[{"id":2,"name":"db","networks":{"v4":[{"ip_address":"10.0.0.2","type":"private"}]}}]}`
		}
		return 200, `{"droplets":[{"id":1,"name":"web","status":"active","tags":["prod"],"region":{"slug":"ams3"},
			"networks":{"v4":[{"ip_address":"10.0.0.1","type":"private"},{"ip_address":"1.2.3.4","type":"public"}]}}],
			"links":{"pages":{"next":"https://api.digitalocean.com/v2/droplets?page=2"}}}`
	})
	got, err := DigitalOcean(context.Background(), "tok")
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	if w := got[0]; w.ID != "1" || w.Address != "1.2.3.4" || w.Private != "10.0.0.1" || w.Region != "ams3" || w.State != "active" {
		t.Errorf("web: %+v", w)
	}
	if _, ok := got[0].Tags["prod"]; !ok {
		t.Error("tag missing")
	}
	if got[1].Address != "10.0.0.2" {
		t.Errorf("a server without a public address should use the private one: %+v", got[1])
	}
}

const ec2Page = `<r><reservationSet><item><instancesSet>
<item><instanceId>i-1</instanceId><instanceState><name>running</name></instanceState><ipAddress>1.1.1.1</ipAddress><privateIpAddress>10.0.0.1</privateIpAddress>
<tagSet><item><key>Name</key><value>web</value></item></tagSet></item>
<item><instanceId>i-gone</instanceId><instanceState><name>terminated</name></instanceState></item>
</instancesSet></item></reservationSet>%NEXT%</r>`

func TestAWS(t *testing.T) {
	auth := regexp.MustCompile(`^AWS4-HMAC-SHA256 Credential=AKID/\d{8}/[a-z0-9-]+/ec2/aws4_request, SignedHeaders=content-type;host;x-amz-date;x-amz-security-token, Signature=[0-9a-f]{64}$`)
	use(t, func(r *http.Request, body string) (int, string) {
		if a := r.Header.Get("Authorization"); !auth.MatchString(a) {
			t.Errorf("auth header %q", a)
		}
		for _, v := range append(r.Header.Values("Authorization"), body, r.URL.String()) {
			if strings.Contains(v, "SECRET") {
				t.Error("the secret key was sent")
			}
		}
		q, _ := url.ParseQuery(body)
		switch {
		case q.Get("Action") == "DescribeRegions":
			return 200, `<r><regionInfo><item><regionName>eu-west-1</regionName></item><item><regionName>us-west-2</regionName></item></regionInfo></r>`
		case strings.Contains(r.URL.Host, "us-west-2"):
			return 403, "not enabled"
		case q.Get("NextToken") == "more":
			return 200, strings.NewReplacer("i-1", "i-2", "<key>Name</key>", "<key>Other</key>", "%NEXT%", "").Replace(ec2Page)
		}
		return 200, strings.Replace(ec2Page, "%NEXT%", "<nextToken>more</nextToken>", 1)
	})
	got, err := AWS(context.Background(), "AKID", "SECRET", "session", "")
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v (want i-1 and i-2; one failing region must not hide the rest)", got, err)
	}
	if got[0].Name != "web" || got[0].Region != "eu-west-1" || got[0].Address != "1.1.1.1" {
		t.Errorf("first: %+v", got[0])
	}
	if got[1].Name != "i-2" {
		t.Errorf("without a Name tag the ID should be used: %+v", got[1])
	}
	if _, err := AWS(context.Background(), "AKID", "SECRET", "session", "us-west-2"); err == nil {
		t.Error("the error of the one region that was asked for is hidden")
	}
}

func TestAzure(t *testing.T) {
	use(t, func(r *http.Request, body string) (int, string) {
		switch {
		case r.URL.Host == "login.microsoftonline.com":
			if q, _ := url.ParseQuery(body); q.Get("client_secret") != "s" || q.Get("grant_type") != "client_credentials" {
				t.Errorf("sign-in body %q", body)
			}
			return 200, `{"access_token":"at"}`
		case r.Header.Get("Authorization") != "Bearer at":
			return 401, "no token"
		case strings.Contains(r.URL.Path, "publicIPAddresses"):
			return 200, `{"value":[{"id":"/IP/One","properties":{"ipAddress":"5.6.7.8"}}]}`
		case strings.Contains(r.URL.Path, "networkInterfaces"):
			return 200, `{"value":[{"id":"/nic/one","properties":{"ipConfigurations":[{"properties":{"privateIPAddress":"10.1.0.4","publicIPAddress":{"id":"/ip/ONE"}}}]}}]}`
		}
		return 200, `{"value":[{"id":"vm1","name":"app","location":"westeurope","properties":{"networkProfile":{"networkInterfaces":[{"id":"/NIC/One"}]}}}]}`
	})
	got, err := Azure(context.Background(), "t", "c", "s", "sub")
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	// Azure mixes upper and lower case in resource IDs.
	if v := got[0]; v.Name != "app" || v.Address != "5.6.7.8" || v.Private != "10.1.0.4" || v.Region != "westeurope" {
		t.Errorf("%+v", v)
	}
}

func TestProviderErrorsAreReported(t *testing.T) {
	use(t, func(*http.Request, string) (int, string) { return 401, "bad credentials " + strings.Repeat("x", 1000) })
	ctx := context.Background()
	for name, call := range map[string]func() ([]Instance, error){
		"DigitalOcean": func() ([]Instance, error) { return DigitalOcean(ctx, "t") },
		"AWS":          func() ([]Instance, error) { return AWS(ctx, "a", "s", "", "eu-west-1") },
		"Azure":        func() ([]Instance, error) { return Azure(ctx, "t", "c", "s", "sub") },
	} {
		if _, err := call(); err == nil || !strings.Contains(err.Error(), "bad credentials") || len(err.Error()) > 500 {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, call := range map[string]func() ([]Instance, error){
		"DigitalOcean": func() ([]Instance, error) { return DigitalOcean(ctx, "") },
		"AWS":          func() ([]Instance, error) { return AWS(ctx, "a", "", "", "") },
		"Azure":        func() ([]Instance, error) { return Azure(ctx, "t", "c", "s", "") },
	} {
		if _, err := call(); err == nil || strings.Contains(err.Error(), "bad credentials") {
			t.Errorf("%s with missing details: %v", name, err)
		}
	}
}
