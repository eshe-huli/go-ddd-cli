package spec

import (
	"fmt"
	"regexp"
	"strings"
)

// Kind is a field type a developer can ask for.
type Kind string

const (
	KindString Kind = "string" // up to 255 characters
	KindText   Kind = "text"   // no length limit
	KindInt    Kind = "int"    // int64
	KindFloat  Kind = "float"  // float64; never for money
	KindBool   Kind = "bool"
	KindTime   Kind = "time" // instant, RFC 3339 at the edge
	KindDate   Kind = "date" // calendar date, 2006-01-02 at the edge
	KindUUID   Kind = "uuid" // a reference to another aggregate
	KindMoney  Kind = "money"
	KindEnum   Kind = "enum" // a vocabulary: enum(draft,active)
)

// Kinds lists every kind in the order the help text shows them.
var Kinds = []Kind{KindString, KindText, KindInt, KindFloat, KindBool, KindTime, KindDate, KindUUID, KindMoney, KindEnum}

// Field is one field of an aggregate, with every snippet the templates need.
type Field struct {
	Names
	Kind     Kind
	Optional bool
	Unique   bool
	Index    bool
	Values   []EnumValue // enum only
	Type     string      // enum only: the vocabulary's type name, such as Status
	JSON     string      // key at the edge, in the project's JSON case
}

// EnumValue is one member of a vocabulary.
type EnumValue struct {
	Const string // StatusDraft
	Value string // draft
}

var enumSpec = regexp.MustCompile(`^enum\((.+)\)$`)
var enumValue = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// reserved names belong to every generated aggregate.
var reserved = map[string]bool{
	"id": true, "public_id": true, "created_at": true, "updated_at": true, "archived_at": true,
	"version": true, "snapshot": true, "update": true, "archive": true, "record": true,
	"pull_events": true, "events": true, "aggregate_root": true,
}

// Reserved reports whether every aggregate already has the field, such as created_at.
func Reserved(snake string) bool { return reserved[snake] }

// Keyword reports whether a field name is a Go keyword, which no field can be called.
func Keyword(camel string) bool { return goKeywords[camel] }

// ParseFields reads "name:type[:optional][:unique][:index] ..." separated by spaces.
func ParseFields(s string, jsonSnake bool) ([]Field, error) {
	var fields []Field
	seen := map[string]bool{}
	for _, part := range strings.Fields(s) {
		f, err := parseField(part)
		if err != nil {
			return nil, err
		}
		if seen[f.Snake] {
			return nil, fmt.Errorf("field %q appears twice", f.Raw)
		}
		seen[f.Snake] = true
		f.JSON = f.JS
		if jsonSnake {
			f.JSON = f.Snake
		}
		fields = append(fields, f)
	}
	return fields, nil
}

func parseField(part string) (Field, error) {
	name, rest, ok := strings.Cut(part, ":")
	if !ok || rest == "" {
		return Field{}, fmt.Errorf("field %q: write name:type, such as amount:money", part)
	}
	names, err := NewNames(name)
	if err != nil {
		return Field{}, fmt.Errorf("field %q: %w", part, err)
	}
	if reserved[names.Snake] {
		return Field{}, fmt.Errorf("field %q: every aggregate already has %s", part, names.Camel)
	}
	if goKeywords[names.Camel] {
		return Field{}, fmt.Errorf("field %q: %s is a Go keyword; choose another name, such as %sName", part, names.Camel, names.Camel)
	}
	f := Field{Names: names}
	segments := strings.Split(rest, ":")
	typ := segments[0]
	if m := enumSpec.FindStringSubmatch(typ); m != nil {
		f.Kind = KindEnum
		f.Type = names.Pascal
		for _, v := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ',' || r == '|' }) {
			if !enumValue.MatchString(v) {
				return Field{}, fmt.Errorf("field %q: vocabulary value %q must be lower_snake_case", part, v)
			}
			vn, _ := NewNames(v)
			f.Values = append(f.Values, EnumValue{Const: f.Type + vn.Pascal, Value: v})
		}
		if len(f.Values) < 2 {
			return Field{}, fmt.Errorf("field %q: a vocabulary needs at least two values, such as enum(draft,active)", part)
		}
	} else {
		f.Kind = Kind(typ)
		known := false
		for _, k := range Kinds {
			known = known || (k == f.Kind && k != KindEnum)
		}
		if !known {
			return Field{}, fmt.Errorf("field %q: unknown type %q (use %s or enum(a,b))", part, typ, kindList())
		}
	}
	for _, mod := range segments[1:] {
		switch mod {
		case "optional":
			f.Optional = true
		case "unique":
			f.Unique = true
		case "index":
			f.Index = true
		default:
			return Field{}, fmt.Errorf("field %q: unknown modifier %q (use optional, unique or index)", part, mod)
		}
	}
	if f.Kind == KindMoney && f.Unique {
		return Field{}, fmt.Errorf("field %q: an amount cannot be unique", part)
	}
	if (f.Kind == KindText || f.Kind == KindFloat || f.Kind == KindBool) && f.Unique {
		return Field{}, fmt.Errorf("field %q: %s fields cannot be unique; use string or uuid", part, f.Kind)
	}
	return f, nil
}

