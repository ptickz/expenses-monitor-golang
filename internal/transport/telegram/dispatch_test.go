package telegram

import (
	"testing"

	"github.com/go-telegram/bot/models"
)

func TestPickRoute(t *testing.T) {
	admin := sender{userID: 1, isAdmin: true}
	member := sender{userID: 2}

	private := func(k kind, command string) incoming {
		return incoming{chatType: models.ChatTypePrivate, kind: k, command: command}
	}
	group := func(k kind, command string) incoming {
		return incoming{chatType: models.ChatTypeSupergroup, kind: k, command: command}
	}

	tests := []struct {
		name       string
		in         incoming
		s          sender
		configured bool
		hasDraft   bool
		want       route
	}{
		{name: "draft wins over command", in: private(kindCommand, "/setup"), s: admin, hasDraft: true, want: routeDraft},
		{name: "draft wins over callback", in: private(kindCallback, ""), s: admin, configured: true, hasDraft: true, want: routeDraft},
		{name: "draft in group", in: group(kindText, ""), s: member, configured: true, hasDraft: true, want: routeDraft},

		{name: "callback without draft in private", in: private(kindCallback, ""), s: admin, configured: true, want: routeStaleCallback},
		{name: "callback without draft in group", in: group(kindCallback, ""), s: member, want: routeStaleCallback},

		{name: "private non-admin", in: private(kindCommand, "/start"), s: member, configured: true, want: routeIgnored},
		{name: "private non-admin setup", in: private(kindCommand, "/setup"), s: member, want: routeIgnored},

		{name: "admin start not configured", in: private(kindCommand, "/start"), s: admin, want: routeAdminStart},
		{name: "admin start configured", in: private(kindCommand, "/start"), s: admin, configured: true, want: routeAdminStart},
		{name: "admin setup not configured", in: private(kindCommand, "/setup"), s: admin, want: routeSetup},
		{name: "admin setup configured", in: private(kindCommand, "/setup"), s: admin, configured: true, want: routeFalseSetup},
		{name: "admin other command not configured", in: private(kindCommand, "/spent"), s: admin, want: routeSetupFirst},
		{name: "admin text not configured", in: private(kindText, ""), s: admin, want: routeSetupFirst},
		{name: "admin other command configured", in: private(kindCommand, "/spent"), s: admin, configured: true, want: routeUnknownInput},
		{name: "admin expense is not for private", in: private(kindCommand, "/expense"), s: admin, configured: true, want: routeUnknownInput},
		{name: "admin text configured", in: private(kindText, ""), s: admin, configured: true, want: routeUnknownInput},

		{name: "group not configured command", in: group(kindCommand, "/start"), s: member, want: routeNotConfigured},
		{name: "group not configured text", in: group(kindText, ""), s: member, want: routeIgnored},
		{name: "group start", in: group(kindCommand, "/start"), s: member, configured: true, want: routeStart},
		{name: "group expense", in: group(kindCommand, "/expense"), s: member, configured: true, want: routeExpense},
		{name: "group expense not configured", in: group(kindCommand, "/expense"), s: member, want: routeNotConfigured},
		{name: "group expense with draft", in: group(kindCommand, "/expense"), s: member, configured: true, hasDraft: true, want: routeDraft},
		{name: "group setup is not for group", in: group(kindCommand, "/setup"), s: member, configured: true, want: routeUnknownInput},
		{name: "group text", in: group(kindText, ""), s: member, configured: true, want: routeIgnored},
		{name: "basic group start", in: incoming{chatType: models.ChatTypeGroup, kind: kindCommand, command: "/start"}, s: member, configured: true, want: routeStart},
	}
	for _, tt := range tests {
		got := pickRoute(tt.in, tt.s, tt.configured, tt.hasDraft)
		if got != tt.want {
			t.Errorf("%s: pickRoute = %d, want %d", tt.name, got, tt.want)
		}
	}
}
