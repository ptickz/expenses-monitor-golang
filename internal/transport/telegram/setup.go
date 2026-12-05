package telegram

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot/models"
	"github.com/ptickz/expenses-monitor-golang/internal/core"
	"github.com/ptickz/expenses-monitor-golang/internal/money"
	"github.com/ptickz/expenses-monitor-golang/internal/period"
)

const setupStartMessage string = "Настройка бота. Займёт пару минут, 6 вопросов:\n" +
	"1. Валюта — в ней бот будет вести бюджет. Код из 3–4 букв: GEL, USD, USDT. " +
	"Автоматически будете заведен сберегательный счет в этой валюте. " +
	"Дополнительные валюты вы можете активировать позже.\n" +
	"2. Счёт — где лежат деньги на бюджет: банк, карта, наличные. " +
	"Бот будет считать недели и свободные деньги по этому счёту в выбранной валюте. " +
	"Другие счета можно добавить позже.\n" +
	"3. День начала периода — число месяца, с которого начинается расчётный " +
	"период (например, день зарплаты). Если в месяце меньше дней — последний день месяца.\n" +
	"4. Режим недель — как делить период на недели:\n" +
	"• от начала периода — по 7 дней от дня начала, последняя неделя короче;\n" +
	"• календарные Пн–Вс — неполные недели в начале и конце периода делят одну недельную сумму.\n" +
	"5. Часовой пояс — в формате IANA, например Europe/Moscow, Asia/Tbilisi.\n" +
	"6. Сумма на неделю — сколько выделяется на одну неделю.\n\n" +
	"Настройки начнут действовать с сегодняшнего дня. " +
	"В конце будет выведена сводка — можно сохранить или отменить. " +
	"Если не отвечать 10 минут, настройка сбросится."

const (
	callbackWeekPrefix string = "setup:week:"
)

const (
	setupStepCurrency setupStep = iota
	setupStepAccount
	setupStepStartDay
	setupStepWeekMode
	setupStepTimeZone
	setupStepWeeklyAmount
	setupStepConfirm
)

type setupStep int

type setupFlow struct {
	step         setupStep
	adminID      int32
	currencyID   int32
	currencyCode string
	minorUnits   int16
	accountTitle string
	startDay     int
	weekMode     period.WeekMode
	timeZone     string
	weeklyAmount int64
}

func (t *Bot) handleSetup(ctx context.Context, in incoming, s sender) error {
	f := &setupFlow{adminID: s.userID}
	d := &draft{authorID: in.userID, flow: f}
	err := t.send(ctx, in.chatID, setupStartMessage)
	if err != nil {
		return err
	}
	d.messageID, err = t.reply(ctx, in.chatID, f.question(), f.keyboard())
	if err != nil {
		return err
	}
	t.startDraft(ctx, in, d)

	return nil
}

func (f *setupFlow) handle(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	switch f.step {
	case setupStepCurrency:
		return f.onCurrency(ctx, t, d, in)
	case setupStepAccount:
		return f.onAccount(ctx, t, d, in)
	case setupStepStartDay:
		return f.onStartDay(ctx, t, d, in)
	case setupStepWeekMode:
		return f.onWeekMode(ctx, t, d, in)
	case setupStepTimeZone:
		return f.onTimeZone(ctx, t, d, in)
	case setupStepWeeklyAmount:
		return f.onWeeklyAmount(ctx, t, d, in)
	case setupStepConfirm:
		return f.onConfirm(ctx, t, d, in)
	default:
		return false, fmt.Errorf("unknown setup step %d", f.step)
	}
}

