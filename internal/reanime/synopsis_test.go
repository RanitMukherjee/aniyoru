package reanime

import "testing"

func TestParseSynopsis(t *testing.T) {
	page := `<div data-rn-synopsis><p itemprop="description" class="x">The &quot;Pirate King&quot;
	and <br> more.</p></div>`
	if got, want := parseSynopsis(page), `The "Pirate King" and more.`; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := parseSynopsis("<p>none</p>"); got != "" {
		t.Fatalf("got %q", got)
	}
}
