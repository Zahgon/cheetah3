// Ported from CPython 3.12 (Lib/string.py, Objects/stringlib/unicode_format.h) to Go, 2026-11-25.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0

package py

import (
	"strings"
)

const (
	asciiLowercase = "abcdefghijklmnopqrstuvwxyz"
	asciiUppercase = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digits         = "0123456789"
	punctuation    = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"
	whitespace     = " \t\n\r\x0b\x0c"
)

func init() {
	register("string", func(b *builder) {
		b.set("ascii_lowercase", String(asciiLowercase))
		b.set("ascii_uppercase", String(asciiUppercase))
		b.set("ascii_letters", String(asciiLowercase+asciiUppercase))
		b.set("digits", String(digits))
		b.set("hexdigits", String(digits+"abcdef"+"ABCDEF"))
		b.set("octdigits", String("01234567"))
		b.set("punctuation", String(punctuation))
		b.set("whitespace", String(whitespace))
		b.set("printable", String(digits+asciiLowercase+asciiUppercase+punctuation+whitespace))
		b.pyfn("capwords", params([]string{"s", "sep"}, None()), capwords)
		b.class("Template", []Value{Builtin("object")}, templateMethods())
		b.class("Formatter", []Value{Builtin("object")}, formatterMethods(b))
	})
	register("_string", func(b *builder) {
		b.fn("formatter_parser", formatterParser)
		b.fn("formatter_field_name_split", formatterFieldNameSplit)
	})
}

// capwords is string.capwords(s, sep=None): the words of s.split(sep)
// capitalized and joined by sep (a space by default).
func capwords(args []Value, kwargs []Keyword) (Value, error) {
	buf, err := ParseArgs("capwords", []string{"s", "sep"}, 1, 2, args, kwargs)
	if err != nil {
		return nil, err
	}
	sep := buf[1]
	if sep == nil {
		sep = None()
	}
	words, err := CallMethod(buf[0], "split", sep)
	if err != nil {
		return nil, err
	}
	items, _ := SeqItems(words)
	out := make([]Value, len(items))
	for i, w := range items {
		if out[i], err = CallMethod(w, "capitalize"); err != nil {
			return nil, err
		}
	}
	joiner := Value(String(" "))
	if !IsNone(sep) {
		joiner = sep
	}
	return CallMethod(joiner, "join", List(out...))
}

// templateIdentStart and templateIdentPart are Template's idpattern,
// (?a:[_a-z][_a-z0-9]*) matched ignoring case.
func templateIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func templateIdentPart(c byte) bool { return templateIdentStart(c) || c >= '0' && c <= '9' }

// templateSubstitute is Template.substitute (safe=false) or
// safe_substitute: the template's placeholders replaced through lookup.
func templateSubstitute(tmpl string, lookup func(name string) (Value, error), safe bool) (string, error) {
	var out strings.Builder
	for i := 0; i < len(tmpl); {
		c := tmpl[i]
		if c != '$' {
			out.WriteByte(c)
			i++
			continue
		}
		start := i
		i++
		var name string
		switch {
		case i < len(tmpl) && tmpl[i] == '$':
			out.WriteByte('$')
			i++
			continue
		case i < len(tmpl) && templateIdentStart(tmpl[i]):
			j := i
			for j < len(tmpl) && templateIdentPart(tmpl[j]) {
				j++
			}
			name, i = tmpl[i:j], j
		case i+1 < len(tmpl) && tmpl[i] == '{' && templateIdentStart(tmpl[i+1]):
			j := i + 1
			for j < len(tmpl) && templateIdentPart(tmpl[j]) {
				j++
			}
			if j < len(tmpl) && tmpl[j] == '}' {
				name, i = tmpl[i+1:j], j+1
			}
		}
		if name == "" {
			if safe {
				out.WriteByte('$')
				continue
			}
			lines := strings.SplitAfter(tmpl[:start+1], "\n")
			lineno := len(lines)
			colno := len([]rune(lines[len(lines)-1]))
			return "", raise("ValueError", "Invalid placeholder in string: line %d, col %d", lineno, colno)
		}
		v, err := lookup(name)
		if err != nil {
			if safe && ErrorIs(err, "KeyError") {
				out.WriteString(tmpl[start:i])
				continue
			}
			return "", err
		}
		s, err := Str(v)
		if err != nil {
			return "", err
		}
		out.WriteString(s)
	}
	return out.String(), nil
}