func (f *setupFlow) onCurrency(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	if in.kind != kindText {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	currency, check, err := t.core.FindCurrency(ctx, in.text)
	if err != nil {
		return false, err
	}
	if !check {
		return f.reject(ctx, t, d, in, "Валюты с таким кодом не найдено, перепроверьте корректность ввода")
	}
	f.currencyID = currency.ID
	f.currencyCode = currency.Code
	f.minorUnits = currency.MinorUnits
	return f.next(ctx, t, d, in)
}

func (f *setupFlow) onAccount(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	if in.kind != kindText {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	if !core.ValidateAccountName(in.text) {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	f.accountTitle = in.text
	return f.next(ctx, t, d, in)
}

func (f *setupFlow) onStartDay(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	if in.kind != kindText {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	n, err := strconv.Atoi(in.text)
	if err != nil || !period.ValidateStartDay(n) {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	f.startDay = n
	return f.next(ctx, t, d, in)
}

func (f *setupFlow) onWeekMode(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	if in.kind != kindCallback {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	modeInput, check := strings.CutPrefix(in.callbackData, callbackWeekPrefix)
	m := period.WeekMode(modeInput)
	if !check || !m.Valid() {
		return false, fmt.Errorf("unexpected week mode callback %q", in.callbackData)
	}
	f.weekMode = m
	return f.next(ctx, t, d, in)
}

func (f *setupFlow) onTimeZone(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	if in.kind != kindText {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	loc, ok := core.ParseTimeZone(in.text)
	if !ok {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	f.timeZone = loc.String()
	return f.next(ctx, t, d, in)
}

func (f *setupFlow) onWeeklyAmount(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	if in.kind != kindText {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	amount, err := money.ParseAmount(in.text, f.minorUnits)
	if err != nil {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	f.weeklyAmount = amount
	return f.next(ctx, t, d, in)
}

func (f *setupFlow) onConfirm(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	if in.kind != kindCallback {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	t.removeKeyboard(ctx, in.chatID, in.messageID)
	confirmInput, check := strings.CutPrefix(in.callbackData, callbackConfirmPrefix)
	if !check {
		return false, fmt.Errorf("unexpected confirm callback %q", in.callbackData)
	}
	switch confirmInput {
	case "true":
		return f.save(ctx, t, in)
	case "false":
		return true, t.send(ctx, in.chatID, "Настройка отменена")
	default:
		return false, fmt.Errorf("unexpected confirm callback value %q", in.callbackData)
	}
}

func (f *setupFlow) save(ctx context.Context, t *Bot, in incoming) (bool, error) {
	err := t.core.Setup(ctx, core.SetupInput{
		AdminID:      f.adminID,
		CurrencyID:   f.currencyID,
		AccountTitle: f.accountTitle,
		StartDay:     f.startDay,
		WeekMode:     f.weekMode,
		TimeZone:     f.timeZone,
		WeeklyAmount: f.weeklyAmount,
	}, time.Now())
	if errors.Is(err, core.ErrAlreadyConfigured) {
		return true, t.send(ctx, in.chatID, "Бот уже был настроен")
	}
	if errors.Is(err, core.ErrInvalidSetup) {
		return true, t.send(ctx, in.chatID, coreCheckFailed)
	}
	if err != nil {
		return true, errors.Join(err, t.send(ctx, in.chatID, "Не удалось сохранить, попробуйте позже"))
	}
	return true, t.send(ctx, in.chatID, "✅ Настройка сохранена")
}

func (f *setupFlow) reject(ctx context.Context, t *Bot, d *draft, in incoming, text string) (bool, error) {
	err := t.send(ctx, in.chatID, text)
	if err != nil {
		return false, err
	}
	return f.ask(ctx, t, d, in)
}

func (f *setupFlow) next(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	f.step++
	return f.ask(ctx, t, d, in)
}

func (f *setupFlow) ask(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	messageID, err := t.reply(ctx, in.chatID, f.question(), f.keyboard())
	if err != nil {
		return false, err
	}
	t.removeKeyboard(ctx, in.chatID, d.messageID)
	d.messageID = messageID
	return false, nil
}

func (f *setupFlow) question() string {
	switch f.step {
	case setupStepCurrency:
		return "Введите код валюты. Пример: GEL, USD, USDT."
	case setupStepAccount:
		return "Введите название счёта (банка или платформы)."
	case setupStepStartDay:
		return "Введите число месяца начала расчётного периода в диапазоне от 1 до 31."
	case setupStepWeekMode:
		return "Выберите расчётный режим для периода"
	case setupStepTimeZone:
		return "В каком часовом поясе находитесь? Нужен формат IANA, например Asia/Tbilisi."
	case setupStepWeeklyAmount:
		return fmt.Sprintf("Какую сумму закладываете на неделю расчётного периода в %s?", f.currencyCode)
	case setupStepConfirm:
		return fmt.Sprintf(
			"Проверьте данные:\n"+
				"Валюта: %s\n"+
				"Счёт: %s\n"+
				"День начала: %d\n"+
				"Режим недель: %s\n"+
				"Часовой пояс: %s\n"+
				"Сумма на неделю: %s %s",
			f.currencyCode, f.accountTitle, f.startDay,
			weekModeLabel(f.weekMode), f.timeZone,
			money.FormatAmount(f.weeklyAmount, f.minorUnits), f.currencyCode,
		)
	default:
		return ""
	}
}

func weekModeLabel(m period.WeekMode) string {
	switch m {
	case period.FromPeriodStart:
		return "С начала расчётного периода по 7 дней"
	case period.CalendarWeeks:
		return "По календарным неделям ПН-ВС"
	default:
		return ""
	}
}

func (f *setupFlow) keyboard() models.ReplyMarkup {
	switch f.step {
	case setupStepWeekMode:
		return &models.InlineKeyboardMarkup{
			InlineKeyboard: [][]models.InlineKeyboardButton{
				{{Text: weekModeLabel(period.FromPeriodStart), CallbackData: callbackWeekPrefix + string(period.FromPeriodStart)}},
				{{Text: weekModeLabel(period.CalendarWeeks), CallbackData: callbackWeekPrefix + string(period.CalendarWeeks)}},
			},
		}
	case setupStepConfirm:
		return &models.InlineKeyboardMarkup{
			InlineKeyboard: [][]models.InlineKeyboardButton{
				{
					{Text: "✅ Сохранить", CallbackData: callbackConfirmPrefix + "true"},
					{Text: "❌ Отмена", CallbackData: callbackConfirmPrefix + "false"},
				},
			},
		}
	default:
		return nil
	}
}

func (f *setupFlow) expectsText() bool {
	return f.step == setupStepCurrency || f.step == setupStepStartDay ||
		f.step == setupStepAccount || f.step == setupStepTimeZone ||
		f.step == setupStepWeeklyAmount
}