func kindList() string {
	var s []string
	for _, k := range Kinds[:len(Kinds)-1] {
		s = append(s, string(k))
	}
	return strings.Join(s, ", ")
}

// ptr prefixes t with * for optional fields.
func (f Field) ptr(t string) string {
	if f.Optional {
		return "*" + t
	}
	return t
}

// BaseType is the domain type without the pointer of an optional field.
// q qualifies the vocabulary type outside its domain package, such as "payment.".
func (f Field) BaseType(q string) string {
	switch f.Kind {
	case KindString, KindText:
		return "string"
	case KindInt:
		return "int64"
	case KindFloat:
		return "float64"
	case KindBool:
		return "bool"
	case KindTime:
		return "time.Time"
	case KindDate:
		return "shareddomain.Date"
	case KindUUID:
		return "uuid.UUID"
	case KindMoney:
		return "shareddomain.Money"
	case KindEnum:
		return q + f.Type
	}
	return ""
}

// GoType is the domain type, a pointer when the field is optional.
func (f Field) GoType(q string) string { return f.ptr(f.BaseType(q)) }

// Equal compares two values of the base type.
func (f Field) Equal(a, b string) string {
	switch f.Kind {
	case KindTime, KindMoney:
		return a + ".Equal(" + b + ")"
	}
	return a + " == " + b
}

// IsEnum reports whether the field is a vocabulary.
func (f Field) IsEnum() bool { return f.Kind == KindEnum }

// IsMoney reports whether the field is an amount.
func (f Field) IsMoney() bool { return f.Kind == KindMoney }

// IsText reports whether the field holds text the domain requires to be non-blank.
func (f Field) IsText() bool { return f.Kind == KindString || f.Kind == KindText }

// RequiredErr names the error a blank required text field returns.
func (f Field) RequiredErr() string { return "Err" + f.Pascal + "Required" }

// InvalidErr names the error an unknown vocabulary value returns.
func (f Field) InvalidErr() string { return "ErrInvalid" + f.Type }

// Hint tells a caller what a text value must look like.
func (f Field) Hint() string {
	switch f.Kind {
	case KindUUID:
		return "a UUID"
	case KindDate:
		return "a date such as 2026-12-31"
	case KindEnum:
		var v []string
		for _, e := range f.Values {
			v = append(v, e.Value)
		}
		return "one of: " + strings.Join(v, ", ")
	}
	return ""
}

// MaxLen is the length limit checked at the edge and in the table.
func (f Field) MaxLen() int {
	if f.Kind == KindString {
		return 255
	}
	return 0
}

// RequestType is the create request's field type: a pointer, so absence is visible.
func (f Field) RequestType() string { return "*" + f.wireType() }

// PatchType is the patch request's field type, which tells absent, null and a value apart.
func (f Field) PatchType() string { return "httpx.Patch[" + f.wireType() + "]" }

// wireType is how the value travels in JSON.
func (f Field) wireType() string {
	switch f.Kind {
	case KindInt:
		return "int64"
	case KindFloat:
		return "float64"
	case KindBool:
		return "bool"
	case KindTime:
		return "time.Time"
	case KindMoney:
		return "httpx.Money"
	}
	return "string"
}

// ResponseType is the response's field type.
func (f Field) ResponseType() string { return f.ptr(f.wireType()) }

// parser is the function that turns wire text into the domain value, if any.
func (f Field) parser(q string) string {
	switch f.Kind {
	case KindUUID:
		return "uuid.Parse"
	case KindDate:
		return "shareddomain.ParseDate"
	case KindEnum:
		return q + "Parse" + f.Type
	}
	return ""
}

// CreateParse reads the create request field r.<Pascal> into cmd.<Pascal>.
func (f Field) CreateParse(q string) string {
	in := "r." + f.Pascal
	req := "true"
	if f.Optional {
		req = "false"
	}
	var expr string
	switch {
	case f.IsText():
		expr = fmt.Sprintf("httpx.Text(&v, %q, %s, %s, %d)", f.JSON, in, req, f.MaxLen())
	case f.Kind == KindMoney:
		expr = fmt.Sprintf("httpx.MoneyOf(&v, %q, %s, %s)", f.JSON, in, req)
	case f.parser(q) != "":
		expr = fmt.Sprintf("httpx.Parsed(&v, %q, %s, %s, %s, %q)", f.JSON, in, req, f.parser(q), f.Hint())
	default:
		expr = fmt.Sprintf("httpx.Present(&v, %q, %s, %s)", f.JSON, in, req)
	}
	if f.Optional {
		return fmt.Sprintf("cmd.%s = %s", f.Pascal, expr)
	}
	return fmt.Sprintf("if x := %s; x != nil {\ncmd.%s = *x\n}", expr, f.Pascal)
}

