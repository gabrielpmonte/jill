package main

import (
	"net/url"
	"strings"
	"testing"
)

// Testa a lógica do cache simples (sem evicção circular)
func TestMsgCache_Simple(t *testing.T) {
	c := newMsgCache()

	// Conteúdo novo deve ser aceito
	if !c.isNewContent("msg1", "conteudo1") {
		t.Error("msg1 deveria ser novo")
	}
	// Mesmo conteúdo e ID deve retornar false
	if c.isNewContent("msg1", "conteudo1") {
		t.Error("msg1 com mesmo conteúdo deveria ser falso")
	}
	// Edição: mesmo ID, conteúdo diferente deve retornar true
	if !c.isNewContent("msg1", "conteudo2") {
		t.Error("msg1 editado deveria ser novo")
	}
	// Outro ID
	if !c.isNewContent("msg2", "conteudo1") {
		t.Error("msg2 deveria ser novo")
	}
	// Limpa o cache
	c.clear()
	// Após limpeza, msg1 deve ser novo novamente
	if !c.isNewContent("msg1", "conteudo1") {
		t.Error("após clear, msg1 deveria ser novo")
	}
}

// Testa fixSpotifyURL (apenas remoção de si e troca de host)
func TestFixSpotifyURL_RemovesSiOnly(t *testing.T) {
	u, _ := url.Parse("https://open.spotify.com/track/abc?si=123&other=1")
	result := fixSpotifyURL(u)
	expected := "https://fxspotify.com/track/abc?other=1"
	if result != expected {
		t.Errorf("got %q, want %q", result, expected)
	}
}

// Testa modificadores apenas para domínios permitidos
func TestExtractAndFixLinks_Modifiers(t *testing.T) {
	// Twitter com modificador deve preservar
	fixed, _, _ := ExtractAndFixLinks("https://d.twitter.com/user/status/123")
	if len(fixed) == 1 && fixed[0] != "https://d.fxtwitter.com/user/status/123" {
		t.Errorf("modificador não aplicado ao twitter: %s", fixed[0])
	}

	// Instagram com subdomínio "m." (modificador) mas não permitido → deve perder o subdomínio e usar domínio base
	fixed, _, _ = ExtractAndFixLinks("https://m.instagram.com/p/abc")
	if len(fixed) != 1 {
		t.Fatalf("esperado 1 link, obtido %d", len(fixed))
	}
	// O resultado não deve conter "m." no host
	if strings.Contains(fixed[0], "://m.") {
		t.Errorf("modificador indevidamente aplicado ao instagram: %s", fixed[0])
	}
	// Deve ser substituído pelo domínio alternativo (kkinstagram.com)
	if !strings.Contains(fixed[0], "kkinstagram.com") {
		t.Errorf("instagram não foi substituído: %s", fixed[0])
	}
}

// Testa o tratamento de links do Spotify (apenas tracks)
func TestExtractAndFixLinks_Spotify_TrackOnly(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantFix  bool
		wantLink string
	}{
		{
			name:     "track normal é transformada",
			input:    "https://open.spotify.com/track/4cOdK2wGLETKBW3PvgPWqT",
			wantFix:  true,
			wantLink: "https://fxspotify.com/track/4cOdK2wGLETKBW3PvgPWqT",
		},
		{
			name:     "track com intl- e si é transformada",
			input:    "https://open.spotify.com/intl-pt/track/4cOdK2wGLETKBW3PvgPWqT?si=abc",
			wantFix:  true,
			wantLink: "https://fxspotify.com/track/4cOdK2wGLETKBW3PvgPWqT",
		},
		{
			name:    "artist não é transformado",
			input:   "https://open.spotify.com/artist/3fMbdgg4jU18AjLCKBhRSm",
			wantFix: false,
		},
		{
			name:    "artist com intl- não é transformado",
			input:   "https://open.spotify.com/intl-pt/artist/3fMbdgg4jU18AjLCKBhRSm",
			wantFix: false,
		},
		{
			name:    "album não é transformado",
			input:   "https://open.spotify.com/album/6Xe3vTOm3P0jyHJ6QK4Om4",
			wantFix: false,
		},
		{
			name:    "playlist não é transformada",
			input:   "https://open.spotify.com/playlist/37i9dQZF1DXcBWIGoYBM5M",
			wantFix: false,
		},
		{
			name:    "show não é transformado",
			input:   "https://open.spotify.com/show/5CfCWKI5pZ28U0uOzXkDHe",
			wantFix: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixed, _, needsFix := ExtractAndFixLinks(tt.input)
			if needsFix != tt.wantFix {
				t.Errorf("needsFix = %v, want %v", needsFix, tt.wantFix)
			}
			if tt.wantFix {
				if len(fixed) != 1 {
					t.Fatalf("esperado 1 link, obtido %d", len(fixed))
				}
				if fixed[0] != tt.wantLink {
					t.Errorf("link = %q, want %q", fixed[0], tt.wantLink)
				}
			} else {
				if len(fixed) > 0 {
					t.Errorf("não deveria ter links corrigidos, mas obteve: %v", fixed)
				}
			}
		})
	}
}
