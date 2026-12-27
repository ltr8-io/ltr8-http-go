package httpfield_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	httpfield "ltr8.io/http"
)

// This file asks the cases of Accept: media-range, accept, accept-text and accept-weight, through
// every read the port has for each.

// acceptOptionsOf reads a case's options of a length.
func acceptOptionsOf(c suiteCase) (o httpfield.AcceptOptions, negative bool, err error) {
	for name, field := range map[string]**int64{"min_length": &o.MinLength, "max_length": &o.MaxLength} {
		raw, ok := c.options[name]
		if !ok {
			continue
		}
		var n int64
		if err := json.Unmarshal(raw, &n); err != nil {
			return o, false, err
		}
		negative = negative || n < 0
		*field = new(n)
	}
	return o, negative, nil
}

// wantRange is the value of a media range as a case states it.
type wantRange struct {
	Type       string                     `json:"type"`
	Subtype    string                     `json:"subtype"`
	Parameters map[string]json.RawMessage `json:"parameters"`
	Weight     int                        `json:"weight"`
}

func judgeRange(got httpfield.MediaRange, want wantRange) error {
	if got.Type() != want.Type || got.Subtype() != want.Subtype || got.Weight() != want.Weight {
		return fmt.Errorf("%s/%s of weight %d, want %s/%s of %d", got.Type(), got.Subtype(), got.Weight(),
			want.Type, want.Subtype, want.Weight)
	}
	params := map[string]string{}
	for name, raw := range want.Parameters {
		points, err := readText(raw)
		if err != nil {
			return err
		}
		params[name] = string(points)
	}
	have := map[string]string{}
	var names []string
	for name, value := range got.Parameters() {
		have[name] = value
		names = append(names, name)
		if v, ok := got.Parameter(name); !ok || v != value {
			return fmt.Errorf("Parameter(%q) answers %q, %v", name, v, ok)
		}
	}
	if !slices.IsSorted(names) || !maps.Equal(have, params) {
		return fmt.Errorf("parameters %q, want %q", have, params)
	}
	if _, ok := got.Parameter("q"); ok {
		return errors.New("the weight is among the parameters")
	}
	return nil
}

// acceptRead is one read of a format of Accept: a field, a range, or the text as given.
type acceptRead struct {
	by     string
	from   int
	quiet  bool
	accept *httpfield.Accept
	rng    *httpfield.MediaRange
	text   *string
	err    error
}

