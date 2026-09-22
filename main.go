package main

import (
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
	cacheCleanInterval = 1 * time.Hour
	logBufferSize      = 128
	discordEpoch       = 1420070400000
)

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

type msgCache struct {
	mu      sync.RWMutex
	entries map[string]string
}

func newMsgCache() *msgCache {
	return &msgCache{
		entries: make(map[string]string),
	}
}

func (c *msgCache) isNewContent(msgID, content string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	last, exists := c.entries[msgID]
	if exists && last == content {
		return false
	}
	c.entries[msgID] = content
	return true
}

func (c *msgCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]string)
}

var (
	cache          = newMsgCache()
	logQueue       = make(chan string, logBufferSize)
	ignoredLogFile *os.File
	ignoredLogger  *log.Logger
	botID          string
)

func init() {
	var err error
	ignoredLogFile, err = os.OpenFile("ignored_urls.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		log.Fatalf("Erro ao abrir arquivo de log: %v", err)
	}
	ignoredLogger = log.New(ignoredLogFile, "", log.LstdFlags)
	go logWorker()
	go cacheCleaner()
}

func logWorker() {
	for msg := range logQueue {
		if ignoredLogger != nil {
			ignoredLogger.Println(msg)
		}
	}
}

func cacheCleaner() {
	for {
		time.Sleep(cacheCleanInterval)
		cache.clear()
	}
}

func main() {
	_ = godotenv.Load()

	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		log.Fatal("A variável de ambiente DISCORD_TOKEN não está definida.")
	}

	dg, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatalf("Erro ao criar sessão do Discord: %v", err)
	}

	dg.StateEnabled = false
	dg.AddHandler(messageCreate)
	dg.AddHandler(messageUpdate)
	dg.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentMessageContent

	err = dg.Open()
	if err != nil {
		log.Fatalf("Erro ao abrir conexão: %v", err)
	}
	defer func() {
		if err := dg.Close(); err != nil {
			log.Printf("erro ao fechar a sessao do Discord: %v", err)
		}
	}()

	if u, err := dg.User("@me"); err == nil {
		botID = u.ID
	} else {
		log.Printf("Não foi possível obter o botID: %v", err)
	}

	fmt.Println("Bot rodando. Pressione CTRL+C para sair.")
	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc
	fmt.Println("Encerrando...")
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
		if strings.HasSuffix(host, "."+base) {
			return base
		}
		if host == base {
			return base
		}
	}
	return host
}

func removePontuacaoFinal(raw string) string {
	return strings.TrimRight(raw, ".,!?:;)]}>")
}

func fixYouTubeShorts(parsedURL *url.URL) string {
	rawID := strings.TrimPrefix(parsedURL.Path, "/shorts/")
	if idx := strings.Index(rawID, "?"); idx != -1 {
		rawID = rawID[:idx]
	}
	parsedURL.Path = "/watch"
	q := parsedURL.Query()
	q.Set("v", rawID)
	parsedURL.RawQuery = q.Encode()
	return parsedURL.String()
}

func fixInstagramReels(parsedURL *url.URL) string {
	parsedURL.Path = strings.Replace(parsedURL.Path, "/reels/", "/reel/", 1)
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

func extractURLs(content string) []string {
	matches := urlRegex.FindAllString(content, MaxLinksPerMessage)
	if len(matches) == 0 {
		return nil
	}
	return matches
}

func processURL(raw string) (fixed, ignored string, needsFix bool) {
	clean := removePontuacaoFinal(raw)
	parsedURL, err := url.Parse(clean)
	if err != nil {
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
	case "instagram.com":
		if strings.HasPrefix(parsedURL.Path, "/reels/") {
			return fixInstagramReels(parsedURL), "", true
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
	matches := extractURLs(content)
	if matches == nil {
		return nil, nil, false
	}

	fixed = make([]string, 0, MaxLinksPerMessage)
	ignored = make([]string, 0, MaxLinksPerMessage)

	for _, raw := range matches {
		fixedURL, ignoredURL, needsFixLocal := processURL(raw)
		if needsFixLocal {
			needsFix = true
		}
		if fixedURL != "" {
			fixed = append(fixed, fixedURL)
			continue
		}
		if ignoredURL != "" {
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
	if author == nil {
		return
	}
	if botID != "" && author.ID == botID {
		return
	}
	if botID == "" && s.State != nil && s.State.User != nil && author.ID == s.State.User.ID {
		return
	}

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
	if !needsFix {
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

	_, err = s.ChannelMessageEditComplex(&discordgo.MessageEdit{
		Channel: channelID,
		ID:      messageID,
		Flags:   discordgo.MessageFlagsSuppressEmbeds,
	})
	if err != nil {
		log.Printf("Erro ao suprimir embed (msg %s): %v", messageID, err)
	}
}
