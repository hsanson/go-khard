package contact

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/emersion/go-vcard"
	"github.com/hsanson/go-khard/internal/config"
)

type Contact struct {
	Card vcard.Card
	Path string
	Book config.Source
}

func (c Contact) Name() string {
	if v := strings.TrimSpace(c.Card.Value(vcard.FieldFormattedName)); v != "" {
		return v
	}
	return strings.TrimSpace(c.Card.Value(vcard.FieldOrganization))
}
func (c Contact) Emails() []string { return clean(c.Card.Values(vcard.FieldEmail)) }
func (c Contact) Phones() []string { return clean(c.Card.Values(vcard.FieldTelephone)) }
func (c Contact) PreferredEmail() string {
	return preferredContactValue(c.Card[vcard.FieldEmail])
}
func (c Contact) PreferredPhone() string {
	return preferredContactValue(c.Card[vcard.FieldTelephone])
}
func (c Contact) SearchText() string {
	return strings.ToLower(strings.Join(append(append([]string{c.Name()}, c.Emails()...), c.Phones()...), " "))
}

func SimilarContacts(contacts []Contact, name, email string) []Contact {
	name = normalizedMatchText(name)
	email = strings.ToLower(strings.TrimSpace(email))
	local := email
	if at := strings.LastIndexByte(local, '@'); at >= 0 {
		local = local[:at]
	}
	var out []Contact
	for _, candidate := range contacts {
		similar := false
		for _, existing := range candidate.Emails() {
			existing = strings.ToLower(strings.TrimSpace(existing))
			existingLocal := existing
			if at := strings.LastIndexByte(existingLocal, '@'); at >= 0 {
				existingLocal = existingLocal[:at]
			}
			if existing == email || (local != "" && existingLocal == local) {
				similar = true
				break
			}
		}
		candidateName := normalizedMatchText(candidate.Name())
		if !similar && name != "" && candidateName != "" {
			similar = name == candidateName ||
				strings.Contains(name, candidateName) ||
				strings.Contains(candidateName, name) ||
				sharesNameToken(name, candidateName)
		}
		if similar {
			out = append(out, candidate)
		}
	}
	return out
}

func normalizedMatchText(value string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(value))), " ")
}

func sharesNameToken(a, b string) bool {
	tokens := map[string]bool{}
	for _, token := range strings.Fields(a) {
		if len([]rune(token)) >= 3 {
			tokens[token] = true
		}
	}
	for _, token := range strings.Fields(b) {
		if tokens[token] && len([]rune(token)) >= 3 {
			return true
		}
	}
	return false
}

func preferredContactValue(fields []*vcard.Field) string {
	ranked := make([]*vcard.Field, 0, len(fields))
	for _, field := range fields {
		if field != nil && strings.TrimSpace(field.Value) != "" {
			ranked = append(ranked, field)
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		left, right := contactFieldScore(ranked[i]), contactFieldScore(ranked[j])
		if left != right {
			return left > right
		}
		leftValue := strings.ToLower(strings.TrimSpace(ranked[i].Value))
		rightValue := strings.ToLower(strings.TrimSpace(ranked[j].Value))
		if leftValue != rightValue {
			return leftValue < rightValue
		}
		return ranked[i].Value < ranked[j].Value
	})
	if len(ranked) > 0 {
		return strings.TrimSpace(ranked[0].Value)
	}
	return ""
}

func contactFieldScore(field *vcard.Field) int {
	if field == nil {
		return 0
	}
	scores := map[string]int{
		"pref": 100,
		"cell": 50,
		"main": 40,
		"work": 30,
		"home": 20,
		"fax":  -50,
	}
	score := 0
	for _, typ := range field.Params.Types() {
		score += scores[strings.ToLower(strings.TrimSpace(typ))]
	}
	return score
}

type Store struct{ Config *config.Config }

func NewStore(cfg *config.Config) *Store { return &Store{Config: cfg} }

