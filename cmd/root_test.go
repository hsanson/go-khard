package cmd

import (
	"bytes"
	"github.com/hsanson/go-khard/internal/config"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestSenderFromMessage(t *testing.T) {
	message := "From: =?UTF-8?Q?Ada_Lovelace?= <ada@example.net>\r\nSubject: Test\r\n\r\nBody"
	sender, err := senderFromMessage(strings.NewReader(message))
	if err != nil {
		t.Fatal(err)
	}
	if sender.Name != "Ada Lovelace" || sender.Address != "ada@example.net" {
		t.Fatalf("sender = %#v", sender)
	}
}

func TestSenderFromMessageRequiresFromHeader(t *testing.T) {
	_, err := senderFromMessage(strings.NewReader("Subject: Test\r\n\r\nBody"))
	if err == nil {
		t.Fatal("message without From header succeeded")
	}
}

func TestSenderFromMessageDecodesISO2022JPName(t *testing.T) {
	message := "From: =?ISO-2022-JP?B?GyRCOzNFREJATzobKEI=?= <taro@example.jp>\r\n\r\nBody"
	sender, err := senderFromMessage(strings.NewReader(message))
	if err != nil {
		t.Fatal(err)
	}
	if sender.Name != "山田太郎" || sender.Address != "taro@example.jp" {
		t.Fatalf("sender = %#v", sender)
	}
}

func TestVersionCommand(t *testing.T) {
	oldVersion := version
	version = "v1.2.3"
	t.Cleanup(func() { version = oldVersion })

	command := newVersionCommand()
	var stdout bytes.Buffer
	command.SetOut(&stdout)
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	want := "go-khard v1.2.3 (" + runtime.Version() + ")\n"
	if stdout.String() != want {
		t.Fatalf("version output = %q, want %q", stdout.String(), want)
	}
}

func TestConfigFlagsAndHelpDoNotCreateFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	var output bytes.Buffer
	rootCmd.SetOut(&output)
	rootCmd.SetArgs([]string{"--help"})
	t.Cleanup(func() { rootCmd.SetArgs(nil); rootCmd.SetOut(nil) })
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(config.DefaultPath()); !os.IsNotExist(err) {
		t.Fatalf("help created app config: %v", err)
	}

	rootCmd.SetArgs([]string{"config", "list-addressbooks"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(config.DefaultPath()); err != nil {
		t.Fatalf("config startup did not create app file: %v", err)
	}
	if _, err := os.Stat(config.CalendarsPath()); !os.IsNotExist(err) {
		t.Fatalf("created shared collections: %v", err)
	}
}