func templateMethods() *methods {
	ms := &methods{}
	ms.add("delimiter", String("$"))
	ms.add("idpattern", String("(?a:[_a-z][_a-z0-9]*)"))
	ms.add("braceidpattern", None())
	ms.method("__init__", func(args []Value, kwargs []Keyword) (Value, error) {
		switch {
		case len(args) == 2 && len(kwargs) == 0:
			return nil, SetAttr(args[0], "template", args[1])
		case len(args) == 1 && len(kwargs) == 1 && kwargs[0].Name == "template":
			return nil, SetAttr(args[0], "template", kwargs[0].Value)
		}
		return nil, raise("TypeError", "Template.__init__() missing 1 required positional argument: 'template'")
	})
	subst := func(name string, safe bool) {
		ms.method(name, func(args []Value, kwargs []Keyword) (Value, error) {
			if len(args) > 2 {
				return nil, raise("TypeError", "Template.%s() takes from 1 to 2 positional arguments but %d were given", name, len(args))
			}
			tv, err := GetAttr(args[0], "template")
			if err != nil {
				return nil, err
			}
			tmpl, ok := AsString(tv)
			if !ok {
				return nil, raise("TypeError", "expected string or bytes-like object, got '%s'", TypeName(tv))
			}
			kws := make([]string, len(kwargs))
			kwVals := make([]Value, len(kwargs))
			for i, k := range kwargs {
				kws[i], kwVals[i] = k.Name, k.Value
			}
			kwDict := StrDict(kws, kwVals)
			lookup := func(n string) (Value, error) {
				if len(args) == 2 {
					// ChainMap(kws, mapping)[n]: a KeyError from kws goes on
					// to mapping.
					if len(kwargs) > 0 {
						v, err := GetItem(kwDict, String(n))
						if err == nil || !ErrorIs(err, "KeyError") {
							return v, err
						}
					}
					return GetItem(args[1], String(n))
				}
				return GetItem(kwDict, String(n))
			}
			s, err := templateSubstitute(tmpl, lookup, safe)
			if err != nil {
				return nil, err
			}
			return String(s), nil
		})
	}
	subst("substitute", false)
	subst("safe_substitute", true)
	return ms
}

// formatterParser is _string.formatter_parser(str): an iterator over the
// (literal_text, field_name, format_spec, conversion) parts of a format
// string; the last three are None after literal text with no field, and
// conversion is None for a field without one.
func formatterParser(args []Value, kwargs []Keyword) (Value, error) {
	if err := ArgsOne("formatter_parser", args, kwargs); err != nil {
		return nil, err
	}
	str, ok := unsub(args[0]).(strV)
	if !ok {
		return nil, raise("TypeError", "expected str, got %s", TypeName(args[0]))
	}
	s, p := strRunes(string(str)), 0
	return &iterObj{typ: "formatteriterator", it: funcIter(func() (Value, bool, error) {
		if p >= len(s) {
			return nil, false, nil
		}
		lit, f, err := fmtMarkupNext(s, &p)
		if err != nil {
			return nil, false, err
		}
		if f == nil {
			return newTuple([]Value{strV(lit), none, none, none}), true, nil
		}
		var conv Value = none
		if f.conv != 0 {
			conv = strV(string(f.conv))
		}
		return newTuple([]Value{strV(lit), strV(runesStr(f.name)), strV(runesStr(f.spec)), conv}), true, nil
	})}, nil
}

// formatterFieldNameSplit is _string.formatter_field_name_split(str): the
// first part of a field name (an int when it is all decimal digits) and an
// iterator over the (is_attr, key) pairs of its .attr and [key] parts.
func formatterFieldNameSplit(args []Value, kwargs []Keyword) (Value, error) {
	if err := ArgsOne("formatter_field_name_split", args, kwargs); err != nil {
		return nil, err
	}
	str, ok := unsub(args[0]).(strV)
	if !ok {
		return nil, raise("TypeError", "expected str, got %s", TypeName(args[0]))
	}
	first, rest := fmtFieldNameSplit(strRunes(string(str)))
	idx, err := fmtFieldIndex(first)
	if err != nil {
		return nil, err
	}
	var head Value = strV(runesStr(first))
	if idx != -1 {
		head = mkInt(int64(idx))
	}
	j := 0
	it := &iterObj{typ: "fieldnameiterator", it: funcIter(func() (Value, bool, error) {
		if j >= len(rest) {
			return nil, false, nil
		}
		isAttr, name, idx, err := fmtFieldNameNext(rest, &j)
		if err != nil {
			return nil, false, err
		}
		var key Value = strV(runesStr(name))
		if idx != -1 {
			key = mkInt(int64(idx))
		}
		return newTuple([]Value{pyBool(isAttr), key}), true, nil
	})}
	return newTuple([]Value{head, it}), nil
}