type legacyVCardReader struct {
	reader  *bufio.Reader
	pending []byte
	long    []byte
	err     error
}

// go-vcard does not map vCard 2.1 bare type parameters and can consume the
// field value as a parameter, so normalize typed properties while streaming.
func newLegacyVCardReader(reader io.Reader) io.Reader {
	return &legacyVCardReader{reader: bufio.NewReader(reader)}
}

func (r *legacyVCardReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(r.pending) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		line, err := r.readLine()
		r.pending = normalizeLegacyTypeParameters(line)
		r.err = err
		if len(r.pending) == 0 && err != nil {
			return 0, err
		}
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

func (r *legacyVCardReader) readLine() ([]byte, error) {
	for {
		chunk, err := r.reader.ReadSlice('\n')
		if len(r.long) == 0 && err != bufio.ErrBufferFull {
			return chunk, err
		}
		r.long = append(r.long, chunk...)
		if err == bufio.ErrBufferFull {
			continue
		}
		line := r.long
		r.long = nil
		return line, err
	}
}

func normalizeLegacyTypeParameters(line []byte) []byte {
	if len(line) == 0 || line[0] == ' ' || line[0] == '\t' {
		return line
	}
	nameEnd, valueStart := -1, -1
	quoted := false
	for i, char := range line {
		if char == '"' && (i == 0 || line[i-1] != '\\') {
			quoted = !quoted
		}
		if quoted {
			continue
		}
		if nameEnd < 0 && (char == ';' || char == ':') {
			nameEnd = i
		}
		if char == ':' {
			valueStart = i
			break
		}
	}
	if nameEnd < 0 || valueStart < 0 || line[nameEnd] == ':' {
		return line
	}
	name := line[:nameEnd]
	if dot := bytes.LastIndexByte(name, '.'); dot >= 0 {
		name = name[dot+1:]
	}
	if !bytes.EqualFold(name, []byte(vcard.FieldEmail)) &&
		!bytes.EqualFold(name, []byte(vcard.FieldTelephone)) &&
		!bytes.EqualFold(name, []byte(vcard.FieldAddress)) {
		return line
	}

	bareCount := 0
	start, quoted := nameEnd+1, false
	for i := start; i <= valueStart; i++ {
		if i < valueStart && line[i] == '"' && (i == 0 || line[i-1] != '\\') {
			quoted = !quoted
		}
		if i < valueStart && (line[i] != ';' || quoted) {
			continue
		}
		value := bytes.TrimSpace(line[start:i])
		if len(value) > 0 && bytes.IndexByte(value, '=') < 0 {
			bareCount++
		}
		start = i + 1
	}
	if bareCount == 0 {
		return line
	}
	normalized := make([]byte, 0, len(line)+len("TYPE=")*bareCount)
	normalized = append(normalized, line[:nameEnd+1]...)
	start, quoted = nameEnd+1, false
	for i := start; i <= valueStart; i++ {
		if i < valueStart && line[i] == '"' && (i == 0 || line[i-1] != '\\') {
			quoted = !quoted
		}
		if i < valueStart && (line[i] != ';' || quoted) {
			continue
		}
		value := line[start:i]
		if trimmed := bytes.TrimSpace(value); len(trimmed) > 0 && bytes.IndexByte(trimmed, '=') < 0 {
			normalized = append(normalized, "TYPE="...)
			value = trimmed
		}
		normalized = append(normalized, value...)
		if i < valueStart {
			normalized = append(normalized, ';')
		}
		start = i + 1
	}
	return append(normalized, line[valueStart:]...)
}

func (s *Store) Load() ([]Contact, error) {
	var out []Contact
	for _, book := range s.Config.Addressbooks() {
		entries, err := os.ReadDir(book.Path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read %s: %w", book.Path, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".vcf") {
				continue
			}
			path := filepath.Join(book.Path, e.Name())
			f, err := os.Open(path)
			if err != nil {
				return nil, err
			}
			dec := vcard.NewDecoder(newLegacyVCardReader(f))
			for {
				card, decodeErr := dec.Decode()
				if decodeErr == io.EOF {
					break
				}
				if decodeErr != nil {
					_ = f.Close()
					return nil, fmt.Errorf("decode %s: %w", path, decodeErr)
				}
				out = append(out, Contact{Card: card, Path: path, Book: book})
			}
			_ = f.Close()
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name()) < strings.ToLower(out[j].Name()) })
	return out, nil
}

