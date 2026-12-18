// Package canon writes RFC 8785 canonical JSON (JCS), which §11.2 requires
// for kernel artifacts. Files on disk add one trailing LF; the bytes hashed
// for configHash do not (§4.6).
package canon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Marshal encodes v as JCS. Structs and maps are normalised through
// encoding/json first so field tags and omitempty apply, then keys are
// sorted by UTF-16 code unit.
func Marshal(v any) ([]byte, error) {
	std, err := marshalStd(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(std))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := writeValue(&buf, parsed); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MarshalFile is Marshal plus the single trailing LF of §11.2.
func MarshalFile(v any) ([]byte, error) {
	b, err := Marshal(v)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func marshalStd(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	// Encoder.Encode appends a newline. JCS has none.
	out := buf.Bytes()
	if len(out) > 0 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
	}
	return out, nil
}

func writeValue(buf *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if x {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case json.Number:
		// §11.2/RFC 8785: numbers serialize per ECMAScript
		// Number::toString, not verbatim.
		buf.WriteString(formatNumber(x))
	case string:
		writeString(buf, x)
	case []any:
		buf.WriteByte('[')
		for i, el := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeValue(buf, el); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return utf16Less(keys[i], keys[j]) })
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeString(buf, k)
			buf.WriteByte(':')
			if err := writeValue(buf, x[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		// encoding/json with UseNumber should not produce other types.
		raw, err := json.Marshal(x)
		if err != nil {
			return err
		}
		buf.Write(raw)
	}
	return nil
}

func writeString(buf *bytes.Buffer, s string) {
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			buf.WriteByte('\\')
			buf.WriteRune(r)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(buf, `\u%04x`, r)
			} else {
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
}

// formatNumber renders a JSON number per ECMAScript
// Number::toString (RFC 8785 §3.2.2).
func formatNumber(n json.Number) string {
	f, err := n.Float64()
	if err != nil || f == 0 {
		if err != nil {
			return string(n)
		}
		return "0"
	}
	neg := f < 0
	if neg {
		f = -f
	}
	// Shortest round-trip decimal digits via 'e' format:
	// "d.dddde<exp>" — digits without the point, point position
	// n = exp+1 (value = digits × 10^(n-k)).
	s := strconv.FormatFloat(f, 'e', -1, 64)
	mant, expStr, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expStr)
	digits := strings.Replace(mant, ".", "", 1)
	k := len(digits)
	nn := exp + 1
	var out string
	switch {
	case k <= nn && nn <= 21:
		out = digits + strings.Repeat("0", nn-k)
	case 0 < nn && nn <= 21:
		out = digits[:nn] + "." + digits[nn:]
	case -6 < nn && nn <= 0:
		out = "0." + strings.Repeat("0", -nn) + digits
	default:
		e := nn - 1
		sign := "+"
		if e < 0 {
			sign = "-"
			e = -e
		}
		if k == 1 {
			out = digits + "e" + sign + strconv.Itoa(e)
		} else {
			out = digits[:1] + "." + digits[1:] + "e" + sign + strconv.Itoa(e)
		}
	}
	if neg {
		return "-" + out
	}
	return out
}

// CanonicalBody strips a decoded JSON document to its §11.1
// canonical body: the top-level meta member, every detail member
// in kernel-defined objects, and the messages named there.
// props values, $expr objects, and tag values are user data and
// pass through untouched. The input is not mutated.
func CanonicalBody(v any) any {
	if m, ok := v.(map[string]any); ok {
		root := make(map[string]any, len(m))
		for k, val := range m {
			if k != "meta" {
				root[k] = val
			}
		}
		return stripValue(root, false)
	}
	return stripValue(v, false)
}

func stripValue(v any, underToolError bool) any {
	switch c := v.(type) {
	case map[string]any:
		if _, isExpr := c["$expr"]; isExpr {
			return c
		}
		class, _ := c["class"].(string)
		stripMessage := underToolError ||
			class == "brokenCode" || class == "kernelFault" || class == "diagnostic"
		out := make(map[string]any, len(c))
		for k, val := range c {
			switch {
			case k == "detail":
				continue
			case k == "message" && stripMessage:
				continue
			case k == "props" || k == "tags":
				out[k] = val
			case k == "toolError":
				out[k] = stripValue(val, true)
			default:
				out[k] = stripValue(val, false)
			}
		}
		return out
	case []any:
		out := make([]any, len(c))
		for i, el := range c {
			out[i] = stripValue(el, false)
		}
		return out
	default:
		return v
	}
}

// utf16Less compares by UTF-16 code units, the JCS string order (§11.2).
func utf16Less(a, b string) bool {
	ua := utf16.Encode([]rune(a))
	ub := utf16.Encode([]rune(b))
	n := len(ua)
	if len(ub) < n {
		n = len(ub)
	}
	for i := 0; i < n; i++ {
		if ua[i] != ub[i] {
			return ua[i] < ub[i]
		}
	}
	return len(ua) < len(ub)
}
