package telegram

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot/models"
	"github.com/ptickz/expenses-monitor-golang/internal/core"
	"github.com/ptickz/expenses-monitor-golang/internal/money"
)

const (
	spendStepAmount spendStep = iota
	spendStepUnion
	spendStepFree
	spendStepReason
	spendStepComment
	spendStepConfirm
)

const (
	spendReasonDirection        = "OUTCOME"
	callbackUnionPrefix  string = "spend:union:"
	callbackFreePrefix   string = "spend:free:"
	callbackReasonPrefix string = "spend:reason:"
	callbackNoComment    string = "spend:comment:none"
)

type spendStep int

type spendFlow struct {
	step                   spendStep
	userID                 int32
	amount                 int64
	amountText             string
	minorUnits             int16
	accountCurrencyUnionID int32
	accountTitle           string
	currencyCode           string
	isFree                 bool
	inContour              bool
	reasonID               int32
	reasonText             string
	comment                string
	commentMandatory       bool
	unions                 []core.AccountCurrencyUnion
	reasons                []core.ExpenseReason
}

func (t *Bot) handleSpend(ctx context.Context, in incoming, s sender) error {
	now := time.Now()
	if in.args != "" {
		_, err := money.ParseAmount(in.args, money.MaxMinorUnits)
		if err != nil {
			return t.send(ctx, in.chatID, "Некорректная сумма")
		}
	}

	f := &spendFlow{userID: s.userID}
	unions, err := t.core.ListUnions(ctx, now)
	if err != nil {
		return errors.Join(err, t.send(ctx, in.chatID, "Попробуйте позже"))
	}
	if len(unions) == 0 {
		return errors.Join(errors.New("no unions"), t.send(ctx, in.chatID, "Нет доступных счетов для списания"))
	}
	f.unions = unions

	reasons, err := t.core.ListReasons(ctx, spendReasonDirection)
	if err != nil {
		return errors.Join(err, t.send(ctx, in.chatID, "Попробуйте позже"))
	}
	if len(reasons) == 0 {
		return errors.Join(errors.New("no reasons"), t.send(ctx, in.chatID, "Нет доступных причин платежей"))
	}
	f.reasons = reasons

	if in.args != "" {
		f.amountText = in.args
		f.step = spendStepUnion
	}
	d := &draft{authorID: in.userID, flow: f}
	d.messageID, err = t.reply(ctx, in.chatID, f.question(), f.keyboard())
	if err != nil {
		return err
	}
	t.startDraft(ctx, in, d)
	return nil
}

func (f *spendFlow) handle(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	switch f.step {
	case spendStepUnion:
		return f.onUnion(ctx, t, d, in)
	case spendStepAmount:
		return f.onAmount(ctx, t, d, in)
	case spendStepFree:
		return f.onFree(ctx, t, d, in)
	case spendStepReason:
		return f.onReason(ctx, t, d, in)
	case spendStepComment:
		return f.onComment(ctx, t, d, in)
	case spendStepConfirm:
		return f.onConfirm(ctx, t, d, in)
	default:
		return false, fmt.Errorf("unknown spend step %d", f.step)
	}
}

func (f *spendFlow) onUnion(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	unionInput, check := strings.CutPrefix(in.callbackData, callbackUnionPrefix)
	if !check {
		d.notice = staleButton
		return false, nil
	}
	id, err := strconv.Atoi(unionInput)
	if err != nil {
		return false, fmt.Errorf("invalid callback data: %s", in.callbackData)
	}
	idx := slices.IndexFunc(f.unions, func(u core.AccountCurrencyUnion) bool {
		return u.ID == int32(id)
	})
	if idx == -1 {
		return f.reject(ctx, t, d, in, "Неизвестный счёт, попробуйте еще раз")
	}
	u := f.unions[idx]
	f.accountCurrencyUnionID = u.ID
	f.accountTitle = u.Account.Title
	f.currencyCode = u.Currency.Code
	f.minorUnits = u.Currency.MinorUnits
	f.inContour = u.InContour

	f.amount, err = money.ParseAmount(f.amountText, f.minorUnits)
	if err != nil {
		f.step = spendStepAmount
		return f.reject(ctx, t, d, in, fmt.Sprintf("Для %s допускается не больше %d знаков после запятой", f.currencyCode, f.minorUnits))
	}

	if !f.inContour {
		f.step = spendStepReason
		f.commentMandatory = true
		return f.ask(ctx, t, d, in, "")
	}

	return f.next(ctx, t, d, in)
}

