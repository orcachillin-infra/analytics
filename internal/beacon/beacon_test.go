package beacon

import (
	"strings"
	"testing"
)

func TestScriptShape(t *testing.T) {
	if strings.Contains(Script, "`") {
		t.Fatal("script contains a backtick, which would break the Caddyfile snippet")
	}
	if strings.Contains(Script, "</script>") && !strings.HasSuffix(Script, "</script>") {
		t.Fatal("script contains a premature </script>")
	}
	for _, want := range []string{"sendBeacon", Endpoint, "doNotTrack", "viewport", "screen", "referrer"} {
		if !strings.Contains(Script, want) {
			t.Errorf("script missing %q", want)
		}
	}
	if !strings.HasSuffix(Replacement, "</body>") {
		t.Fatal("replacement must end with </body>")
	}
}
