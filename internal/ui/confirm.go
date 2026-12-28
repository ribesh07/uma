package ui

import (
	"bufio"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
)

// Confirm asks a yes or no question, anything but y means no
func Confirm(question string) bool {
	answer := strings.ToLower(ask(question + " [y/N] "))
	return answer == "y" || answer == "yes"
}

// ConfirmWord asks to type a word, for things that cannot be undone
func ConfirmWord(question, word string) bool {
	return ask(question+" Type "+Header.Render(word)+" to continue: ") == word
}

func ask(question string) string {
	if !Interactive() {
		return ""
	}
	lipgloss.Print(question)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return ""
	}
	return strings.TrimSpace(line)
}