func acceptReadsOf(f *httpfield.AcceptFormat, name, format, text string) []acceptRead {
	before, after := padsOf(format)
	padded := before + text + after
	from, to := len(before), len(before)+len(text)
	octets := []byte(padded)
	quiet := func(ok bool) error {
		if !ok {
			return errQuiet
		}
		return nil
	}
	if format == "media-range" {
		r1, e1 := f.ParseMediaRange(text)
		r2, e2 := f.ParseMediaRangeRange(padded, from, to)
		r3, e3 := f.ParseMediaRangeBytes(octets, from, to)
		t1, o1 := f.TryParseMediaRange(text)
		t2, o2 := f.TryParseMediaRangeRange(padded, from, to)
		t3, o3 := f.TryParseMediaRangeBytes(octets, from, to)
		return []acceptRead{{by: name + ".ParseMediaRange", rng: &r1, err: e1},
			{by: name + ".ParseMediaRangeRange", from: from, rng: &r2, err: e2},
			{by: name + ".ParseMediaRangeBytes", from: from, rng: &r3, err: e3},
			{by: name + ".TryParseMediaRange", quiet: true, rng: &t1, err: quiet(o1)},
			{by: name + ".TryParseMediaRangeRange", quiet: true, rng: &t2, err: quiet(o2)},
			{by: name + ".TryParseMediaRangeBytes", quiet: true, rng: &t3, err: quiet(o3)},
			{by: name + ".ValidMediaRange", quiet: true, err: quiet(f.ValidMediaRange(text))},
			{by: name + ".ValidMediaRangeRange", quiet: true, err: quiet(f.ValidMediaRangeRange(padded, from, to))},
			{by: name + ".ValidMediaRangeBytes", quiet: true, err: quiet(f.ValidMediaRangeBytes(octets, from, to))}}
	}
	a1, e1 := f.Parse(text)
	a2, e2 := f.ParseRange(padded, from, to)
	a3, e3 := f.ParseBytes(octets, from, to)
	t1, o1 := f.TryParse(text)
	t2, o2 := f.TryParseRange(padded, from, to)
	t3, o3 := f.TryParseBytes(octets, from, to)
	s1, f1 := f.ParseString(text)
	s2, f2 := f.ParseStringRange(padded, from, to)
	s3, f3 := f.ParseStringBytes(octets, from, to)
	q1, p1 := f.TryParseString(text)
	q2, p2 := f.TryParseStringRange(padded, from, to)
	q3, p3 := f.TryParseStringBytes(octets, from, to)
	w, we := f.AppendString([]byte(before), text)
	written := string(w[len(before):])
	if we != nil && string(w) != before {
		written = "a refused write wrote"
	}
	return []acceptRead{{by: name + ".Parse", accept: &a1, err: e1},
		{by: name + ".ParseRange", from: from, accept: &a2, err: e2},
		{by: name + ".ParseBytes", from: from, accept: &a3, err: e3},
		{by: name + ".TryParse", quiet: true, accept: &t1, err: quiet(o1)},
		{by: name + ".TryParseRange", quiet: true, accept: &t2, err: quiet(o2)},
		{by: name + ".TryParseBytes", quiet: true, accept: &t3, err: quiet(o3)},
		{by: name + ".ParseString", text: &s1, err: f1},
		{by: name + ".ParseStringRange", from: from, text: &s2, err: f2},
		{by: name + ".ParseStringBytes", from: from, text: &s3, err: f3},
		{by: name + ".TryParseString", quiet: true, text: &q1, err: quiet(p1)},
		{by: name + ".TryParseStringRange", quiet: true, text: &q2, err: quiet(p2)},
		{by: name + ".TryParseStringBytes", quiet: true, text: &q3, err: quiet(p3)},
		{by: name + ".AppendString", text: &written, err: we},
		{by: name + ".Valid", quiet: true, err: quiet(f.Valid(text))},
		{by: name + ".ValidRange", quiet: true, err: quiet(f.ValidRange(padded, from, to))},
		{by: name + ".ValidBytes", quiet: true, err: quiet(f.ValidBytes(octets, from, to))},
		{by: name + ".WritableString", quiet: true, err: quiet(f.WritableString(text))}}
}

func askAccept(c suiteCase) (unholdable, negative bool, err error) {
	options, negative, err := acceptOptionsOf(c)
	if err != nil {
		return false, false, err
	}
	switch c.format {
	case "accept-text":
		var want string
		if err := json.Unmarshal(c.accepted, &want); err != nil {
			return false, negative, err
		}
		a, err := httpfield.StandardAccept.Parse(c.text)
		if err != nil || a.String() != want {
			return false, negative, fmt.Errorf("reads %q, %v, want %q", a, err, want)
		}
		out, err := httpfield.StandardAccept.Append([]byte("x"), a)
		if err != nil || string(out) != "x"+want {
			return false, negative, fmt.Errorf("writes %q, %v", out, err)
		}
		return false, negative, nil
	case "accept-weight":
		var value struct {
			Accept    json.RawMessage `json:"accept"`
			MediaType json.RawMessage `json:"media_type"`
		}
		if err := json.Unmarshal(c.value, &value); err != nil {
			return false, negative, err
		}
		field, err1 := readText(value.Accept)
		media, err2 := readText(value.MediaType)
		if err := errors.Join(err1, err2); err != nil {
			return false, negative, err
		}
		a, err1 := httpfield.StandardAccept.Parse(string(field))
		m, err2 := httpfield.StandardMediaType.Parse(string(media))
		if err := errors.Join(err1, err2); err != nil {
			return false, negative, err
		}
		if got := strconv.Itoa(a.Weight(m)); got != *c.written {
			return false, negative, fmt.Errorf("the weight is %s, want %s", got, *c.written)
		}
		return false, negative, nil
	}
	if c.refusesOption {
		format, err := httpfield.NewAcceptFormat(options)
		if err == nil || format != nil {
			return false, negative, errors.New("the options make a format, and the case refuses them")
		}
		var refusal httpfield.AcceptParserError
		if errors.As(err, &refusal) {
			return false, negative, fmt.Errorf("the refusal of options is the refusal of a text: %w", err)
		}
		return false, negative, nil
	}
	format, err := httpfield.NewAcceptFormat(options)
	if err != nil {
		return false, negative, fmt.Errorf("the options are refused: %w", err)
	}
	var reads []acceptRead
	if len(c.options) == 0 {
		reads = append(reads, acceptReadsOf(httpfield.StandardAccept, "StandardAccept", c.format, c.text)...)
	}
	reads = append(reads, acceptReadsOf(format, "the format", c.format, c.text)...)
	for _, r := range reads {
		if err := judgeAcceptRead(c, format, r); err != nil {
			return false, negative, fmt.Errorf("%s: %w", r.by, err)
		}
	}
	return false, negative, nil
}

