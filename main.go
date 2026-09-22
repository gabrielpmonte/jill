package main

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/joho/godotenv"
)

const (
	MaxLinksPerMessage = 5
	logBufferSize      = 256
	discordEpoch       = 1420070400000
	cacheEntryTTL      = 30 * time.Minute
	cacheCleanupTick   = 10 * time.Minute
)

// Regex aprimorada para evitar capturar pontuação colada ao final
var urlRegex = regexp.MustCompile(`https?://[^\s<>()\[\]{}]+`)

var domainReplacements = map[string]string{
	"twitter.com":      "fxtwitter.com",
	"x.com":            "fixupx.com",
	"instagram.com":    "kkinstagram.com",
	"tiktok.com":       "tnktok.com",
	"facebook.com":     "facebed.com",
	"fb.watch":         "facebed.com",
	"bilibili.com":     "vxbilibili.com",
	"threads.net":      "fixthreads.net",
	"pixiv.net":        "phixiv.net",
	"pinterest.com":    "pinterestez.com",
	"ifunny.co":        "ifunnyez.co",
	"twitch.tv":        "fxtwitch.seria.moe",
	"bsky.app":         "fxbsky.app",
	"roblox.com":       "fixroblox.com",
	"snapchat.com":     "snapchatez.com",
	"open.spotify.com": "fxspotify.com",
	"furaffinity.net":  "xfuraffinity.net",
	"deviantart.com":   "fixdeviantart.com",
	"mastodon.social":  "fx.zillanlabs.tech",
	"tumblr.com":       "tpmblr.com",
	"imgur.com":        "imgurez.com",
	"weibo.com":        "weiboez.com",
	"aliexpress.com":   "alimbedxpress.com",
	"newgrounds.com":   "fixnewgrounds.com",
	"gocomics.com":     "fxgocomics.com",
	"ptt.cc":           "fxptt.seria.moe",
}

var modifierAllowedDomains = map[string]struct{}{
	"twitter.com": {},
	"x.com":       {},
	"bsky.app":    {},
}

var validModifiers = []string{"d.", "m.", "t.", "g.", "i.", "o."}

// msgCache com expiração individual por item (evita picos de memória e falso-positivos)
type cacheItem struct {
	content   string
	updatedAt time.Time
}

type msgCache struct {
	mu      sync.RWMutex
	entries map[string]cacheItem
}

func newMsgCache() *msgCache {
	return &msgCache{entries: make(map[string]cacheItem)}
}

func (c *msgCache) isNewContent(msgID, content string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	item, exists := c.entries[msgID]
	if exists && item.content == content {
		return false
	}
	c.entries[msgID] = cacheItem{content: content, updatedAt: time.Now()}
	return true
}

func (c *msgCache) cleanup(ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	for id, item := range c.entries {
		if now.Sub(item.updatedAt) > ttl {
			delete(c.entries, id)
		}
	}
}

var (
	cache         = newMsgCache()
	logQueue      = make(chan string, logBufferSize)
	logWg         sync.WaitGroup
	ignoredLogger *log.Logger
	botID         string
)

func logWorker(logger *log.Logger) {
	defer logWg.Done()
	for msg := range logQueue {
		if logger != nil {
			logger.Println(msg)
		}
	}
}

func main() {
	_ = godotenv.Load()

	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		log.Fatal("A variável de ambiente DISCORD_TOKEN não está definida.")
	}

	logFile, err := os.OpenFile("ignored_urls.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		log.Fatalf("Erro ao abrir arquivo de log: %v", err)
	}
	defer logFile.Close()

	ignoredLogger = log.New(logFile, "", log.LstdFlags)

	logWg.Add(1)
	go logWorker(ignoredLogger)

	// Contexto global para encerrar rotinas secundárias
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		ticker := time.NewTicker(cacheCleanupTick)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cache.cleanup(cacheEntryTTL)
			}
		}
	}()

	dg, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatalf("Erro ao criar sessão do Discord: %v", err)
	}

	dg.StateEnabled = false
	dg.AddHandler(messageCreate)
	dg.AddHandler(messageUpdate)
	dg.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentMessageContent

	if err := dg.Open(); err != nil {
		log.Fatalf("Erro ao abrir conexão: %v", err)
	}
	defer dg.Close()

	if u, err := dg.User("@me"); err == nil {
		botID = u.ID
	} else {
		log.Printf("Não foi possível obter o botID: %v", err)
	}

	fmt.Println("Bot rodando. Pressione CTRL+C para sair.")
	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc

	fmt.Println("Encerrando bot e descarregando filas...")
	cancel()
	close(logQueue)
	logWg.Wait()
}

func normalizaHost(host string) string {
	knownBases := []string{
		"twitter.com",
		"x.com",
		"instagram.com",
		"reddit.com",
		"open.spotify.com",
	}
	for _, base := range knownBases {
		if host == base || strings.HasSuffix(host, "."+base) {
			return base
		}
	}
	return host
}

func removePontuacaoFinal(raw string) string {
	return strings.TrimRight(raw, ".,!?:;)]}>\"'")
}

func fixYouTubeShorts(parsedURL *url.URL) string {
	rawID := strings.TrimPrefix(parsedURL.Path, "/shorts/")
	if idx := strings.Index(rawID, "/"); idx != -1 {
		rawID = rawID[:idx]
	}
	parsedURL.Path = "/watch"
	q := parsedURL.Query()
	q.Set("v", rawID)
	parsedURL.RawQuery = q.Encode()
	return parsedURL.String()
}

