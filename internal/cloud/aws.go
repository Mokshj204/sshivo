package cloud

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

func hmacSHA(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

// ec2Call performs a signed (SigV4) EC2 Query API request.
func ec2Call(ctx context.Context, region, access, secret, token string, params url.Values) ([]byte, error) {
	host := "ec2." + region + ".amazonaws.com"
	body := params.Encode()
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	day := now.Format("20060102")
	scope := day + "/" + region + "/ec2/aws4_request"

	hdrs := map[string]string{
		"content-type": "application/x-www-form-urlencoded; charset=utf-8",
		"host":         host,
		"x-amz-date":   amzDate,
	}
	if token != "" {
		hdrs["x-amz-security-token"] = token
	}
	names := make([]string, 0, len(hdrs))
	for k := range hdrs {
		names = append(names, k)
	}
	sort.Strings(names)
	var canon strings.Builder
	for _, k := range names {
		canon.WriteString(k + ":" + hdrs[k] + "\n")
	}
	signed := strings.Join(names, ";")
	sum := sha256.Sum256([]byte(body))
	creq := "POST\n/\n\n" + canon.String() + "\n" + signed + "\n" + hex.EncodeToString(sum[:])
	csum := sha256.Sum256([]byte(creq))
	sts := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(csum[:])

	k := hmacSHA([]byte("AWS4"+secret), day)
	k = hmacSHA(k, region)
	k = hmacSHA(k, "ec2")
	k = hmacSHA(k, "aws4_request")
	sig := hex.EncodeToString(hmacSHA(k, sts))

	req, err := http.NewRequestWithContext(ctx, "POST", "https://"+host+"/", strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	for name, v := range hdrs {
		if name != "host" {
			req.Header.Set(name, v)
		}
	}
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+access+"/"+scope+", SignedHeaders="+signed+", Signature="+sig)
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	return readBody(resp)
}

type ec2Instances struct {
	NextToken    string `xml:"nextToken"`
	Reservations []struct {
		Instances []struct {
			ID        string `xml:"instanceId"`
			State     string `xml:"instanceState>name"`
			PublicIP  string `xml:"ipAddress"`
			PrivateIP string `xml:"privateIpAddress"`
			Zone      string `xml:"placement>availabilityZone"`
			Tags      []struct {
				Key   string `xml:"key"`
				Value string `xml:"value"`
			} `xml:"tagSet>item"`
		} `xml:"instancesSet>item"`
	} `xml:"reservationSet>item"`
}

// AWS lists EC2 instances. With an empty region it scans every enabled region.
func AWS(ctx context.Context, access, secret, token, region string) ([]Instance, error) {
	if access == "" || secret == "" {
		return nil, errors.New("an access key ID and secret access key are required")
	}
	regions := []string{region}
	if region == "" {
		b, err := ec2Call(ctx, "us-east-1", access, secret, token, url.Values{"Action": {"DescribeRegions"}, "Version": {"2016-11-15"}})
		if err != nil {
			return nil, err
		}
		var r struct {
			Regions []string `xml:"regionInfo>item>regionName"`
		}
		if err := xml.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		regions = r.Regions
	}

	var out []Instance
	for _, rg := range regions {
		next := ""
		for {
			p := url.Values{"Action": {"DescribeInstances"}, "Version": {"2016-11-15"}, "MaxResults": {"1000"}}
			if next != "" {
				p.Set("NextToken", next)
			}
			b, err := ec2Call(ctx, rg, access, secret, token, p)
			if err != nil {
				if region == "" {
					break // one region failing should not hide the others
				}
				return nil, err
			}
			var r ec2Instances
			if err := xml.Unmarshal(b, &r); err != nil {
				return nil, err
			}
			for _, res := range r.Reservations {
				for _, i := range res.Instances {
					if i.State == "terminated" {
						continue
					}
					in := Instance{Provider: "aws", ID: i.ID, Region: rg, State: i.State, Address: i.PublicIP, Private: i.PrivateIP, Tags: map[string]string{}}
					for _, t := range i.Tags {
						in.Tags[t.Key] = t.Value
						if t.Key == "Name" {
							in.Name = t.Value
						}
					}
					if in.Name == "" {
						in.Name = i.ID
					}
					if in.Address == "" {
						in.Address = in.Private
					}
					out = append(out, in)
				}
			}
			if r.NextToken == "" {
				break
			}
			next = r.NextToken
		}
	}
	return out, nil
}