// formatterMethods are string.Formatter's methods, Python functions as in
// string.py: each step of format() goes through a method of self (parse,
// get_field, get_value, convert_field, format_field, check_unused_args),
// so a subclass can replace any of them.
func formatterMethods(b *builder) *methods {
	ms := &methods{}
	def := func(name string, sig FuncSpec, f fn) {
		sig.Qualname = "Formatter." + name
		ms.add(name, b.pyfnValue(name, sig, f))
	}
	def("format", FuncSpec{PosOnly: []string{"self", "format_string"}, VarArgs: "args", VarKw: "kwargs"},
		func(args []Value, kwargs []Keyword) (Value, error) {
			names := make([]string, len(kwargs))
			vals := make([]Value, len(kwargs))
			for i, k := range kwargs {
				names[i], vals[i] = k.Name, k.Value
			}
			return CallMethod(args[0], "vformat", args[1], Tuple(args[2:]...), StrDict(names, vals))
		})
	def("vformat", params([]string{"self", "format_string", "args", "kwargs"}),
		func(args []Value, _ []Keyword) (Value, error) {
			self, formatString, fargs, fkwargs := args[0], args[1], args[2], args[3]
			usedArgs, err := Call(Builtin("set"), nil, nil)
			if err != nil {
				return nil, err
			}
			r, err := CallMethod(self, "_vformat", formatString, fargs, fkwargs, usedArgs, Int(2))
			if err != nil {
				return nil, err
			}
			parts, err := Unpack(r, 2)
			if err != nil {
				return nil, err
			}
			if _, err := CallMethod(self, "check_unused_args", usedArgs, fargs, fkwargs); err != nil {
				return nil, err
			}
			return parts[0], nil
		})
	def("_vformat", params([]string{"self", "format_string", "args", "kwargs", "used_args", "recursion_depth",
		"auto_arg_index"}, Int(0)), formatterVformat)
	def("get_value", params([]string{"self", "key", "args", "kwargs"}),
		func(args []Value, _ []Keyword) (Value, error) {
			isInt, err := IsInstance(args[1], Builtin("int"))
			if err != nil {
				return nil, err
			}
			if isInt {
				return GetItem(args[2], args[1])
			}
			return GetItem(args[3], args[1])
		})
	def("check_unused_args", params([]string{"self", "used_args", "args", "kwargs"}),
		// string.py's check_unused_args is `pass`: a hook for subclasses.
		func([]Value, []Keyword) (Value, error) { return None(), nil })
	def("format_field", params([]string{"self", "value", "format_spec"}),
		func(args []Value, _ []Keyword) (Value, error) {
			return Call(Builtin("format"), args[1:3], nil)
		})
	def("convert_field", params([]string{"self", "value", "conversion"}),
		func(args []Value, _ []Keyword) (Value, error) {
			value, conversion := args[1], args[2]
			if IsNone(conversion) {
				return value, nil
			}
			for _, c := range []struct{ code, builtin string }{{"s", "str"}, {"r", "repr"}, {"a", "ascii"}} {
				eq, err := Compare("==", conversion, String(c.code))
				if err != nil {
					return nil, err
				}
				if eq {
					return Call(Builtin(c.builtin), []Value{value}, nil)
				}
			}
			text, err := Str(conversion)
			if err != nil {
				return nil, err
			}
			return nil, raise("ValueError", "Unknown conversion specifier %s", text)
		})
	def("parse", params([]string{"self", "format_string"}), func(args []Value, _ []Keyword) (Value, error) {
		return formatterParser(args[1:2], nil)
	})
	def("get_field", params([]string{"self", "field_name", "args", "kwargs"}),
		func(args []Value, _ []Keyword) (Value, error) {
			split, err := formatterFieldNameSplit(args[1:2], nil)
			if err != nil {
				return nil, err
			}
			parts, err := Unpack(split, 2)
			if err != nil {
				return nil, err
			}
			first, rest := parts[0], parts[1]
			obj, err := CallMethod(args[0], "get_value", first, args[2], args[3])
			if err != nil {
				return nil, err
			}
			err = ForEach(rest, func(item Value) error {
				pair, err := Unpack(item, 2)
				if err != nil {
					return err
				}
				isAttr, err := Truth(pair[0])
				if err != nil {
					return err
				}
				if isAttr {
					name, ok := AsString(pair[1])
					if !ok {
						return raise("TypeError", "attribute name must be string, not '%s'", TypeName(pair[1]))
					}
					obj, err = GetAttr(obj, name)
				} else {
					obj, err = GetItem(obj, pair[1])
				}
				return err
			})
			if err != nil {
				return nil, err
			}
			return Tuple(obj, first), nil
		})
	return ms
}

