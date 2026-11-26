// Ported from CPython 3.12 to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// The part of Lib/configparser.py that Cheetah's #compiler-settings
// directive uses: ConfigParser(): read_file on an in-memory text, sections(),
// options() and get() with BasicInterpolation, and its exceptions.

package cheetah

import (
	"fmt"
	"strings"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyre"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyuni"
)

const (
	configSource          = "<???>" // read_file of an io.StringIO, which has no name
	configDefaultSection  = "DEFAULT"
	maxInterpolationDepth = 10
)

var (
	configSectRE  = pyre.MustCompile(`\[(?P<header>.+)\]`, 0)
	configOptRE   = pyre.MustCompile(`(?P<option>(?:(?!=|:)\S)*(?:(?:(?!=|:)\s)+(?:(?!=|:)\S)+)*)\s*(?P<vi>=|:)\s*(?P<value>.*)$`, 0)
	configNonSpRE = pyre.MustCompile(`\S`, 0)
	configKeyRE   = pyre.MustCompile(`%\(([^)]+)\)s`, 0)
)

// configSection is a section's options in their order; a value is the list of
// its lines until the file is read, then the joined text.
type configSection struct {
	name   string
	names  []string
	values map[string][]string
	joined map[string]string
}

func newConfigSection(name string) *configSection {
	return &configSection{name: name, values: map[string][]string{}, joined: map[string]string{}}
}

func (s *configSection) set(name string, value []string) {
	if _, ok := s.values[name]; !ok {
		s.names = append(s.names, name)
	}
	s.values[name] = value
}

type configParser struct {
	defaults *configSection
	sections []*configSection
}

func (cp *configParser) section(name string) *configSection {
	for _, s := range cp.sections {
		if s.name == name {
			return s
		}
	}
	return nil
}

// readConfig is ConfigParser().read_file(io.StringIO(text)) with Cheetah's
// case-sensitive optionxform.
func readConfig(text string) *configParser {
	cp := &configParser{defaults: newConfigSection(configDefaultSection)}
	added := map[string]bool{}
	var cursect *configSection
	sectname, optname := "", ""
	indentLevel := 0
	var parsingErr *configParsingError
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		lineno := i + 1
		commentStart := -1
		stripped := pyuni.Strip(line)
		if strings.HasPrefix(stripped, "#") || strings.HasPrefix(stripped, ";") {
			commentStart = 0
		}
		value := stripped
		if commentStart == 0 {
			value = ""
		}
		if value == "" {
			if commentStart < 0 && cursect != nil && optname != "" && cursect.values[optname] != nil {
				cursect.values[optname] = append(cursect.values[optname], "")
			}
			continue
		}
		curIndent := 0
		if m := configNonSpRE.Search([]rune(line), 0); m != nil {
			curIndent = m.Start(0)
		}
		if cursect != nil && optname != "" && curIndent > indentLevel {
			cursect.values[optname] = append(cursect.values[optname], value)
			continue
		}
		indentLevel = curIndent
		rv := []rune(value)
		if mo := configSectRE.Match(rv, 0); mo != nil {
			sectname, _ = mo.GroupByName("header")
			if s := cp.section(sectname); s != nil {
				if added[sectname] {
					raise(configError("DuplicateSectionError", fmt.Sprintf(
						"While reading from %s [line %2d]: section %s already exists",
						pyuni.ReprString(configSource), lineno, pyuni.ReprString(sectname))))
				}
				cursect = s
				added[sectname] = true
			} else if sectname == configDefaultSection {
				cursect = cp.defaults
			} else {
				cursect = newConfigSection(sectname)
				cp.sections = append(cp.sections, cursect)
				added[sectname] = true
			}
			optname = ""
			continue
		}
		mo := configOptRE.Match(rv, 0)
		if mo == nil {
			parsingErr = parsingErr.add(lineno, line)
			continue
		}
		opt, _ := mo.GroupByName("option")
		optval, _ := mo.GroupByName("value")
		if opt == "" {
			parsingErr = parsingErr.add(lineno, line)
		}
		optname = pyuni.RStrip(opt)
		key := sectname + "\x00" + optname
		if added[key] {
			raise(configError("DuplicateOptionError", fmt.Sprintf(
				"While reading from %s [line %2d]: option %s in section %s already exists",
				pyuni.ReprString(configSource), lineno, pyuni.ReprString(optname), pyuni.ReprString(sectname))))
		}
		added[key] = true
		cursect.set(optname, []string{pyuni.Strip(optval)})
	}
	for _, s := range append([]*configSection{cp.defaults}, cp.sections...) {
		for _, name := range s.names {
			s.joined[name] = pyuni.RStrip(strings.Join(s.values[name], "\n"))
		}
	}
	if parsingErr != nil {
		raise(configError("ParsingError", parsingErr.message))
	}
	return cp
}