func fixSpotifyURL(parsedURL *url.URL) string {
	q := parsedURL.Query()
	if q.Has("si") {
		q.Del("si")
		parsedURL.RawQuery = q.Encode()
	}
	parsedURL.Host = "fxspotify.com"
	return parsedURL.String()
}

func processURL(raw string) (fixed, ignored string, needsFix bool) {
	clean := removePontuacaoFinal(raw)
	parsedURL, err := url.Parse(clean)
	if err != nil || parsedURL.Host == "" {
		return "", clean, false
	}

	host := parsedURL.Hostname()
	host = strings.TrimPrefix(host, "www.")

	modifier := ""
	for _, mod := range validModifiers {
		if after, ok := strings.CutPrefix(host, mod); ok {
			if _, ok := modifierAllowedDomains[after]; ok {
				modifier = mod
				host = after
			}
			break
		}
	}
	host = normalizaHost(host)

	switch host {
	case "youtube.com", "youtu.be":
		if strings.HasPrefix(parsedURL.Path, "/shorts/") {
			return fixYouTubeShorts(parsedURL), "", true
		}
		return "", "", false

	case "instagram.com":
		// Normaliza /reels/ para /reel/ e deixa cair na troca de domínio abaixo
		if strings.HasPrefix(parsedURL.Path, "/reels/") {
			parsedURL.Path = strings.Replace(parsedURL.Path, "/reels/", "/reel/", 1)
		}

	case "open.spotify.com":
		if strings.HasPrefix(parsedURL.Path, "/intl-") {
			parts := strings.SplitN(parsedURL.Path, "/", 3)
			if len(parts) == 3 {
				parsedURL.Path = "/" + parts[2]
			}
		}
		if !strings.HasPrefix(parsedURL.Path, "/track/") {
			return "", "", false
		}
		return fixSpotifyURL(parsedURL), "", true
	}

	if newHost, exists := domainReplacements[host]; exists {
		if modifier != "" {
			parsedURL.Host = modifier + newHost
		} else {
			parsedURL.Host = newHost
		}
		return parsedURL.String(), "", true
	}

	return "", "", false
}

func ExtractAndFixLinks(content string) (fixed []string, ignored []string, needsFix bool) {
	matches := urlRegex.FindAllString(content, MaxLinksPerMessage)
	if len(matches) == 0 {
		return nil, nil, false
	}

	fixed = make([]string, 0, len(matches))
	ignored = make([]string, 0, len(matches))

	for _, raw := range matches {
		fixedURL, ignoredURL, localFix := processURL(raw)
		if localFix {
			needsFix = true
			fixed = append(fixed, fixedURL)
		} else if ignoredURL != "" {
			ignored = append(ignored, ignoredURL)
		}
	}
	return
}

func logIgnoredURL(authorID, authorName, rawURL string) {
	msg := fmt.Sprintf("user=%s (ID=%s) url=%s", authorName, authorID, rawURL)
	select {
	case logQueue <- msg:
	default:
		// Evita bloquear handlers se a fila encher
	}
}

func messageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	defer panicRecover("messageCreate")
	handleMessage(s, m.ChannelID, m.ID, m.Author, m.Content, m.Reference())
}

func messageUpdate(s *discordgo.Session, m *discordgo.MessageUpdate) {
	defer panicRecover("messageUpdate")
	if m.Message == nil || m.Content == "" {
		return
	}
	handleMessage(s, m.ChannelID, m.ID, m.Author, m.Content, m.Reference())
}

func panicRecover(context string) {
	if r := recover(); r != nil {
		log.Printf("PANIC em %s: %v\n%s", context, r, debug.Stack())
	}
}

func handleMessage(s *discordgo.Session, channelID, messageID string, author *discordgo.User, content string, ref *discordgo.MessageReference) {
	if author == nil || author.Bot {
		return
	}
	if botID != "" && author.ID == botID {
		return
	}

	// Ignora mensagens antigas (mais de 5 min)
	if t, err := parseSnowflakeTime(messageID); err == nil && time.Since(t) > 5*time.Minute {
		return
	}

	if !cache.isNewContent(messageID, content) {
		return
	}

	fixed, ignored, needsFix := ExtractAndFixLinks(content)
	for _, raw := range ignored {
		logIgnoredURL(author.ID, author.Username, raw)
	}

	if !needsFix || len(fixed) == 0 {
		return
	}

	processResponse(s, channelID, messageID, ref, fixed)
}

func parseSnowflakeTime(snowflake string) (time.Time, error) {
	id, err := strconv.ParseInt(snowflake, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	timestamp := (id >> 22) + discordEpoch
	return time.UnixMilli(timestamp), nil
}

func processResponse(s *discordgo.Session, channelID, messageID string, reference *discordgo.MessageReference, links []string) {
	responseContent := strings.Join(links, "\n")

	_, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content:   responseContent,
		Reference: reference,
		Flags:     discordgo.MessageFlagsSuppressNotifications,
		AllowedMentions: &discordgo.MessageAllowedMentions{
			Parse: []discordgo.AllowedMentionType{},
		},
	})
	if err != nil {
		log.Printf("Erro ao enviar resposta (canal %s, msg %s): %v", channelID, messageID, err)
		return
	}

	// Suprime a prévia da mensagem original do usuário (requer permissão MANAGE_MESSAGES no Discord)
	_, err = s.ChannelMessageEditComplex(&discordgo.MessageEdit{
		Channel: channelID,
		ID:      messageID,
		Flags:   discordgo.MessageFlagsSuppressEmbeds,
	})
	if err != nil {
		log.Printf("Aviso: Falha ao suprimir embeds da msg %s (verifique permissão MANAGE_MESSAGES): %v", messageID, err)
	}
}