func judgeAcceptRead(c suiteCase, format *httpfield.AcceptFormat, r acceptRead) error {
	if r.quiet {
		if (r.err == nil) != (c.accepted != nil) {
			return fmt.Errorf("answers %v", r.err == nil)
		}
		if r.err == nil {
			return judgeAcceptValue(c, format, r)
		}
		return nil
	}
	switch {
	case c.reason != "":
		refusal, ok := r.err.(*httpfield.AcceptSyntaxError)
		if !ok {
			return fmt.Errorf("got %T %v, want an *AcceptSyntaxError for %s", r.err, r.err, c.reason)
		}
		want := c.index
		if r.from > 0 {
			want += r.from
		}
		if string(refusal.Reason) != c.reason || refusal.Index != want {
			return fmt.Errorf("refused for %s at %d, want %s at %d", refusal.Reason, refusal.Index, c.reason, want)
		}
	case c.constraint != "":
		refusal, ok := r.err.(*httpfield.AcceptConstraintError)
		if !ok {
			return fmt.Errorf("got %T %v, want an *AcceptConstraintError for %s", r.err, r.err, c.constraint)
		}
		bound := format.MaxLength()
		if c.constraint == "min_length" {
			bound = format.MinLength()
		}
		if string(refusal.Constraint) != camel(c.constraint) || refusal.Bound != bound {
			return fmt.Errorf("refused by %s of %d, want %s of %d", refusal.Constraint, refusal.Bound,
				camel(c.constraint), bound)
		}
	default:
		if r.err != nil {
			return fmt.Errorf("refused: %w", r.err)
		}
		return judgeAcceptValue(c, format, r)
	}
	return nil
}

// judgeAcceptValue holds what a read answered to the case's accepted, and writes it.
func judgeAcceptValue(c suiteCase, format *httpfield.AcceptFormat, r acceptRead) error {
	greatest, err := httpfield.NewAcceptFormat(httpfield.AcceptOptions{MaxLength: new(int64(8192))})
	if err != nil {
		return err
	}
	switch {
	case r.text != nil:
		if *r.text != c.text {
			return fmt.Errorf("answers the text %q", *r.text)
		}
	case r.rng != nil:
		var want wantRange
		if err := json.Unmarshal(c.accepted, &want); err != nil {
			return err
		}
		if err := judgeRange(*r.rng, want); err != nil {
			return err
		}
		out, err := greatest.AppendMediaRange(nil, *r.rng)
		if err != nil || string(out) != r.rng.String() {
			return fmt.Errorf("writes %q, %v", out, err)
		}
		back, err := greatest.ParseMediaRange(string(out))
		if err != nil || !back.Equal(*r.rng) {
			return fmt.Errorf("the text written reads back as %q, %v", back, err)
		}
		n := int64(len(out))
		if format.WritableMediaRange(*r.rng) != (n >= format.MinLength() && n <= format.MaxLength()) {
			return errors.New("the format of the case writes the range otherwise than its length says")
		}
	case r.accept != nil:
		var want []wantRange
		if err := json.Unmarshal(c.accepted, &want); err != nil {
			return err
		}
		got := slices.Collect(r.accept.Ranges())
		if len(got) != len(want) {
			return fmt.Errorf("%d ranges, want %d", len(got), len(want))
		}
		for i := range got {
			if err := judgeRange(got[i], want[i]); err != nil {
				return fmt.Errorf("range %d: %w", i, err)
			}
		}
		out, err := greatest.Append(nil, *r.accept)
		if err != nil || string(out) != r.accept.String() {
			return fmt.Errorf("writes %q, %v", out, err)
		}
		back, err := greatest.Parse(string(out))
		if err != nil || !back.Equal(*r.accept) {
			return fmt.Errorf("the text written reads back as %q, %v", back, err)
		}
		n := int64(len(out))
		if format.Writable(*r.accept) != (n >= format.MinLength() && n <= format.MaxLength()) {
			return errors.New("the format of the case writes the field otherwise than its length says")
		}
	}
	return nil
}
