package telegram

import "context"

const (
	startMessage      string = "x"
	adminStartMessage string = "x"
)

func (t *Bot) handleStart(ctx context.Context, in incoming) {
	t.reply(ctx, in.chatID, startMessage, nil)
}

func (t *Bot) handleAdminStart(ctx context.Context, in incoming, configured bool) {
	if configured {
		t.reply(ctx, in.chatID, adminStartMessage, nil)
	} else {
		t.reply(ctx, in.chatID, "Необходимо пройти /setup, остальные функции будут доступны после", nil)
	}
}

func (t *Bot) handleNotConfigured(ctx context.Context, in incoming) {
	t.reply(ctx, in.chatID, "Бот еще не готов к работе, обратитесь к админу", nil)
}

func (t *Bot) handleSetupFirst(ctx context.Context, in incoming) {
	t.reply(ctx, in.chatID, "Для продолжения работы пройдите /setup", nil)
}

func (t *Bot) handleFalseSetup(ctx context.Context, in incoming) {
	t.reply(ctx, in.chatID, "Бот уже настроен", nil)
}
