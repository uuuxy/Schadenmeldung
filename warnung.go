package main

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"strings"
	"time"
)

// Warnungen des Wächters (waechter.sh) über das Postfach, das in der App eingetragen ist. Er startet dafür
// einen eigenen kurzen Lauf des Programms, denn im Ernstfall steht die App still, und oft auch die
// Datenbank. Deshalb reicht er das Postfach selbst herein, so wie er es sich vorher gemerkt hat: Das
// Passwort ist weiter verschlüsselt und lässt sich nur mit SCHLUESSEL aus der .env öffnen.

const warnungHTML = `<!doctype html><html lang="de"><body style="margin:0;padding:24px 16px;background:#faf9fd;color:#1a1c1e;font-family:Roboto,'Segoe UI',Helvetica,Arial,sans-serif;font-size:16px;line-height:24px;">%s</body></html>`

// warnung ist der Befehl „schaden warnung AN BETREFF“. Einen Fehler in der .env übergeht er: Mit ihm startet
// die App nicht, und genau dann soll die Warnung noch ankommen. Wie bei der Anmeldung genügt der Name vor
// dem @, denn so darf die Adresse in ADMINS stehen.
func warnung(an, betreff string, ein io.Reader) error {
	k, _ := ladeKonfiguration()
	ctx, ende := context.WithTimeout(context.Background(), time.Minute)
	defer ende()
	return sendeWarnung(ctx, k, k.vervollstaendige(an), betreff, ein)
}

// sendeWarnung liest in der ersten Zeile das Postfach („adresse passwort“, das Passwort verschlüsselt und
// als Hex), danach den Text.
func sendeWarnung(ctx context.Context, k konfiguration, an, betreff string, ein io.Reader) error {
	leser := bufio.NewReader(ein)
	zeile, err := leser.ReadString('\n')
	if err != nil {
		return errors.New("das gemerkte Postfach fehlt")
	}
	adresse, geheimHex, _ := strings.Cut(strings.TrimSpace(zeile), " ")
	geheim, err := hex.DecodeString(geheimHex)
	if err != nil || adresse == "" || len(geheim) == 0 {
		return errors.New("das gemerkte Postfach ist nicht lesbar")
	}
	klar, err := entschluesseleGeheim(k.Schluessel, geheim)
	if err != nil {
		return fmt.Errorf("Passwort des Postfachs nicht lesbar, wurde SCHLUESSEL geändert? %w", err)
	}
	text, err := io.ReadAll(io.LimitReader(leser, 64<<10))
	if err != nil {
		return err
	}
	v := smtpVersender{k: k, zugang: func(context.Context) (zugang, error) { return zugang{adresse, adresse, string(klar)}, nil }}
	absaetze := strings.ReplaceAll(html.EscapeString(strings.TrimSpace(string(text))), "\n", "<br>")
	return v.sende(ctx, an, "", betreff, string(text), fmt.Sprintf(warnungHTML, absaetze))
}
