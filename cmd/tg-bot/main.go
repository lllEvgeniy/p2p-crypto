package main

import (
	"log"
	"os"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"p2p-crypto/internal/config"
)

func loadDotEnv() map[string]string {
	dotPath := os.Getenv("SCAN_DOTENV")
	if dotPath == "" {
		dotPath = ".env"
	}
	m := config.LoadDotEnvMap(dotPath)
	for k, v := range m {
		if strings.TrimSpace(os.Getenv(k)) == "" {
			_ = os.Setenv(k, v)
		}
	}
	return m
}

func parseAllowedUserIDs(s string) map[int64]struct{} {
	out := make(map[int64]struct{})
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			log.Printf("tg-bot: skip invalid TELEGRAM_ALLOWED_USER_IDS entry %q", part)
			continue
		}
		out[id] = struct{}{}
	}
	return out
}

func main() {
	env := loadDotEnv()
	token := strings.TrimSpace(config.GetenvWithMap(env, "TELEGRAM_BOT_TOKEN", ""))
	if token == "" {
		log.Fatal("tg-bot: задайте TELEGRAM_BOT_TOKEN в .env (токен от @BotFather)")
	}

	allowed := parseAllowedUserIDs(config.GetenvWithMap(env, "TELEGRAM_ALLOWED_USER_IDS", ""))
	if len(allowed) > 0 {
		log.Printf("tg-bot: доступ только для user id: %v", keysOf(allowed))
	}

	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatalf("tg-bot: NewBotAPI: %v", err)
	}
	bot.Debug = strings.TrimSpace(config.GetenvWithMap(env, "TELEGRAM_DEBUG", "")) == "1"
	log.Printf("tg-bot: авторизован как @%s", bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := bot.GetUpdatesChan(u)

	for update := range updates {
		if update.Message == nil {
			continue
		}
		msg := update.Message
		if msg.From == nil {
			continue
		}
		if len(allowed) > 0 {
			if _, ok := allowed[msg.From.ID]; !ok {
				log.Printf("tg-bot: отклонён user id %d", msg.From.ID)
				continue
			}
		}

		text := strings.TrimSpace(msg.Text)
		if !strings.HasPrefix(text, "/") {
			continue
		}
		cmd := strings.Fields(text)[0]
		if i := strings.IndexByte(cmd, '@'); i >= 0 {
			cmd = cmd[:i]
		}

		var reply string
		switch cmd {
		case "/start", "/help":
			reply = "Команды: /ping — проверка, /myid — твой user id и chat id (для TELEGRAM_CHAT_ID в алертах)."
		case "/ping":
			reply = "pong"
		case "/myid":
			reply = "User ID (TELEGRAM_ALLOWED_USER_IDS): " + strconv.FormatInt(msg.From.ID, 10) +
				"\nChat ID (TELEGRAM_CHAT_ID для отправки в этот чат): " + strconv.FormatInt(msg.Chat.ID, 10)
		default:
			reply = "Неизвестная команда. /help"
		}

		out := tgbotapi.NewMessage(msg.Chat.ID, reply)
		out.ReplyToMessageID = msg.MessageID
		if _, err := bot.Send(out); err != nil {
			log.Printf("tg-bot: Send: %v", err)
		}
	}
}

func keysOf(m map[int64]struct{}) []int64 {
	s := make([]int64, 0, len(m))
	for k := range m {
		s = append(s, k)
	}
	return s
}
