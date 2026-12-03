package config

import "testing"

func TestParseTrustedProxiesEnv(t *testing.T) {
	if got := parseTrustedProxiesEnv(""); got != nil {
		t.Fatalf("empty env should return nil, got %#v", got)
	}
	if got := parseTrustedProxiesEnv(" ,  , "); got != nil {
		t.Fatalf("blank items should return nil, got %#v", got)
	}
	got := parseTrustedProxiesEnv(" 127.0.0.1 , 10.0.0.0/8 ,, ::1 ")
	want := []string{"127.0.0.1", "10.0.0.0/8", "::1"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestParseMaxUploadBytesEnv(t *testing.T) {
	const defaultBytes = int64(10240) * 1024 * 1024
	if got := parseMaxUploadBytesEnv(""); got != defaultBytes {
		t.Fatalf("empty env = %d, want %d", got, defaultBytes)
	}
	if got := parseMaxUploadBytesEnv("-5"); got != defaultBytes {
		t.Fatalf("negative env = %d, want %d", got, defaultBytes)
	}
	if got := parseMaxUploadBytesEnv("abc"); got != defaultBytes {
		t.Fatalf("invalid env = %d, want %d", got, defaultBytes)
	}
	if got := parseMaxUploadBytesEnv("512"); got != 512*1024*1024 {
		t.Fatalf("512MB = %d, want %d", got, 512*1024*1024)
	}
}
