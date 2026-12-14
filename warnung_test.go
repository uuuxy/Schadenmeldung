package main

import (
	"context"
	"encoding/hex"
	"net/mail"
	"strings"
	"testing"
)

func gemerktesPostfach(t *testing.T, schluessel []byte) string {
	t.Helper()
	geheim, err := verschluesseleGeheim(schluessel, []byte(postfachDesHausmeisters.passwort))
	if err != nil {
		t.Fatal(err)
	}
	return postfachDesHausmeisters.absender + " " + hex.EncodeToString(geheim) + "\n"
}

// Die Warnung des Wächters geht ohne Datenbank über das gemerkte Postfach der App raus.
func TestWarnungUeberDasPostfachDerApp(t *testing.T) {
	a := starteSMTPAttrappe(t, false)
	schluessel := []byte(strings.Repeat("k", schluesselLaenge))
	k := konfiguration{SMTPHost: a.host, SMTPPort: a.port, Lokal: true, Schluessel: schluessel}
	ein := strings.NewReader(gemerktesPostfach(t, schluessel) + "Seit 10 Minuten gestört.\nBetroffen: db: exited <1>;\n")
	if err := sendeWarnung(context.Background(), k, "admin@schule.de", "Schadensmeldung gestört", ein); err != nil {
		t.Fatal(err)
	}
	<-a.fertig
	if a.anmeldung != "\x00hm@schule.de\x00"+postfachDesHausmeisters.passwort || !strings.Contains(a.an, "<admin@schule.de>") {
		t.Errorf("Anmeldung %q, an %q", a.anmeldung, a.an)
	}
	m, err := mail.ReadMessage(strings.NewReader(string(a.daten)))
	if err != nil {
		t.Fatal(err)
	}
	if von := m.Header.Get("From"); !strings.Contains(von, "<hm@schule.de>") {
		t.Errorf("Absender %q", von)
	}
	for _, soll := range []string{"Seit 10 Minuten gest=C3=B6rt.", "exited <1>;", "exited &lt;1&gt;;", "<br>"} {
		if !strings.Contains(string(a.daten), soll) {
			t.Errorf("In der Mail fehlt %q", soll)
		}
	}
}

func TestWarnungOhneBrauchbaresPostfach(t *testing.T) {
	schluessel := []byte(strings.Repeat("k", schluesselLaenge))
	gut := gemerktesPostfach(t, schluessel)
	for name, fall := range map[string]struct {
		schluessel []byte
		ein        string
	}{
		"leer":               {schluessel, ""},
		"nur die Adresse":    {schluessel, "hm@schule.de\nText"},
		"kein Hex":           {schluessel, "hm@schule.de geheim\nText"},
		"anderer SCHLUESSEL": {[]byte(strings.Repeat("x", schluesselLaenge)), gut + "Text"},
		"ohne SCHLUESSEL":    {nil, gut + "Text"},
	} {
		// Ohne Mailserver: Ein brauchbares Postfach scheiterte erst beim Verbinden.
		err := sendeWarnung(context.Background(), konfiguration{Schluessel: fall.schluessel}, "admin@schule.de", "Test", strings.NewReader(fall.ein))
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "postfach") {
			t.Errorf("%s: %v, erwartet einen Hinweis aufs Postfach", name, err)
		}
	}
}

// Steht etwas anderes falsch in der .env, startet die App nicht; die Mail-Angaben sind trotzdem da.
func TestWarnungTrotzFehlerInDerEnv(t *testing.T) {
	t.Setenv("FOTO_TAGE", "kaputt")
	t.Setenv("SMTP_HOST", "mail.schule.de")
	t.Setenv("SCHLUESSEL", strings.Repeat("ab", schluesselLaenge))
	t.Setenv("ANMELDE_DOMAINS", "schule.de")
	k, err := ladeKonfiguration()
	if err == nil {
		t.Fatal("FOTO_TAGE=kaputt wird angenommen")
	}
	if k.SMTPHost != "mail.schule.de" || len(k.Schluessel) != schluesselLaenge || k.vervollstaendige("admin") != "admin@schule.de" {
		t.Errorf("Mail-Angaben fehlen: Host %q, Schlüssel %d Byte, %q", k.SMTPHost, len(k.Schluessel), k.vervollstaendige("admin"))
	}
}

// Ein unbekannter Befehl startet die App nicht ein zweites Mal.
func TestUnbekannterBefehl(t *testing.T) {
	for _, args := range [][]string{{"warnug"}, {"warnung"}, {"gesund", "x"}} {
		if err := befehl(args); err == nil {
			t.Errorf("%v wird angenommen", args)
		}
	}
}
