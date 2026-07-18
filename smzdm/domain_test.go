package smzdm

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and host wiring. The client HTTP behaviour is covered in smzdm_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "smzdm" {
		t.Errorf("Scheme = %q, want smzdm", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want first element %s", info.Hosts, Host)
	}
	if info.Identity.Binary != "smzdm" {
		t.Errorf("Identity.Binary = %q, want smzdm", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	typ, id, err := Domain{}.Classify("12345678")
	if err != nil || typ != "deal" || id != "12345678" {
		t.Errorf("Classify = (%q, %q, %v), want (deal, 12345678, nil)", typ, id, err)
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify empty input: want error, got nil")
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("deal", "12345678")
	want := "https://www.smzdm.com/p/12345678/"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "id")
	if err == nil {
		t.Error("Locate unknown type: want error, got nil")
	}
}

// TestHostWiring mounts the driver in a kit Host and checks registration.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	got, err := h.ResolveOn("smzdm", "99887766")
	if err != nil || got.String() != "smzdm://deal/99887766" {
		t.Errorf("ResolveOn = (%q, %v), want smzdm://deal/99887766", got.String(), err)
	}
}
