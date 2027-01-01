package caddytail

import "testing"

const sample = `{"level":"info","ts":1767225600.25,"logger":"http.log.access.log0","msg":"handled request","request":{"remote_ip":"9.9.9.9","remote_port":"54321","client_ip":"1.2.3.4","proto":"HTTP/2.0","method":"GET","host":"blog.orcachill.in","uri":"/posts/hello?ref=home","headers":{"User-Agent":["Mozilla/5.0 (X11; Linux x86_64) Chrome/120.0 Safari/537.36"],"Referer":["https://example.com/"],"Accept":["text/html"]}},"status":200,"bytes_read":0,"size":4821,"duration":0.0125,"resp_headers":{}}`

func TestParseLine(t *testing.T) {
	row, ok := ParseLine([]byte(sample), "salt")
	if !ok {
		t.Fatal("expected ok")
	}
	if row.Host != "blog.orcachill.in" || row.Path != "/posts/hello" || row.Query != "ref=home" {
		t.Errorf("host/path/query: %+v", row)
	}
	if row.Status != 200 || row.BytesWritten != 4821 || row.DurationMs != 13 {
		t.Errorf("status/bytes/duration: %+v", row)
	}
	if row.Browser != "Chrome" || row.OS != "Linux" || row.IsBot {
		t.Errorf("ua parse: %+v", row)
	}
	if row.Referer != "https://example.com/" {
		t.Errorf("referer: %q", row.Referer)
	}
	if row.TS.Unix() != 1767225600 {
		t.Errorf("ts: %v", row.TS)
	}
	// hashed, not raw
	if row.IPHash == "1.2.3.4" || row.IPHash == "" {
		t.Errorf("ip hash: %q", row.IPHash)
	}
	if HashIP("1.2.3.4", "salt") != row.IPHash {
		t.Error("ip hash not deterministic")
	}
	if HashIP("1.2.3.4", "salt") == HashIP("1.2.3.4", "other") {
		t.Error("salt ignored")
	}
}

func TestParseLineSkips(t *testing.T) {
	if _, ok := ParseLine([]byte(`{"msg":"something else"}`), "salt"); ok {
		t.Error("non-request line should be skipped")
	}
	if _, ok := ParseLine([]byte(`not json`), "salt"); ok {
		t.Error("bad json should be skipped")
	}
}
