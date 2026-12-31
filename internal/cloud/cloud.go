// Package cloud lists servers from cloud providers so they can be imported as
// hosts. It talks to the providers' REST APIs directly (no heavy SDKs).
package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Instance is a server found at a provider.
type Instance struct {
	Provider string            `json:"provider"`
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Address  string            `json:"address"` // public IP, or private if there is no public one
	Private  string            `json:"private"`
	Region   string            `json:"region"`
	State    string            `json:"state"`
	Tags     map[string]string `json:"tags"`
}

var httpc = &http.Client{Timeout: 30 * time.Second}

func readBody(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(b))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("%s: %s", resp.Status, msg)
	}
	return b, nil
}

func getJSON(ctx context.Context, u string, headers map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpc.Do(req)
	if err != nil {
		return err
	}
	b, err := readBody(resp)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// ---- DigitalOcean ----

func DigitalOcean(ctx context.Context, token string) ([]Instance, error) {
	if token == "" {
		return nil, errors.New("enter a DigitalOcean API token")
	}
	var out []Instance
	next := "https://api.digitalocean.com/v2/droplets?per_page=200"
	for next != "" {
		var r struct {
			Droplets []struct {
				ID     int64    `json:"id"`
				Name   string   `json:"name"`
				Status string   `json:"status"`
				Tags   []string `json:"tags"`
				Region struct {
					Slug string `json:"slug"`
				} `json:"region"`
				Networks struct {
					V4 []struct {
						IP   string `json:"ip_address"`
						Type string `json:"type"`
					} `json:"v4"`
				} `json:"networks"`
			} `json:"droplets"`
			Links struct {
				Pages struct {
					Next string `json:"next"`
				} `json:"pages"`
			} `json:"links"`
		}
		if err := getJSON(ctx, next, map[string]string{"Authorization": "Bearer " + token}, &r); err != nil {
			return nil, err
		}
		for _, d := range r.Droplets {
			in := Instance{Provider: "digitalocean", ID: fmt.Sprint(d.ID), Name: d.Name, Region: d.Region.Slug, State: d.Status, Tags: map[string]string{}}
			for _, t := range d.Tags {
				in.Tags[t] = ""
			}
			for _, n := range d.Networks.V4 {
				if n.Type == "public" && in.Address == "" {
					in.Address = n.IP
				}
				if n.Type == "private" && in.Private == "" {
					in.Private = n.IP
				}
			}
			if in.Address == "" {
				in.Address = in.Private
			}
			out = append(out, in)
		}
		next = r.Links.Pages.Next
	}
	return out, nil
}

// ---- Azure ----

func Azure(ctx context.Context, tenant, clientID, secret, subscription string) ([]Instance, error) {
	if tenant == "" || clientID == "" || secret == "" || subscription == "" {
		return nil, errors.New("tenant, client ID, client secret and subscription ID are all required")
	}
	form := url.Values{
		"grant_type": {"client_credentials"}, "client_id": {clientID},
		"client_secret": {secret}, "scope": {"https://management.azure.com/.default"},
	}
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://login.microsoftonline.com/"+url.PathEscape(tenant)+"/oauth2/v2.0/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	b, err := readBody(resp)
	if err != nil {
		return nil, fmt.Errorf("Azure sign-in failed: %w", err)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(b, &tok); err != nil || tok.AccessToken == "" {
		return nil, errors.New("Azure sign-in returned no token")
	}
	hdr := map[string]string{"Authorization": "Bearer " + tok.AccessToken}
	base := "https://management.azure.com/subscriptions/" + url.PathEscape(subscription) + "/providers/"

	type page[T any] struct {
		Value    []T    `json:"value"`
		NextLink string `json:"nextLink"`
	}
	listAll := func(u string, each func(json.RawMessage)) error {
		for u != "" {
			var p page[json.RawMessage]
			if err := getJSON(ctx, u, hdr, &p); err != nil {
				return err
			}
			for _, v := range p.Value {
				each(v)
			}
			u = p.NextLink
		}
		return nil
	}

	publicIPs := map[string]string{} // resource id (lowercase) -> address
	if err := listAll(base+"Microsoft.Network/publicIPAddresses?api-version=2023-09-01", func(m json.RawMessage) {
		var v struct {
			ID         string `json:"id"`
			Properties struct {
				IPAddress string `json:"ipAddress"`
			} `json:"properties"`
		}
		if json.Unmarshal(m, &v) == nil {
			publicIPs[strings.ToLower(v.ID)] = v.Properties.IPAddress
		}
	}); err != nil {
		return nil, err
	}

	type nicInfo struct{ public, private string }
	nics := map[string]nicInfo{}
	if err := listAll(base+"Microsoft.Network/networkInterfaces?api-version=2023-09-01", func(m json.RawMessage) {
		var v struct {
			ID         string `json:"id"`
			Properties struct {
				IPConfigurations []struct {
					Properties struct {
						PrivateIP string `json:"privateIPAddress"`
						PublicIP  struct {
							ID string `json:"id"`
						} `json:"publicIPAddress"`
					} `json:"properties"`
				} `json:"ipConfigurations"`
			} `json:"properties"`
		}
		if json.Unmarshal(m, &v) != nil {
			return
		}
		var ni nicInfo
		for _, c := range v.Properties.IPConfigurations {
			if ni.private == "" {
				ni.private = c.Properties.PrivateIP
			}
			if ni.public == "" && c.Properties.PublicIP.ID != "" {
				ni.public = publicIPs[strings.ToLower(c.Properties.PublicIP.ID)]
			}
		}
		nics[strings.ToLower(v.ID)] = ni
	}); err != nil {
		return nil, err
	}

	var out []Instance
	err = listAll(base+"Microsoft.Compute/virtualMachines?api-version=2024-03-01", func(m json.RawMessage) {
		var v struct {
			ID, Name, Location string
			Tags               map[string]string `json:"tags"`
			Properties         struct {
				NetworkProfile struct {
					Interfaces []struct {
						ID string `json:"id"`
					} `json:"networkInterfaces"`
				} `json:"networkProfile"`
			} `json:"properties"`
		}
		if json.Unmarshal(m, &v) != nil {
			return
		}
		in := Instance{Provider: "azure", ID: v.ID, Name: v.Name, Region: v.Location, Tags: v.Tags}
		for _, n := range v.Properties.NetworkProfile.Interfaces {
			ni := nics[strings.ToLower(n.ID)]
			if in.Address == "" {
				in.Address = ni.public
			}
			if in.Private == "" {
				in.Private = ni.private
			}
		}
		if in.Address == "" {
			in.Address = in.Private
		}
		out = append(out, in)
	})
	return out, err
}