func (s *Store) writableBook(book config.Source) error {
	for _, source := range s.Config.Sources {
		if source.Path == book.Path && source.HasType("contacts") {
			if source.Readonly {
				return fmt.Errorf("addressbook %s is read-only", source.Name())
			}
			return nil
		}
	}
	return fmt.Errorf("addressbook %s does not support contacts", book.Path)
}

func (s *Store) Save(card vcard.Card, book config.Source, existing string) (string, error) {
	if err := s.writableBook(book); err != nil {
		return "", err
	}
	if existing != "" && filepath.Clean(filepath.Dir(existing)) != filepath.Clean(book.Path) {
		return "", fmt.Errorf("existing contact is outside addressbook %s", book.Path)
	}
	if err := os.MkdirAll(book.Path, 0o755); err != nil {
		return "", err
	}
	if card.Value(vcard.FieldVersion) == "" {
		card.SetValue(vcard.FieldVersion, "4.0")
	}
	if card.Value(vcard.FieldUID) == "" {
		card.SetValue(vcard.FieldUID, newID())
	}
	card.SetValue(vcard.FieldRevision, time.Now().UTC().Format("20060102T150405Z"))
	path := existing
	if path == "" || filepath.Clean(filepath.Dir(path)) != filepath.Clean(book.Path) {
		path = filepath.Join(book.Path, safeName(card.Value(vcard.FieldUID))+".vcf")
	}
	tmp, err := os.CreateTemp(book.Path, ".go-khard-*.vcf")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err = vcard.NewEncoder(tmp).Encode(card); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return "", err
	}
	return path, nil
}

func (s *Store) Delete(c Contact) error {
	if err := s.writableBook(c.Book); err != nil {
		return err
	}
	if filepath.Clean(filepath.Dir(c.Path)) != filepath.Clean(c.Book.Path) {
		return fmt.Errorf("contact is outside addressbook %s", c.Book.Path)
	}
	return os.Remove(c.Path)
}

func Clone(card vcard.Card) vcard.Card {
	out := make(vcard.Card, len(card))
	for k, fields := range card {
		for _, f := range fields {
			cp := *f
			cp.Params = cloneParams(f.Params)
			out[k] = append(out[k], &cp)
		}
	}
	return out
}

func Merge(cards []vcard.Card, scalarChoices map[string]string) vcard.Card {
	out := make(vcard.Card)
	for _, card := range cards {
		for key, fields := range card {
			if key == vcard.FieldUID || key == vcard.FieldRevision || key == vcard.FieldVersion {
				continue
			}
			if key == vcard.FieldName {
				continue
			}
			if isListField(key) {
				seen := map[string]bool{}
				for _, old := range out[key] {
					seen[old.Value] = true
				}
				for _, f := range fields {
					if !seen[f.Value] {
						cp := *f
						cp.Params = cloneParams(f.Params)
						out.Add(key, &cp)
						seen[f.Value] = true
					}
				}
			} else if len(out[key]) == 0 {
				for _, f := range fields {
					cp := *f
					cp.Params = cloneParams(f.Params)
					out.Add(key, &cp)
				}
			}
		}
	}
	name := mergeName(cards)
	for key, value := range scalarChoices {
		switch key {
		case "name-prefix":
			name.HonorificPrefix = value
		case "name-first":
			name.GivenName = value
		case "name-additional":
			name.AdditionalName = value
		case "name-last":
			name.FamilyName = value
		case "name-suffix":
			name.HonorificSuffix = value
		default:
			if value != "" {
				out.SetValue(key, value)
			}
		}
	}
	if name.FamilyName != "" || name.GivenName != "" || name.AdditionalName != "" ||
		name.HonorificPrefix != "" || name.HonorificSuffix != "" {
		out.SetName(name)
	}
	for _, key := range []string{vcard.FieldBirthday, vcard.FieldAnniversary, "DEATHDATE"} {
		if value := out.Value(key); value != "" {
			out.SetValue(key, normalizedScalarValue(key, value))
		}
	}
	out.SetValue(vcard.FieldUID, newID())
	out.SetValue(vcard.FieldVersion, "4.0")
	return out
}

