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

func TestParsePreviewAndCardID(t *testing.T) {
	if got, want := parsePreview(`<div class="desc mt-3 x">A &quot;pirate&quot;...</div>`), `A "pirate"...`; got != want {
		t.Fatalf("preview = %q, want %q", got, want)
	}
	cards := parseAnimeCards(`<div class="aitem x"><a href="https://h/anime/one"></a>
	<div class="favourite user-bookmark dropdown" data-id="90"></div></div>`)
	if len(cards) != 1 || cards[0].ID != "90" {
		t.Fatalf("cards = %+v", cards)
	}
}