// configParsingError collects the lines ParsingError reports.
type configParsingError struct{ message string }

func (e *configParsingError) add(lineno int, line string) *configParsingError {
	if e == nil {
		e = &configParsingError{message: "Source contains parsing errors: " + pyuni.ReprString(configSource)}
	}
	e.message += fmt.Sprintf("\n\t[line %2d]: %s", lineno, pyuni.ReprString(line))
	return e
}

// options is ConfigParser.options(section): its options, then the defaults
// it does not override.
func (cp *configParser) options(s *configSection) []string {
	names := append([]string(nil), s.names...)
	for _, n := range cp.defaults.names {
		if _, ok := s.joined[n]; !ok {
			names = append(names, n)
		}
	}
	return names
}

// lookup finds an option in the section, then in the defaults.
func (cp *configParser) lookup(s *configSection, name string) (string, bool) {
	if v, ok := s.joined[name]; ok {
		return v, true
	}
	v, ok := cp.defaults.joined[name]
	return v, ok
}

// get is ConfigParser.get(section, option) with BasicInterpolation.
func (cp *configParser) get(s *configSection, option string) string {
	value, _ := cp.lookup(s, option)
	var b strings.Builder
	cp.interpolate(s, option, &b, value, 1)
	return b.String()
}

func (cp *configParser) interpolate(s *configSection, option string, accum *strings.Builder, rest string, depth int) {
	rawval, ok := cp.lookup(s, option)
	if !ok {
		rawval = rest
	}
	if depth > maxInterpolationDepth {
		raise(configError("InterpolationDepthError", fmt.Sprintf(
			"Recursion limit exceeded in value substitution: option %s in section %s contains an interpolation "+
				"key which cannot be substituted in %d steps. Raw value: %s",
			pyuni.ReprString(option), pyuni.ReprString(s.name), maxInterpolationDepth, pyuni.ReprString(rawval))))
	}
	for rest != "" {
		p := strings.IndexByte(rest, '%')
		if p < 0 {
			accum.WriteString(rest)
			return
		}
		if p > 0 {
			accum.WriteString(rest[:p])
			rest = rest[p:]
		}
		c := ""
		if len(rest) > 1 {
			c = rest[1:2]
		}
		switch c {
		case "%":
			accum.WriteString("%")
			rest = rest[2:]
		case "(":
			rr := []rune(rest)
			m := configKeyRE.Match(rr, 0)
			if m == nil {
				raise(configError("InterpolationSyntaxError", "bad interpolation variable reference "+pyuni.ReprString(rest)))
			}
			name, _ := m.Group(1)
			rest = string(rr[m.End(0):])
			v, ok := cp.lookup(s, name)
			if !ok {
				raise(configError("InterpolationMissingOptionError", fmt.Sprintf(
					"Bad value substitution: option %s in section %s contains an interpolation key %s which is "+
						"not a valid option name. Raw value: %s",
					pyuni.ReprString(option), pyuni.ReprString(s.name), pyuni.ReprString(name), pyuni.ReprString(rawval))))
			}
			if strings.Contains(v, "%") {
				cp.interpolate(s, option, accum, v, depth+1)
			} else {
				accum.WriteString(v)
			}
		default:
			raise(configError("InterpolationSyntaxError", "'%' must be followed by '%' or '(', found: "+pyuni.ReprString(rest)))
		}
	}
}

// configError is the configparser exception class(message).
func configError(class, message string) error {
	return newCheetahError(configparserClass(class), py.String(message))
}
