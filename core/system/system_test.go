package system

import (
	"encoding/json"
	"testing"
)

func decodeIPResponse(t *testing.T, body string) map[string]interface{} {
	t.Helper()
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestNormalizeInternetData(t *testing.T) {
	raw := decodeIPResponse(t, `{"ip":"1.1.1.1","is_bogon":false,"is_tor":false,"location":{"country":"AU","country_name":"Australia"},"asn":{"asn":13335,"name":"Cloudflare, Inc.","domain":"cloudflare.com"},"hostname":"one.one.one.one"}`)

	id := normalizeIPResponse("internetdata.io", raw, "2026-11-30T00:00:00Z")
	if id == nil {
		t.Fatal("got nil identity")
	}
	if id.IP != "1.1.1.1" || id.Country != "Australia" || id.ISP != "Cloudflare, Inc." || id.Org != "Cloudflare, Inc." {
		t.Errorf("unexpected identity: %+v", id)
	}
	if id.City != "" || id.Region != "" {
		t.Errorf("city and region should stay empty: %+v", id)
	}
}

func TestNormalizeInternetDataBogon(t *testing.T) {
	raw := decodeIPResponse(t, `{"ip":"10.0.0.1","is_bogon":true}`)

	if id := normalizeIPResponse("internetdata.io", raw, "2026-11-30T00:00:00Z"); id != nil {
		t.Errorf("a bogon answer should give no identity, got %+v", id)
	}
}