func Conflicts(cards []vcard.Card) map[string][]string {
	all := map[string][]string{}
	for _, c := range cards {
		for k, fs := range c {
			if k == vcard.FieldName {
				continue
			}
			if isListField(k) || k == vcard.FieldUID || k == vcard.FieldRevision || k == vcard.FieldVersion {
				continue
			}
			for _, f := range fs {
				value := normalizedScalarValue(k, f.Value)
				if value != "" && !contains(all[k], value) {
					all[k] = append(all[k], value)
				}
			}
		}
	}
	for _, key := range []string{"name-prefix", "name-first", "name-additional", "name-last", "name-suffix"} {
		for _, card := range cards {
			value := nameComponent(card.Name(), key)
			if value != "" && !contains(all[key], value) {
				all[key] = append(all[key], value)
			}
		}
	}
	for k, values := range all {
		if len(values) < 2 {
			delete(all, k)
		}
	}
	return all
}
func normalizedScalarValue(key, value string) string {
	value = strings.TrimSpace(value)
	if key == vcard.FieldBirthday || key == vcard.FieldAnniversary || key == "DEATHDATE" {
		if parsed, err := time.Parse("20060102", value); err == nil {
			return parsed.Format("2006-01-02")
		}
	}
	return value
}
func mergeName(cards []vcard.Card) *vcard.Name {
	name := &vcard.Name{}
	for _, card := range cards {
		current := card.Name()
		if current == nil {
			continue
		}
		if name.HonorificPrefix == "" {
			name.HonorificPrefix = current.HonorificPrefix
		}
		if name.GivenName == "" {
			name.GivenName = current.GivenName
		}
		if name.AdditionalName == "" {
			name.AdditionalName = current.AdditionalName
		}
		if name.FamilyName == "" {
			name.FamilyName = current.FamilyName
		}
		if name.HonorificSuffix == "" {
			name.HonorificSuffix = current.HonorificSuffix
		}
	}
	return name
}
func nameComponent(name *vcard.Name, key string) string {
	if name == nil {
		return ""
	}
	switch key {
	case "name-prefix":
		return name.HonorificPrefix
	case "name-first":
		return name.GivenName
	case "name-additional":
		return name.AdditionalName
	case "name-last":
		return name.FamilyName
	case "name-suffix":
		return name.HonorificSuffix
	default:
		return ""
	}
}
func isListField(key string) bool {
	switch key {
	case vcard.FieldEmail, vcard.FieldTelephone, vcard.FieldAddress, vcard.FieldURL,
		vcard.FieldNickname, vcard.FieldCategories, vcard.FieldOrganization,
		vcard.FieldTitle, vcard.FieldRole:
		return true
	default:
		return strings.HasPrefix(strings.ToUpper(key), "X-")
	}
}

func clean(in []string) []string {
	var out []string
	for _, v := range in {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}
func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
func cloneParams(in vcard.Params) vcard.Params {
	out := make(vcard.Params, len(in))
	for key, values := range in {
		out[key] = append([]string(nil), values...)
	}
	return out
}
func newID() string { b := make([]byte, 16); _, _ = rand.Read(b); return hex.EncodeToString(b) }
func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == 0 {
			return '-'
		}
		return r
	}, s)
	if s == "" {
		return newID()
	}
	return s
}
