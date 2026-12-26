package extractors

import (
	"context"
	"testing"
)

func TestSafeURLAndSchemeValidation(t *testing.T) {
	bad := []string{
		"",
		"--script=/tmp/evil.lua",
		"file:///etc/passwd",
		"smb://192.168.1.1/a.mp4",
		`\\attacker.com\leak`,
		"javascript:alert(1)",
		"http://example.com/file:secret",
	}
	for _, u := range bad {
		if IsSafeHTTPURL(u) {
			t.Errorf("expected unsafe URL %q to be rejected", u)
		}
	}
	if !IsSafeHTTPURL("https://a1.mp4upload.com:183/d/abc/video.mp4") {
		t.Error("expected valid https mp4 URL to pass")
	}
}

func TestStreamwishUnpackAndDirectDetection(t *testing.T) {
	packed := "eval(function(p,a,c,k,e,d){return p}('0://1.2/3.4',5,5,'https|server|com|video|m3u8'.split('|')))"
	if got := UnpackPackedJS(packed); got != "https://server.com/video.m3u8" {
		t.Fatalf("got %q", got)
	}

	src := Resolve(context.Background(), "https://cdn.example.com/ep1.mp4", "", false)
	if src == nil || src.ServerName != "direct" {
		t.Fatalf("expected direct stream, got %+v", src)
	}
	if Resolve(context.Background(), "https://mega.nz/embed/abc", "", false) != nil {
		t.Fatal("mega.nz must not resolve as generic")
	}
}
