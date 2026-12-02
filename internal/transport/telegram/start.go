package telegram

import "context"

// TODO заменить заглушки
const (
	startMessage      string = "x"
	adminStartMessage string = "x"
)

func (t *Bot) handleStart(ctx context.Context, in incoming) error {
	return t.send(ctx, in.chatID, startMessage)
}

func (t *Bot) handleAdminStart(ctx context.Context, in incoming, configured bool) error {
	if configured {
		return t.send(ctx, in.chatID, adminStartMessage)
	}
	return t.send(ctx, in.chatID, "Необходимо пройти /setup, остальные функции будут доступны после")
}

func (t *Bot) handleNotConfigured(ctx context.Context, in incoming) error {
	return t.send(ctx, in.chatID, "Бот еще не готов к работе, обратитесь к админу")
}

func (t *Bot) handleSetupFirst(ctx context.Context, in incoming) error {
	return t.send(ctx, in.chatID, "Для продолжения работы пройдите /setup")
}

func (t *Bot) handleFalseSetup(ctx context.Context, in incoming) error {
	return t.send(ctx, in.chatID, "Бот уже настроен")
}
