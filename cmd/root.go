package cmd

import (
	"fmt"
	"io"
	"mime"
	"net/mail"
	"os"
	"runtime"
	"strings"

	"github.com/hsanson/go-khard/internal/config"
	"github.com/hsanson/go-khard/internal/contact"
	"github.com/hsanson/go-khard/internal/tui"
	"github.com/spf13/cobra"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/transform"
)

var (
	cfgPath, calendarsPath, khalPath string
	version                          = "devel"
)

var rootCmd = &cobra.Command{
	Use:   "go-khard [query]",
	Short: "Interactive vCard address book",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig(cmd)
		if err != nil {
			return err
		}
		store := contact.NewStore(cfg)
		if len(args) == 1 {
			return runQuery(store, args[0])
		}
		return tui.Run(store, cfg)
	},
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgPath, "config", "", "go-khard app TOML config (default: XDG_CONFIG_HOME/go-khard/config.toml)")
	rootCmd.PersistentFlags().StringVar(&calendarsPath, "calendars", "", "shared collections TOML (default: XDG_CONFIG_HOME/go-khal/calendars.toml)")
	rootCmd.PersistentFlags().StringVar(&khalPath, "khal-config", "", "khal compatibility output (default: ~/.config/khal/config)")
	rootCmd.AddCommand(newVersionCommand())
	rootCmd.AddCommand(newConfigCommand())
	rootCmd.AddCommand(newQueryCommand())
	rootCmd.AddCommand(newAddEmailCommand())
}
func appConfigPath() string {
	if cfgPath != "" {
		return cfgPath
	}
	return config.DefaultPath()
}
func sharedCalendarsPath() string {
	if calendarsPath != "" {
		return calendarsPath
	}
	return config.CalendarsPath()
}
func compatibilityPath() string {
	if khalPath != "" {
		return khalPath
	}
	return config.DefaultKhalPath()
}
func loadConfig(cmd *cobra.Command) (*config.Config, error) {
	return config.Load(appConfigPath(), sharedCalendarsPath())
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "go-khard %s (%s)\n", version, runtime.Version())
			return err
		},
	}
}

func newQueryCommand() *cobra.Command {
	return &cobra.Command{
		Use: "query <text>", Short: "neomutt query_command compatible contact query",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(cmd)
			if err != nil {
				return err
			}
			return runQuery(contact.NewStore(cfg), args[0])
		},
	}
}

func newAddEmailCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "add-email",
		Short: "Add the sender of an email read from standard input",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			sender, err := senderFromMessage(cmd.InOrStdin())
			if err != nil {
				return err
			}
			cfg, err := loadConfig(cmd)
			if err != nil {
				return err
			}
			return tui.RunAddEmail(contact.NewStore(cfg), cfg, sender)
		},
	}
}

func senderFromMessage(r io.Reader) (*mail.Address, error) {
	message, err := mail.ReadMessage(r)
	if err != nil {
		return nil, fmt.Errorf("read email: %w", err)
	}
	from := strings.TrimSpace(message.Header.Get("From"))
	if from == "" {
		return nil, fmt.Errorf("email has no From header")
	}
	parser := mail.AddressParser{WordDecoder: &mime.WordDecoder{CharsetReader: mimeCharsetReader}}
	addresses, err := parser.ParseList(from)
	if err != nil {
		return nil, fmt.Errorf("parse From header: %w", err)
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("email has no sender address")
	}
	return addresses[0], nil
}

func mimeCharsetReader(charset string, input io.Reader) (io.Reader, error) {
	encoding, err := htmlindex.Get(strings.TrimSpace(charset))
	if err != nil {
		return nil, fmt.Errorf("unsupported charset %q: %w", charset, err)
	}
	if encoding == nil {
		return input, nil
	}
	return transform.NewReader(input, encoding.NewDecoder()), nil
}

func runQuery(store *contact.Store, query string) error {
	contacts, err := store.Load()
	if err != nil {
		return err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	fmt.Println("go-khard query results")
	for _, c := range contacts {
		if q != "" && !fuzzy(c.SearchText(), q) {
			continue
		}
		for _, email := range c.Emails() {
			fmt.Printf("%s\t%s\n", email, c.Name())
		}
	}
	return nil
}

func fuzzy(text, query string) bool {
	i := 0
	q := []rune(query)
	for _, r := range text {
		if i < len(q) && r == q[i] {
			i++
		}
	}
	return i == len(q)
}