func (f *spendFlow) onAmount(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	if in.kind == kindCallback {
		return f.reject(ctx, t, d, in, staleButton)
	}
	if in.kind != kindText {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	_, err := money.ParseAmount(in.text, money.MaxMinorUnits)
	if err != nil {
		return f.reject(ctx, t, d, in, quote(in.text)+" — некорректная сумма")
	}
	f.amountText = in.text
	return f.next(ctx, t, d, in)
}

func (f *spendFlow) onFree(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	input, check := strings.CutPrefix(in.callbackData, callbackFreePrefix)
	if !check {
		d.notice = staleButton
		return false, nil
	}
	switch input {
	case "true":
		f.isFree = true
		f.commentMandatory = true
		return f.next(ctx, t, d, in)
	case "false":
		f.isFree = false
		f.commentMandatory = false
		return f.next(ctx, t, d, in)
	default:
		return false, fmt.Errorf("invalid callback data: %s", in.callbackData)
	}
}

func (f *spendFlow) onReason(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	reasonInput, check := strings.CutPrefix(in.callbackData, callbackReasonPrefix)
	if !check {
		d.notice = staleButton
		return false, nil
	}
	id, err := strconv.Atoi(reasonInput)
	if err != nil {
		return false, fmt.Errorf("invalid callback data: %s", in.callbackData)
	}
	idx := slices.IndexFunc(f.reasons, func(r core.ExpenseReason) bool {
		return r.ID == int32(id)
	})
	if idx == -1 {
		return f.reject(ctx, t, d, in, "Неизвестная причина, попробуйте еще раз")
	}

	r := f.reasons[idx]
	f.reasonID = r.ID
	f.reasonText = reasonText(r)

	return f.next(ctx, t, d, in)
}

func (f *spendFlow) onComment(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	if in.kind == kindCallback {
		if in.callbackData != callbackNoComment || f.commentMandatory {
			d.notice = staleButton
			return false, nil
		}
		f.comment = ""
		return f.next(ctx, t, d, in)
	}
	if in.kind != kindText {
		return f.reject(ctx, t, d, in, incorrectInput)
	}
	text := strings.TrimSpace(in.text)
	if f.commentMandatory && text == "" {
		return f.reject(ctx, t, d, in, "Комментарий обязателен при текущих параметрах платежа")
	}
	f.comment = text

	return f.next(ctx, t, d, in)
}

func (f *spendFlow) onConfirm(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	confirmInput, check := strings.CutPrefix(in.callbackData, callbackConfirmPrefix)
	if !check {
		d.notice = staleButton
		return false, nil
	}
	switch confirmInput {
	case "true":
		return f.save(ctx, t, d, in)
	case "false":
		return true, f.finish(ctx, t, d, in, "❌ Заведение платежа отменено")
	default:
		return false, fmt.Errorf("unexpected confirm callback value %q", in.callbackData)
	}
}

func (f *spendFlow) save(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	err := t.core.Spend(ctx, core.SpendInput{
		AccountCurrencyUnionID: f.accountCurrencyUnionID,
		Amount:                 f.amount,
		IsFree:                 f.isFree,
		ReasonID:               f.reasonID,
		Comment:                f.comment,
		IdempotencyKey:         fmt.Sprintf("t:%d:%d", in.chatID, in.messageID),
		AuthorID:               f.userID,
	}, time.Now())
	if err != nil {
		if errors.Is(err, core.ErrInvalidSpend) {
			return true, f.finish(ctx, t, d, in, "⚠️ "+coreCheckFailed)
		}
		if errors.Is(err, core.ErrDuplicateSpend) {
			return true, f.finish(ctx, t, d, in, "✅ Платёж уже сохранён")
		}
		return true, errors.Join(err, f.finish(ctx, t, d, in, "⚠️ Не удалось сохранить, попробуйте позже"))
	}
	return true, f.finish(ctx, t, d, in, "✅ Платёж сохранён")
}

func (f *spendFlow) finish(ctx context.Context, t *Bot, d *draft, in incoming, status string) error {
	return t.edit(ctx, in.chatID, d.messageID, status+"\n\n"+f.summary(), nil)
}

func (f *spendFlow) reject(ctx context.Context, t *Bot, d *draft, in incoming, text string) (bool, error) {
	if in.kind == kindCallback {
		d.notice = text
		return f.ask(ctx, t, d, in, "")
	}
	return f.ask(ctx, t, d, in, text)
}

func (f *spendFlow) next(ctx context.Context, t *Bot, d *draft, in incoming) (bool, error) {
	f.step++
	return f.ask(ctx, t, d, in, "")
}

func (f *spendFlow) ask(ctx context.Context, t *Bot, d *draft, in incoming, warn string) (bool, error) {
	text := f.question()
	if warn != "" {
		text = "⚠️ " + warn + "\n\n" + text
	}
	return false, t.edit(ctx, in.chatID, d.messageID, text, f.keyboard())
}

func (f *spendFlow) question() string {
	switch f.step {
	case spendStepUnion:
		return "Выберите счет для списания:"
	case spendStepAmount:
		return "Введите сумму для списания:"
	case spendStepFree:
		return "Списание из свободных или из недельных средств?"
	case spendStepReason:
		return "Выберите причину траты:"
	case spendStepComment:
		if f.commentMandatory {
			return "Введите комментарий."
		}
		return "Введите комментарий или нажмите «Без комментария»."
	case spendStepConfirm:
		return "Проверьте данные:\n" + f.summary()
	default:
		return ""
	}
}

func (f *spendFlow) summary() string {
	resource := "Вне бюджета"
	if f.inContour {
		if f.isFree {
			resource = "Из свободных"
		} else {
			resource = "Из недельных"
		}
	}

	return fmt.Sprintf(
		"Счёт: <%s-%s>\n"+
			"Сумма: %s\n"+
			"Цель: %s\n"+
			"Источник: %s\n"+
			"Комментарий: %s",
		f.accountTitle,
		f.currencyCode,
		money.FormatAmount(f.amount, f.minorUnits),
		f.reasonText,
		resource,
		cmp.Or(f.comment, "Отсутствует"),
	)
}

func (f *spendFlow) keyboard() models.ReplyMarkup {
	switch f.step {
	case spendStepUnion:
		var rows [][]models.InlineKeyboardButton
		var row []models.InlineKeyboardButton
		for _, u := range f.unions {
			var text string
			if u.Account.IsSavings {
				text += "💰"
			} else {
				text += u.Account.Title
			}
			text += " " + u.Currency.Code
			row = append(row, models.InlineKeyboardButton{
				Text:         text,
				CallbackData: callbackUnionPrefix + strconv.Itoa(int(u.ID)),
			})
			if len(row) == 3 {
				rows = append(rows, row)
				row = nil
			}
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
		return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
	case spendStepReason:
		var rows [][]models.InlineKeyboardButton
		var row []models.InlineKeyboardButton
		for _, r := range f.reasons {
			row = append(row, models.InlineKeyboardButton{
				Text:         reasonText(r),
				CallbackData: callbackReasonPrefix + strconv.Itoa(int(r.ID)),
			})
			if len(row) == 3 {
				rows = append(rows, row)
				row = nil
			}
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
		return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
	case spendStepComment:
		if f.commentMandatory {
			return nil
		}
		return &models.InlineKeyboardMarkup{
			InlineKeyboard: [][]models.InlineKeyboardButton{
				{
					{Text: "Без комментария", CallbackData: callbackNoComment},
				},
			},
		}
	case spendStepFree:
		return &models.InlineKeyboardMarkup{
			InlineKeyboard: [][]models.InlineKeyboardButton{
				{
					{Text: "Из свободных", CallbackData: callbackFreePrefix + "true"},
					{Text: "Из недельных", CallbackData: callbackFreePrefix + "false"},
				},
			},
		}
	case spendStepConfirm:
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

func reasonText(r core.ExpenseReason) string {
	var title string
	if r.Emoji != nil {
		title += *r.Emoji + " "
	}
	title += r.Title

	return title
}

func (f *spendFlow) expectsText() bool {
	return f.step == spendStepAmount || f.step == spendStepComment
}
