package telegram

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const draftTTL = 10 * time.Minute

type flow interface {
	handle(ctx context.Context, t *Bot, d *draft, in incoming) (done bool, err error)
}

type draftKey struct {
	chatID int64
	userID int64
}

type draft struct {
	mu        sync.Mutex
	authorID  int64
	messageID int
	timer     *time.Timer
	flow      flow
}

type drafts struct {
	mu     sync.Mutex
	byChat map[draftKey]*draft
}

func newDrafts() *drafts {
	return &drafts{byChat: make(map[draftKey]*draft)}
}

func (s *drafts) get(chatID, userID int64) *draft {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byChat[draftKey{
		userID: userID,
		chatID: chatID,
	}]
}

func (s *drafts) start(chatID, userID int64, d *draft, onExpire func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	dKey := draftKey{
		userID: userID,
		chatID: chatID,
	}
	d.timer = time.AfterFunc(draftTTL, func() {
		s.mu.Lock()
		expired := s.byChat[dKey] == d
		if expired {
			delete(s.byChat, dKey)
		}
		s.mu.Unlock()
		if expired {
			onExpire()
		}
	})

	s.byChat[dKey] = d
}

func (t *Bot) startDraft(ctx context.Context, in incoming, d *draft) {
	wctx := context.WithoutCancel(ctx)
	t.drafts.start(in.chatID, in.userID, d, func() {
		err := t.send(wctx, in.chatID, "Время вышло, начните заново")
		if err != nil {
			t.logger.WarnContext(wctx, "draft expired notice", slog.Any("err", err))
		}
	})
}

func (s *drafts) finish(chatID, userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dKey := draftKey{
		userID: userID,
		chatID: chatID,
	}

	if s.byChat[dKey] != nil {
		s.byChat[dKey].timer.Stop()
		delete(s.byChat, dKey)
	}
}

func (t *Bot) runDraft(ctx context.Context, d *draft, in incoming) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if t.drafts.get(in.chatID, in.userID) != d {
		return nil
	}
	if in.kind == kindCallback {
		if in.messageID != d.messageID {
			t.answerCallback(ctx, in.callbackID, "Кнопка неактуальна")
			return nil
		}
		t.answerCallback(ctx, in.callbackID, "")
	}
	done, err := d.flow.handle(ctx, t, d, in)
	if done || err != nil {
		t.drafts.finish(in.chatID, in.userID)
	}
	return err
}
