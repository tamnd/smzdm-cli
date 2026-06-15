package smzdm

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "smzdm" {
		t.Errorf("Scheme = %q, want smzdm", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "smzdm" {
		t.Errorf("Identity.Binary = %q, want smzdm", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"https://www.smzdm.com/p/12345678/", "deal", "12345678"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("deal", "12345678")
	want := "https://www.smzdm.com/p/12345678/"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	info, ok := h.Domain("smzdm")
	if !ok {
		t.Fatal("smzdm domain not registered")
	}
	if info.Identity.Binary != "smzdm" {
		t.Errorf("Binary = %q, want smzdm", info.Identity.Binary)
	}
}