// PatchParse reads the patch request field r.<Pascal> into cmd.<Pascal> (and cmd.Clear<Pascal>).
func (f Field) PatchParse(q string) string {
	in := "r." + f.Pascal
	req := "true"
	clear := "_"
	if f.Optional {
		req = "false"
		clear = "cmd.Clear" + f.Pascal
	}
	var expr string
	switch {
	case f.IsText():
		expr = fmt.Sprintf("httpx.PatchText(&v, %q, %s, %s, %d)", f.JSON, in, req, f.MaxLen())
	case f.Kind == KindMoney:
		expr = fmt.Sprintf("httpx.PatchMoney(&v, %q, %s, %s)", f.JSON, in, req)
	case f.parser(q) != "":
		expr = fmt.Sprintf("httpx.PatchParsed(&v, %q, %s, %s, %s, %q)", f.JSON, in, req, f.parser(q), f.Hint())
	default:
		expr = fmt.Sprintf("httpx.PatchValue(&v, %q, %s, %s)", f.JSON, in, req)
	}
	return fmt.Sprintf("cmd.%s, %s = %s", f.Pascal, clear, expr)
}

// ToResponse converts the view's value (src) to the response type; q
// qualifies the vocabulary type, such as "payment.".
func (f Field) ToResponse(q, src string) string {
	conv := ""
	switch f.Kind {
	case KindDate:
		conv = "shareddomain.Date.String"
	case KindUUID:
		conv = "uuid.UUID.String"
	case KindMoney:
		conv = "httpx.MoneyFrom"
	case KindEnum:
		conv = q + f.Type + ".String"
	}
	if conv == "" {
		return src
	}
	if f.Optional {
		return "httpx.Map(" + src + ", " + conv + ")"
	}
	return conv + "(" + src + ")"
}

// Columns are the table columns of the field.
func (f Field) Columns() []string {
	if f.Kind == KindMoney {
		return []string{f.Snake + "_minor", f.Snake + "_currency"}
	}
	return []string{f.Snake}
}

// RecordFields are the GORM record's struct fields.
func (f Field) RecordFields() string {
	opt := func(t string) string {
		if f.Optional {
			return "*" + t
		}
		return t
	}
	switch f.Kind {
	case KindMoney:
		return fmt.Sprintf("%sMinor %s `gorm:\"column:%s_minor\"`\n%sCurrency %s `gorm:\"column:%s_currency\"`",
			f.Pascal, opt("int64"), f.Snake, f.Pascal, opt("string"), f.Snake)
	case KindDate, KindTime:
		return fmt.Sprintf("%s %s `gorm:\"column:%s\"`", f.Pascal, opt("time.Time"), f.Snake)
	case KindUUID:
		return fmt.Sprintf("%s %s `gorm:\"column:%s;type:uuid\"`", f.Pascal, opt("uuid.UUID"), f.Snake)
	case KindEnum:
		return fmt.Sprintf("%s %s `gorm:\"column:%s\"`", f.Pascal, opt("string"), f.Snake)
	}
	return fmt.Sprintf("%s %s `gorm:\"column:%s\"`", f.Pascal, opt(f.BaseType("")), f.Snake)
}

// ToRecord assigns the record's fields (rec) from a snapshot (s).
func (f Field) ToRecord(q string) string {
	src := "s." + f.Pascal
	switch f.Kind {
	case KindMoney:
		if f.Optional {
			return fmt.Sprintf("if %s != nil {\nminor, currency := %s.Minor(), string(%s.Currency())\nrec.%sMinor, rec.%sCurrency = &minor, &currency\n}", src, src, src, f.Pascal, f.Pascal)
		}
		return fmt.Sprintf("rec.%sMinor, rec.%sCurrency = %s.Minor(), string(%s.Currency())", f.Pascal, f.Pascal, src, src)
	case KindDate:
		if f.Optional {
			return fmt.Sprintf("rec.%s = mapPtr(%s, shareddomain.Date.Time)", f.Pascal, src)
		}
		return fmt.Sprintf("rec.%s = %s.Time()", f.Pascal, src)
	case KindEnum:
		if f.Optional {
			return fmt.Sprintf("rec.%s = mapPtr(%s, func(v %s%s) string { return string(v) })", f.Pascal, src, q, f.Type)
		}
		return fmt.Sprintf("rec.%s = string(%s)", f.Pascal, src)
	}
	return fmt.Sprintf("rec.%s = %s", f.Pascal, src)
}

