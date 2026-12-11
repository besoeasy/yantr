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

func TestNormalizeIP2LocationIO(t *testing.T) {
	raw := decodeIPResponse(t, `{"ip":"8.8.8.8","country_code":"US","country_name":"United States of America","region_name":"California","city_name":"Mountain View","latitude":37.38605,"longitude":-122.08385,"zip_code":"94043","time_zone":"-08:00","asn":"15169","as":"Google LLC","is_proxy":false}`)

	id := normalizeIPResponse("ip2location.io", raw, "2026-12-07T00:00:00Z")
	if id == nil {
		t.Fatal("got nil identity")
	}
	if id.IP != "8.8.8.8" || id.City != "Mountain View" || id.Region != "California" || id.Country != "United States of America" {
		t.Errorf("unexpected location: %+v", id)
	}
	if id.ISP != "Google LLC" || id.Org != "Google LLC" {
		t.Errorf("unexpected network: %+v", id)
	}
}

func TestNormalizeIP2LocationIONullFields(t *testing.T) {
	raw := decodeIPResponse(t, `{"ip":"10.0.0.1","country_code":null,"country_name":null,"region_name":null,"city_name":null,"asn":null,"as":null,"is_proxy":false}`)

	id := normalizeIPResponse("ip2location.io", raw, "2026-12-07T00:00:00Z")
	if id == nil {
		t.Fatal("got nil identity")
	}
	if id.City != "" || id.Region != "" || id.Country != "" || id.ISP != "" {
		t.Errorf("null fields should stay empty: %+v", id)
	}
}

func TestNormalizeIP2LocationIOError(t *testing.T) {
	raw := decodeIPResponse(t, `{"error":{"error_code":10000,"error_message":"Invalid API key."}}`)

	if id := normalizeIPResponse("ip2location.io", raw, "2026-12-07T00:00:00Z"); id != nil {
		t.Errorf("an error answer should give no identity, got %+v", id)
	}
}
