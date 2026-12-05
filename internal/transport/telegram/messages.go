package telegram

import "fmt"

const (
	coreCheckFailed              = "Данные не прошли проверку, перепроверьте и попробуйте еще раз"
	incorrectInput               = "Некорректный ввод"
	staleButton                  = "Кнопка неактуальна"
	callbackConfirmPrefix string = "confirm:"
	quoteMaxRunes                = 32
)

func quote(s string) string {
	r := []rune(s)
	if len(r) > quoteMaxRunes {
		return fmt.Sprintf("«%s…»", string(r[:quoteMaxRunes]))
	}
	return fmt.Sprintf("«%s»", s)
}