// manualNumbering is the ValueError of mixing automatic ({}) and manual
// ({0}) field numbering in one format string.
func manualNumbering() error {
	return raise("ValueError", "cannot switch from manual field specification to automatic field numbering")
}

// formatterVformat is Formatter._vformat(format_string, args, kwargs,
// used_args, recursion_depth, auto_arg_index=0): the formatted text and the
// next automatic field number, False once fields are numbered by hand.
func formatterVformat(args []Value, _ []Keyword) (Value, error) {
	self, formatString, fargs, fkwargs, usedArgs, depth := args[0], args[1], args[2], args[3], args[4], args[5]
	var autoIndex Value = Int(0)
	if len(args) > 6 {
		autoIndex = args[6]
	}
	tooDeep, err := Compare("<", depth, Int(0))
	if err != nil {
		return nil, err
	}
	if tooDeep {
		return nil, raise("ValueError", "Max string recursion exceeded")
	}
	parsed, err := CallMethod(self, "parse", formatString)
	if err != nil {
		return nil, err
	}
	var result []Value
	err = ForEach(parsed, func(item Value) error {
		parts, err := Unpack(item, 4)
		if err != nil {
			return err
		}
		literal, fieldName, formatSpec, conversion := parts[0], parts[1], parts[2], parts[3]
		if keep, err := Truth(literal); err != nil {
			return err
		} else if keep {
			result = append(result, literal)
		}
		if IsNone(fieldName) {
			return nil
		}
		empty, err := Compare("==", fieldName, String(""))
		if err != nil {
			return err
		}
		if empty {
			if Is(autoIndex, Bool(false)) {
				return manualNumbering()
			}
			text, err := Str(autoIndex)
			if err != nil {
				return err
			}
			fieldName = String(text)
			if autoIndex, err = BinaryOp("Add", autoIndex, Int(1)); err != nil {
				return err
			}
		} else {
			digits, err := CallMethod(fieldName, "isdigit")
			if err != nil {
				return err
			}
			if manual, err := Truth(digits); err != nil {
				return err
			} else if manual {
				numbered, err := Truth(autoIndex)
				if err != nil {
					return err
				}
				if numbered {
					return manualNumbering()
				}
				autoIndex = Bool(false)
			}
		}
		field, err := CallMethod(self, "get_field", fieldName, fargs, fkwargs)
		if err != nil {
			return err
		}
		got, err := Unpack(field, 2)
		if err != nil {
			return err
		}
		obj := got[0]
		if _, err := CallMethod(usedArgs, "add", got[1]); err != nil {
			return err
		}
		if obj, err = CallMethod(self, "convert_field", obj, conversion); err != nil {
			return err
		}
		nextDepth, err := BinaryOp("Sub", depth, Int(1))
		if err != nil {
			return err
		}
		vformat, err := GetAttr(self, "_vformat")
		if err != nil {
			return err
		}
		inner, err := Call(vformat, []Value{formatSpec, fargs, fkwargs, usedArgs, nextDepth},
			[]Keyword{{Name: "auto_arg_index", Value: autoIndex}})
		if err != nil {
			return err
		}
		spec, err := Unpack(inner, 2)
		if err != nil {
			return err
		}
		autoIndex = spec[1]
		formatted, err := CallMethod(self, "format_field", obj, spec[0])
		if err != nil {
			return err
		}
		result = append(result, formatted)
		return nil
	})
	if err != nil {
		return nil, err
	}
	text, err := CallMethod(String(""), "join", List(result...))
	if err != nil {
		return nil, err
	}
	return Tuple(text, autoIndex), nil
}
