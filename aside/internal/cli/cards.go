package cli

import (
	"errors"
	"net/http"
	"net/url"

	"aside/internal/viewer"
)

func latest(a App, in input) error {
	c, err := a.engine().card("/latest")
	if err != nil {
		return err
	}
	return a.say(in, c, viewer.Card(c, a.look()))
}

func more(a App, in input) error {
	c, err := a.engine().card("/latest")
	if err != nil {
		return err
	}
	return a.say(in, c, viewer.More(c))
}

func today(a App, in input) error {
	cards, err := a.engine().today()
	if err != nil {
		return err
	}
	if a.OutIsTerminal {
		return a.say(in, cards, viewer.Today(cards))
	}
	return a.say(in, cards, viewer.Rows(cards))
}

func open(a App, in input) error {
	e := a.engine()
	id, err := e.idOf(in.args[0])
	if err != nil {
		return err
	}
	c, err := e.card("/card/" + url.PathEscape(id))
	if err != nil {
		return err
	}
	return a.say(in, c, viewer.Card(c, a.look()))
}

func notForMe(a App, in input) error {
	e := a.engine()
	id, err := e.idOf(in.args[0])
	if err != nil {
		return err
	}
	if err := e.ask(http.MethodPost, "/not-for-me/"+url.PathEscape(id), nil); err != nil {
		return err
	}
	return a.say(in, data(map[string]string{"id": id}), "✓ Aside will lean away from this card's subject.\n")
}

func line(a App, in input) error {
	surface := "native"
	if in.text("session") == "" {
		surface = "viewer"
	}
	l, err := a.engine().line(in.text("session"), surface)
	if err != nil && !errors.Is(err, errNotRunning) { // a status row must not show that
		return err
	}
	text := ""
	if l.Text != "" {
		text = "◆ " + l.Text + "\n"
	}
	return a.say(in, l, text)
}