// FromRecord assigns out.<Pascal> (a snapshot or a view) from the record (rec).
// Money can fail on a currency this service no longer handles, so it returns err.
func (f Field) FromRecord(q string) string {
	src := "rec." + f.Pascal
	switch f.Kind {
	case KindMoney:
		if f.Optional {
			return fmt.Sprintf("if rec.%sMinor != nil && rec.%sCurrency != nil {\nm, err := shareddomain.RestoreMoney(*rec.%sMinor, *rec.%sCurrency)\nif err != nil {\nreturn out, err\n}\nout.%s = &m\n}", f.Pascal, f.Pascal, f.Pascal, f.Pascal, f.Pascal)
		}
		return fmt.Sprintf("if out.%s, err = shareddomain.RestoreMoney(rec.%sMinor, rec.%sCurrency); err != nil {\nreturn out, err\n}", f.Pascal, f.Pascal, f.Pascal)
	case KindDate:
		if f.Optional {
			return fmt.Sprintf("out.%s = mapPtr(%s, shareddomain.DateOf)", f.Pascal, src)
		}
		return fmt.Sprintf("out.%s = shareddomain.DateOf(%s)", f.Pascal, src)
	case KindEnum:
		if f.Optional {
			return fmt.Sprintf("out.%s = mapPtr(%s, func(v string) %s%s { return %s%s(v) })", f.Pascal, src, q, f.Type, q, f.Type)
		}
		return fmt.Sprintf("out.%s = %s%s(%s)", f.Pascal, q, f.Type, src)
	}
	return fmt.Sprintf("out.%s = %s", f.Pascal, src)
}

// UpdateColumns are the column assignments of a save, read from the record (rec).
func (f Field) UpdateColumns() string {
	if f.Kind == KindMoney {
		return fmt.Sprintf("%q: rec.%sMinor,\n%q: rec.%sCurrency,", f.Snake+"_minor", f.Pascal, f.Snake+"_currency", f.Pascal)
	}
	return fmt.Sprintf("%q: rec.%s,", f.Snake, f.Pascal)
}

// SQLColumns are the column definitions of the migration.
func (f Field) SQLColumns(table string) []string {
	null := " NOT NULL"
	if f.Optional {
		null = ""
	}
	switch f.Kind {
	case KindMoney:
		cols := []string{
			fmt.Sprintf("%s_minor BIGINT%s", f.Snake, null),
			fmt.Sprintf("%s_currency CHAR(3)%s CHECK (%s_currency ~ '^[A-Z]{3}$')", f.Snake, null, f.Snake),
		}
		if f.Optional {
			cols = append(cols, fmt.Sprintf("CONSTRAINT %s_%s_complete CHECK ((%s_minor IS NULL) = (%s_currency IS NULL))", table, f.Snake, f.Snake, f.Snake))
		}
		return cols
	case KindString:
		return []string{fmt.Sprintf("%s TEXT%s CHECK (char_length(%s) <= 255)", f.Snake, null, f.Snake)}
	case KindText:
		return []string{fmt.Sprintf("%s TEXT%s", f.Snake, null)}
	case KindInt:
		return []string{fmt.Sprintf("%s BIGINT%s", f.Snake, null)}
	case KindFloat:
		return []string{fmt.Sprintf("%s DOUBLE PRECISION%s", f.Snake, null)}
	case KindBool:
		return []string{fmt.Sprintf("%s BOOLEAN%s", f.Snake, null)}
	case KindTime:
		return []string{fmt.Sprintf("%s TIMESTAMPTZ%s", f.Snake, null)}
	case KindDate:
		return []string{fmt.Sprintf("%s DATE%s", f.Snake, null)}
	case KindUUID:
		return []string{fmt.Sprintf("%s UUID%s", f.Snake, null)}
	case KindEnum:
		var v []string
		for _, e := range f.Values {
			v = append(v, "'"+e.Value+"'")
		}
		return []string{fmt.Sprintf("%s TEXT%s CONSTRAINT %s_%s_check CHECK (%s IN (%s))", f.Snake, null, table, f.Snake, f.Snake, strings.Join(v, ", "))}
	}
	return nil
}

// SQLIndexes index the field for how it is read: unique among live rows, or plain.
func (f Field) SQLIndexes(table string) []string {
	switch {
	case f.Unique:
		return []string{fmt.Sprintf("CREATE UNIQUE INDEX %s_%s_key ON %s (%s) WHERE archived_at IS NULL;", table, f.Snake, table, f.Snake)}
	case f.Index:
		return []string{fmt.Sprintf("CREATE INDEX %s_%s_idx ON %s (%s);", table, f.Snake, table, f.Snake)}
	}
	return nil
}
