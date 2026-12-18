package spec

import (
	"fmt"
	"slices"
	"strings"
)

// Aggregate is everything the aggregate templates place.
type Aggregate struct {
	ModulePath string
	Module     Names
	ModuleDir  string // relative to the root, such as internal/payments
	Name       Names
	Plural     Names
	Fields     []Field
	PublicID   bool
	Exported   bool // the module has no go-ddd markers: export the wire function
	JSONSnake  bool
	Version    string // the migration's version, a UTC timestamp
}

// clashes are package names the generated files already import.
var clashes = map[string]bool{
	"time": true, "strings": true, "uuid": true, "context": true, "errors": true, "fmt": true,
	"http": true, "fiber": true, "gorm": true, "json": true, "application": true, "domain": true,
	"httpx": true, "command": true, "query": true, "persistence": true, "platform": true,
	"database": true, "shareddomain": true, "transporthttp": true, "slog": true, "big": true,
	"rand": true, "sql": true, "embed": true, "goose": true, "oidc": true, "auth": true, "config": true,
}

// Clash reports whether Go or the generated code already uses a package name.
func Clash(pkg string) bool { return goKeywords[pkg] || clashes[pkg] }

// Check refuses names that would not compile or would collide.
func (a Aggregate) Check() error {
	pkg := a.Name.Lower
	if Clash(pkg) {
		return fmt.Errorf("aggregate %q: its package would be %q, which Go or the generated code already uses; choose another name", a.Name.Raw, pkg)
	}
	taken := map[string]string{
		a.Name.Pascal: "the aggregate", "New": "the constructor", "Restore": "the constructor", "NewParams": "the constructor's parameters", "Changes": "the update",
		"Snapshot": "the snapshot", "Repository": "the repository port", "Created": "an event",
		"Updated": "an event", "Archived": "an event",
	}
	for _, f := range a.Fields {
		if !f.IsEnum() {
			continue
		}
		if what, ok := taken[f.Type]; ok {
			return fmt.Errorf("field %q: its vocabulary type %s would clash with %s; rename the field", f.Raw, f.Type, what)
		}
		taken[f.Type] = "a vocabulary"
	}
	return nil
}

// Pkg is the domain package's name, such as payment.
func (a Aggregate) Pkg() string { return a.Name.Lower }

// Q qualifies the domain package's names outside it, such as "payment.".
func (a Aggregate) Q() string { return a.Name.Lower + "." }

// Table is the aggregate's table.
func (a Aggregate) Table() string { return a.Plural.Snake }

// Route is the aggregate's path under the API, without a slash.
func (a Aggregate) Route() string { return a.Plural.Kebab }

// Recv names the aggregate in generated code: the methods' receiver and the
// handlers' variable. It is the shortest prefix of the name that no
// generated code already uses, such as p for Payment.
func (a Aggregate) Recv() string {
	c := a.Name.Camel
	for n := 1; n <= len(c); n++ {
		if v := c[:n]; !locals[v] && !goKeywords[v] && v != a.Name.Lower {
			return v
		}
	}
	return c + "Agg"
}

// locals are names generated code declares next to the aggregate's variable.
var locals = map[string]bool{
	"h": true, "c": true, "s": true, "v": true, "e": true, "r": true, "n": true, "w": true, "q": true,
	"k": true, "m": true, "x": true, "g": true, "id": true, "in": true, "ok": true, "tx": true, "db": true,
	"ec": true, "err": true, "ctx": true, "cmd": true, "now": true, "out": true, "rec": true, "res": true,
	"key": true, "row": true, "ids": true, "log": true, "req": true, "repo": true, "page": true, "view": true,
}

// Perm names the permission of an action, such as payments.payment.create.
// The same name keys the action's operation receipts.
func (a Aggregate) Perm(action string) string {
	return a.Module.Kebab + "." + a.Name.Kebab + "." + action
}

// Event names an event, such as payments.payment.created.
func (a Aggregate) Event(fact string) string { return a.Perm(fact) }

// Code is a stable error code, such as payments.payment_not_found.
func (a Aggregate) Code(suffix string) string {
	return a.Module.Snake + "." + a.Name.Snake + "_" + suffix
}

// Wire is the name of the function that composes the slice.
func (a Aggregate) Wire() string {
	if a.Exported {
		return "Wire" + a.Name.Pascal
	}
	return "wire" + a.Name.Pascal
}

// KeyGetter is the getter of the ID callers know: PublicID or ID.
func (a Aggregate) KeyGetter() string {
	if a.PublicID {
		return "PublicID"
	}
	return "ID"
}

// GetMethod is the repository method that finds by the ID callers know.
func (a Aggregate) GetMethod() string {
	if a.PublicID {
		return "GetByPublicID"
	}
	return "Get"
}

// IDColumn is the column of the ID callers know.
func (a Aggregate) IDColumn() string {
	if a.PublicID {
		return "public_id"
	}
	return "id"
}

