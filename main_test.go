package main

import (
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// Garante que as configurações padrão estejam ativas durante os testes unitários
func TestMain(m *testing.M) {
	loadDefaultConfig()
	os.Exit(m.Run())
}

// Testa a lógica do cache com TTL e cleanup
func TestMsgCache(t *testing.T) {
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

	// Limpeza por TTL: com TTL zero ou negativo, tudo deve expirar
	c.cleanup(-1 * time.Second)

	// Após expiração, msg1 deve ser aceito como novo conteúdo novamente
	if !c.isNewContent("msg1", "conteudo2") {
		t.Error("após cleanup, msg1 deveria ser aceito como novo")
	}
}

// Testa fixSpotifyURL (remoção do parâmetro si e alteração do host)
func TestFixSpotifyURL_RemovesSiOnly(t *testing.T) {
	u, _ := url.Parse("https://open.spotify.com/track/abc?si=123&other=1")
	result := fixSpotifyURL(u)
	expected := "https://fxspotify.com/track/abc?other=1"
	if result != expected {
		t.Errorf("got %q, want %q", result, expected)
	}
}

// Testa o conversor de YouTube Shorts para link padrão de visualização
func TestFixYouTubeShorts(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "short simples",
			input:    "https://www.youtube.com/shorts/dQw4w9WgXcQ",
			expected: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		},
		{
			name:     "short com parâmetros extras",
			input:    "https://youtu.be/shorts/dQw4w9WgXcQ?feature=share",
			expected: "https://www.youtube.com/watch?feature=share&v=dQw4w9WgXcQ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixed, _, needsFix := ExtractAndFixLinks(tt.input)
			if !needsFix || len(fixed) == 0 {
				t.Fatalf("esperado link corrigido para %s", tt.input)
			}
			if fixed[0] != tt.expected {
				t.Errorf("got %q, want %q", fixed[0], tt.expected)
			}
		})
	}
}

// Testa modificadores em domínios permitidos vs não-permitidos
func TestExtractAndFixLinks_Modifiers(t *testing.T) {
	// Twitter com modificador permitido deve preservá-lo
	fixed, _, _ := ExtractAndFixLinks("https://d.twitter.com/user/status/123")
	if len(fixed) != 1 || fixed[0] != "https://d.fxtwitter.com/user/status/123" {
		t.Fatalf("modificador d. não aplicado corretamente ao twitter: %v", fixed)
	}

	// Instagram com subdomínio 'm.' não é permitido nos modificadores -> vira o host base mapeado
	fixed, _, _ = ExtractAndFixLinks("https://m.instagram.com/p/abc")
	if len(fixed) != 1 {
		t.Fatalf("esperado 1 link, obtido %d", len(fixed))
	}
	if strings.Contains(fixed[0], "://m.") {
		t.Errorf("modificador indevidamente mantido no instagram: %s", fixed[0])
	}
	if !strings.Contains(fixed[0], "eeinstagram.com") {
		t.Errorf("instagram não foi substituído por eeinstagram.com: %s", fixed[0])
	}
}

// Testa a normalização de reels no Instagram combinada à troca de domínio
func TestExtractAndFixLinks_InstagramReels(t *testing.T) {
	input := "https://www.instagram.com/reels/DA123456789/"
	fixed, _, needsFix := ExtractAndFixLinks(input)

	if !needsFix || len(fixed) != 1 {
		t.Fatalf("esperado 1 link corrigido, obteve %d", len(fixed))
	}

	// Deve trocar /reels/ por /reel/ E o host para eeinstagram.com
	expected := "https://eeinstagram.com/reel/DA123456789/"
	if fixed[0] != expected {
		t.Errorf("got %q, want %q", fixed[0], expected)
	}
}

// Testa filtros e transformações do Spotify (apenas tracks devem ser convertidas)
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

// Testa o parser do Snowflake ID do Discord
func TestParseSnowflakeTime(t *testing.T) {
	// Snowflake de exemplo real do Discord
	snowflake := "175928847299117056"
	expectedTime := time.Date(2016, time.April, 30, 11, 18, 25, 796*1000000, time.UTC)

	parsed, err := parseSnowflakeTime(snowflake)
	if err != nil {
		t.Fatalf("erro ao parsear snowflake: %v", err)
	}

	if !parsed.Equal(expectedTime) {
		t.Errorf("timestamp calculado = %v, want %v", parsed, expectedTime)
	}
}

// Testa a limpeza de pontuação grudada ao final da URL
func TestRemovePontuacaoFinal(t *testing.T) {
	cases := map[string]string{
		"https://x.com/user/status/1!":     "https://x.com/user/status/1",
		"https://x.com/user/status/2...":   "https://x.com/user/status/2",
		"(https://x.com/user/status/3)":    "(https://x.com/user/status/3",
		"https://x.com/user/status/4?a=1,": "https://x.com/user/status/4?a=1",
	}

	for input, want := range cases {
		got := removePontuacaoFinal(input)
		if got != want {
			t.Errorf("removePontuacaoFinal(%q) = %q, want %q", input, got, want)
		}
	}
}