// HasUnique reports whether any field is unique.
func (a Aggregate) HasUnique() bool {
	for _, f := range a.Fields {
		if f.Unique {
			return true
		}
	}
	return false
}

// Enums are the vocabulary fields.
func (a Aggregate) Enums() []Field { return a.filter(Field.IsEnum) }

// RequiredTexts are the text fields the domain requires to be non-blank.
func (a Aggregate) RequiredTexts() []Field {
	return a.filter(func(f Field) bool { return f.IsText() && !f.Optional })
}

func (a Aggregate) filter(keep func(Field) bool) []Field {
	var out []Field
	for _, f := range a.Fields {
		if keep(f) {
			out = append(out, f)
		}
	}
	return out
}

// JSON spells a fixed key in the project's JSON case.
func (a Aggregate) JSON(camel string) string {
	if !a.JSONSnake {
		return camel
	}
	n, _ := NewNames(camel)
	return n.Snake
}

// Import is the import path of a folder of the module.
func (a Aggregate) Import(sub string) string {
	return strings.TrimSuffix(a.ModulePath+"/"+a.ModuleDir+"/"+sub, "/")
}

// Shared is the import path of a kernel or platform package, such as shared/domain.
func (a Aggregate) Shared(sub string) string { return a.ModulePath + "/internal/" + sub }

// Command is a command on an existing aggregate, for go-ddd generate command.
type Command struct {
	Aggregate
	Command Names   // CapturePayment
	Method  Names   // Capture
	Fact    Names   // Captured
	Fields  []Field // the command's own fields
}

// NewCommand names a command on agg: "Capture" and "CapturePayment" both
// give the command CapturePayment and the method Capture. fact overrides
// the event's name, which is otherwise the method in the past tense.
func NewCommand(agg Aggregate, name, fact string, fields []Field) (Command, error) {
	n, err := NewNames(name)
	if err != nil {
		return Command{}, fmt.Errorf("command name: %w", err)
	}
	words, aggWords := strings.Split(n.Snake, "_"), strings.Split(agg.Name.Snake, "_")
	method, found := withoutWords(words, aggWords)
	if len(method) == 0 {
		return Command{}, fmt.Errorf("command %q: name the action, such as Capture%s", name, agg.Name.Pascal)
	}
	m, err := NewNames(strings.Join(method, "_"))
	if err != nil {
		return Command{}, err
	}
	cmdName := n
	if !found {
		if cmdName, err = NewNames(n.Snake + "_" + agg.Name.Snake); err != nil {
			return Command{}, err
		}
	}
	if fact == "" {
		fact = PastTense(m.Pascal)
	}
	f, err := NewNames(fact)
	if err != nil {
		return Command{}, fmt.Errorf("event name: %w", err)
	}
	return Command{Aggregate: agg, Command: cmdName, Method: m, Fact: f, Fields: fields}, nil
}

// withoutWords removes the first run of sub from words.
func withoutWords(words, sub []string) ([]string, bool) {
	for i := 0; i+len(sub) <= len(words); i++ {
		if slices.Equal(words[i:i+len(sub)], sub) {
			return append(slices.Clone(words[:i]), words[i+len(sub):]...), true
		}
	}
	return words, false
}

// Operation names the command's permission and receipts, such as payments.payment.capture.
func (c Command) Operation() string { return c.Perm(c.Method.Kebab) }

// EventName names the command's event, such as payments.payment.captured.
func (c Command) EventName() string { return c.Event(c.Fact.Kebab) }

// NotWritten names the error the method returns until its rule is written.
func (c Command) NotWritten() string { return "Err" + c.Method.Pascal + "NotWritten" }

// PastTense puts the first word of an action in the past tense: Capture
// gives Captured, MarkPaid gives MarkedPaid. Pass --event when it guesses wrong.
func PastTense(action string) string {
	words := splitWords(action)
	first := strings.ToLower(words[0])
	past, ok := irregularPast[first]
	switch {
	case ok:
	case strings.HasSuffix(first, "e"):
		past = first + "d"
	case strings.HasSuffix(first, "y") && len(first) > 1 && !strings.ContainsRune("aeiou", rune(first[len(first)-2])):
		past = first[:len(first)-1] + "ied"
	default:
		past = first + "ed"
	}
	words[0] = past
	n, _ := NewNames(strings.Join(words, "_"))
	return n.Pascal
}

var irregularPast = map[string]string{
	"pay": "paid", "send": "sent", "submit": "submitted", "set": "set", "reset": "reset", "put": "put",
	"freeze": "frozen", "hold": "held", "split": "split", "stop": "stopped", "plan": "planned",
	"ship": "shipped", "admit": "admitted", "commit": "committed", "cancel": "canceled", "refund": "refunded",
	"withdraw": "withdrawn", "write": "written", "begin": "begun", "lead": "led", "bind": "bound",
}

// Vocabulary is a vocabulary file in an aggregate's domain package.
type Vocabulary struct {
	Aggregate
	F Field
}
