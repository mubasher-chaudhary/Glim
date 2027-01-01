// Standard module code generation (spec 4.2): each phrase lowers
// to readable Go standard-library calls, with small helpers where
// the plain call needs error wrapping or a timeout. Fallible
// phrases go through the same failure contexts as task calls, so
// try, or else and task propagation all work the same way.
package codegen

import (
	"fmt"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// compilePhraseArgs compiles phrase inputs left to right, saving
// an earlier plain value when a later input could change it.
func (g *generator) compilePhraseArgs(args []parser.Expression) (codes []string, prelude []string, sideEffect bool, err error) {
	compiledArgs := make([]compiled, len(args))
	for i, arg := range args {
		value, err := g.compileExpr(arg)
		if err != nil {
			return nil, nil, false, err
		}
		compiledArgs[i] = value
	}
	codes = make([]string, len(args))
	for i, arg := range compiledArgs {
		later := compiled{}
		for _, other := range compiledArgs[i+1:] {
			later.sideEffect = later.sideEffect || other.sideEffect
		}
		arg = g.saveIfNeeded(arg, later)
		prelude = append(prelude, arg.prelude...)
		codes[i] = arg.code
		sideEffect = sideEffect || arg.sideEffect
	}
	return codes, prelude, sideEffect, nil
}

// falliblePhrase turns a helper call returning (value, error) into
// a temp plus the current context's failure handling.
func (g *generator) falliblePhrase(prelude []string, call string) (compiled, error) {
	result, err := g.fallibleValue(compiled{prelude: prelude}, call)
	if err != nil {
		return compiled{}, err
	}
	result.sideEffect = true
	return result, nil
}

// voidPhrase turns a helper call returning only error into prelude
// lines with failure handling, and no value.
func (g *generator) voidPhrase(prelude []string, call string) (compiled, error) {
	errVar := g.errTemp()
	prelude = append(prelude, fmt.Sprintf("%s := %s", errVar, call))
	prelude = append(prelude, g.errorCheck(errVar, true)...)
	return compiled{code: "", prelude: prelude, sideEffect: true}, nil
}

// modulePhrase generates one standard-library phrase.
func (g *generator) modulePhrase(e *parser.ModulePhrase) (compiled, error) {
	codes, prelude, sideEffect, err := g.compilePhraseArgs(e.Args)
	if err != nil {
		return compiled{}, err
	}
	argType := func(index int) checker.Type {
		return g.info.ExprTypes[e.Args[index]]
	}
	// numericCode adapts a whole-number input to decimal math.
	numericCode := func(index int) string {
		if argType(index).Kind == checker.Decimal {
			return codes[index]
		}
		return fmt.Sprintf("float64(%s)", codes[index])
	}

	switch e.Phrase {
	// use files
	case "read file":
		g.useHelper("tricksReadFile")
		return g.falliblePhrase(prelude, fmt.Sprintf("tricksReadFile(%s)", codes[0]))
	case "write to file":
		g.useHelper("tricksWriteFile")
		return g.voidPhrase(prelude, fmt.Sprintf("tricksWriteFile(%s, %s)", codes[1], codes[0]))
	case "append to file":
		g.useHelper("tricksAppendFile")
		return g.voidPhrase(prelude, fmt.Sprintf("tricksAppendFile(%s, %s)", codes[1], codes[0]))
	case "delete file":
		g.useHelper("tricksDeleteFile")
		return g.voidPhrase(prelude, fmt.Sprintf("tricksDeleteFile(%s)", codes[0]))
	case "file exists":
		g.useHelper("tricksFileExists")
		return compiled{
			code:       fmt.Sprintf("tricksFileExists(%s)", codes[0]),
			prelude:    prelude,
			sideEffect: true,
		}, nil

	// use json
	case "turn into json":
		g.useHelper("tricksToJSON")
		return g.falliblePhrase(prelude, fmt.Sprintf("tricksToJSON(%s)", codes[0]))
	case "read json":
		g.useHelper("tricksReadJSON")
		prototype, protoPrelude, err := g.jsonPrototype(g.info.ExprTypes[e])
		if err != nil {
			return compiled{}, err
		}
		prelude = append(prelude, protoPrelude...)
		result, err := g.falliblePhrase(prelude,
			fmt.Sprintf("tricksReadJSON(%s, %s)", codes[0], prototype))
		if err != nil {
			return compiled{}, err
		}
		if g.info.ExprTypes[e].Kind == checker.List {
			// A json null (or an empty read) still gives a real
			// empty list, so length, add and turn into json all
			// behave the way Tricks lists do.
			result.prelude = append(result.prelude,
				fmt.Sprintf("if %s == nil {", result.code),
				fmt.Sprintf("\t%s = %s{}", result.code, g.info.ExprTypes[e].GoType()),
				"}")
		}
		return result, nil

	// use http
	case "fetch":
		g.useHelper("tricksFetch")
		return g.falliblePhrase(prelude, fmt.Sprintf("tricksFetch(%s)", codes[0]))
	case "send to url":
		g.useHelper("tricksSend")
		return g.falliblePhrase(prelude, fmt.Sprintf("tricksSend(%s, %s)", codes[1], codes[0]))

	// use time
	case "now":
		g.needsTime = true
		return compiled{code: "time.Now()", prelude: prelude, sideEffect: true}, nil
	case "today":
		g.useHelper("tricksToday")
		return compiled{code: "tricksToday()", prelude: prelude, sideEffect: true}, nil
	case "wait":
		g.needsTime = true
		unit := map[string]string{
			"millisecond": "time.Millisecond", "milliseconds": "time.Millisecond",
			"second": "time.Second", "seconds": "time.Second",
			"minute": "time.Minute", "minutes": "time.Minute",
			"hour": "time.Hour", "hours": "time.Hour",
		}[e.Extra]
		var sleep string
		if argType(0).Kind == checker.Decimal {
			sleep = fmt.Sprintf("time.Sleep(time.Duration(%s * float64(%s)))", codes[0], unit)
		} else {
			sleep = fmt.Sprintf("time.Sleep(time.Duration(%s) * %s)", codes[0], unit)
		}
		return compiled{
			code:       "",
			prelude:    append(prelude, sleep),
			sideEffect: true,
		}, nil
	case "format time":
		return compiled{
			code:       fmt.Sprintf("%s.Format(%s)", codes[0], codes[1]),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil

	// use math
	case "round":
		g.needsMath = true
		return compiled{
			code:       fmt.Sprintf("int(math.Round(%s))", numericCode(0)),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	case "square root of":
		g.needsMath = true
		return compiled{
			code:       fmt.Sprintf("math.Sqrt(%s)", numericCode(0)),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	case "random between":
		resultType := g.info.ExprTypes[e]
		if resultType.Kind == checker.Decimal {
			g.useHelper("tricksRandomDecimal")
			low := convert(codes[0], argType(0), resultType)
			high := convert(codes[1], argType(1), resultType)
			return compiled{
				code:       fmt.Sprintf("tricksRandomDecimal(%s, %s)", low, high),
				prelude:    prelude,
				sideEffect: true,
			}, nil
		}
		g.useHelper("tricksRandomNumber")
		return compiled{
			code:       fmt.Sprintf("tricksRandomNumber(%s, %s)", codes[0], codes[1]),
			prelude:    prelude,
			sideEffect: true,
		}, nil

	// use env
	case "get setting":
		g.useHelper("tricksGetSetting")
		return g.falliblePhrase(prelude, fmt.Sprintf("tricksGetSetting(%s)", codes[0]))

	// use uuid (standard library; no install, no native consent)
	case "new_uuid":
		g.useHelper("tricksNewUUID")
		return compiled{
			code:       "tricksNewUUID()",
			prelude:    prelude,
			sideEffect: true,
		}, nil
	case "is_uuid":
		g.useHelper("tricksIsUUID")
		return compiled{
			code:       fmt.Sprintf("tricksIsUUID(%s)", codes[0]),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	case "normalize_uuid":
		g.useHelper("tricksNormalizeUUID")
		return g.falliblePhrase(prelude, fmt.Sprintf("tricksNormalizeUUID(%s)", codes[0]))

	// use text
	case "uppercase of":
		g.needsStrings = true
		return compiled{
			code:       fmt.Sprintf("strings.ToUpper(%s)", codes[0]),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	case "lowercase of":
		g.needsStrings = true
		return compiled{
			code:       fmt.Sprintf("strings.ToLower(%s)", codes[0]),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	case "trim":
		g.needsStrings = true
		return compiled{
			code:       fmt.Sprintf("strings.TrimSpace(%s)", codes[0]),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	case "split":
		g.needsStrings = true
		return compiled{
			code:       fmt.Sprintf("strings.Split(%s, %s)", codes[0], codes[1]),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	case "join":
		g.needsStrings = true
		return compiled{
			code:       fmt.Sprintf("strings.Join(%s, %s)", codes[0], codes[1]),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	}
	return compiled{}, fmt.Errorf("tricks: the %s module phrase %q is recognised but not implemented yet", e.Module, e.Phrase)
}

// jsonPrototype is the starting value read json fills in: a group
// built from its defaults (so a field the json leaves out keeps
// its default), an empty list, or a plain zero value. Its type is
// what tells the generic helper what to read.
func (g *generator) jsonPrototype(typ checker.Type) (string, []string, error) {
	switch typ.Kind {
	case checker.Group:
		group := g.info.Groups[typ.Name]
		if group == nil {
			return "", nil, fmt.Errorf("tricks bug: group %s missing from checker info", typ.Name)
		}
		var prelude []string
		var fields []string
		for _, field := range group.Fields {
			if field.Default == nil {
				continue
			}
			value, err := g.compileExpr(field.Default)
			if err != nil {
				return "", nil, err
			}
			prelude = append(prelude, value.prelude...)
			code := convert(value.code, g.info.ExprTypes[field.Default], field.Type)
			fields = append(fields, fmt.Sprintf("%s: %s", field.Name, code))
		}
		return fmt.Sprintf("%s{%s}", group.Name, strings.Join(fields, ", ")), prelude, nil
	case checker.List, checker.Map:
		return typ.GoType() + "{}", nil, nil
	default:
		return g.zeroCode(typ), nil, nil
	}
}

// Standard module runtime helpers, added to the shared helper table.
func init() {
	helperCode["tricksReadFile"] = `// tricksReadFile reads a whole file as text.
func tricksReadFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("could not read the file %q: %w", path, err)
	}
	return string(content), nil
}
`
	helperCode["tricksWriteFile"] = `// tricksWriteFile writes text to a file, replacing what was there.
// The folder must already exist.
func tricksWriteFile(path, content string) error {
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return fmt.Errorf("could not write the file %q: %w", path, err)
	}
	return nil
}
`
	helperCode["tricksAppendFile"] = `// tricksAppendFile adds text to the end of a file, creating the
// file first when it does not exist yet.
func tricksAppendFile(path, content string) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("could not open the file %q to append to it: %w", path, err)
	}
	if _, err := file.WriteString(content); err != nil {
		file.Close()
		return fmt.Errorf("could not append to the file %q: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("could not finish writing the file %q: %w", path, err)
	}
	return nil
}
`
	helperCode["tricksDeleteFile"] = `// tricksDeleteFile removes a file.
func tricksDeleteFile(path string) error {
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("could not delete the file %q: %w", path, err)
	}
	return nil
}
`
	helperCode["tricksFileExists"] = `// tricksFileExists reports whether a file (or folder) is there.
func tricksFileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
`
	helperCode["tricksToJSON"] = `// tricksToJSON turns a value into readable, indented json text.
func tricksToJSON(value any) (string, error) {
	content, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", fmt.Errorf("could not turn this value into json: %w", err)
	}
	return string(content), nil
}
`
	helperCode["tricksReadJSON"] = `// tricksReadJSON reads json text into a value shaped like target,
// which also supplies defaults for fields the json leaves out.
func tricksReadJSON[T any](content string, target T) (T, error) {
	if err := json.Unmarshal([]byte(content), &target); err != nil {
		var zero T
		return zero, fmt.Errorf("could not read this json: %w", err)
	}
	return target, nil
}
`
	helperCode["tricksFetch"] = `// tricksFetch downloads a page as text, waiting at most 30 seconds.
func tricksFetch(url string) (string, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("could not fetch %q: %w", url, err)
	}
	return tricksHTTPResult(url, response)
}
`
	helperCode["tricksSend"] = `// tricksSend posts text to a url and gives back the reply as text,
// waiting at most 30 seconds. Json text is labelled as json.
func tricksSend(url, content string) (string, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	trimmed := strings.TrimSpace(content)
	contentType := "text/plain; charset=utf-8"
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		contentType = "application/json"
	}
	response, err := client.Post(url, contentType, bytes.NewBufferString(content))
	if err != nil {
		return "", fmt.Errorf("could not send to %q: %w", url, err)
	}
	return tricksHTTPResult(url, response)
}
`
	helperCode["tricksHTTPResult"] = `// tricksHTTPResult reads a response body as text. A status of 400
// or more is a failure carrying the status and the start of the
// reply, so catch problem can show what the server said.
func tricksHTTPResult(url string, response *http.Response) (string, error) {
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		return "", fmt.Errorf("could not read the reply from %q: %w", url, err)
	}
	if response.StatusCode >= 400 {
		reply := strings.TrimSpace(string(content))
		if len(reply) > 200 {
			reply = reply[:200] + "..."
		}
		if reply == "" {
			return "", fmt.Errorf("the request to %q failed with status %s", url, response.Status)
		}
		return "", fmt.Errorf("the request to %q failed with status %s: %s", url, response.Status, reply)
	}
	return string(content), nil
}
`
	helperCode["tricksGetSetting"] = `// tricksGetSetting reads a setting from the environment. A setting
// that is missing or empty is a failure, so or else can supply
// the default.
func tricksGetSetting(name string) (string, error) {
	value, set := os.LookupEnv(name)
	if !set || value == "" {
		return "", fmt.Errorf("the setting %q is not set", name)
	}
	return value, nil
}
`
	helperCode["tricksToday"] = `// tricksToday is the start of today, in this computer's time zone.
func tricksToday() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}
`
	helperCode["tricksTimeText"] = `// tricksTimeText writes a time the way Tricks says it.
func tricksTimeText(value time.Time) string {
	return value.Format("2006-01-02 15:04:05")
}
`
	helperCode["tricksRandomNumber"] = `// tricksRandomNumber picks a whole number from low to high, both
// ends included. The ends may be written in either order.
func tricksRandomNumber(low, high int) int {
	if high < low {
		low, high = high, low
	}
	return low + rand.IntN(high-low+1)
}
`
	helperCode["tricksRandomDecimal"] = `// tricksRandomDecimal picks a decimal from low up to high. The
// ends may be written in either order.
func tricksRandomDecimal(low, high float64) float64 {
	if high < low {
		low, high = high, low
	}
	return low + rand.Float64()*(high-low)
}
`

	helperCode["tricksNewUUID"] = `// tricksNewUUID returns a new random (version 4) UUID as text,
// like "3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f". It panics only if
// the operating system's random source fails, which means the
// machine cannot make safe random values at all.
func tricksNewUUID() string {
	var b [16]byte
	if _, err := cryptorand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("uuid: cannot read random bytes: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10xx
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
`
	helperCode["tricksIsUUID"] = `// tricksIsUUID reports whether value is a UUID in the standard
// 8-4-4-4-12 hexadecimal form (either letter case).
func tricksIsUUID(value string) bool {
	_, err := tricksNormalizeUUID(value)
	return err == nil
}
`
	helperCode["tricksNormalizeUUID"] = `// tricksNormalizeUUID returns value as a lower-case UUID, or
// fails when value is not a UUID.
func tricksNormalizeUUID(value string) (string, error) {
	parts := strings.Split(strings.TrimSpace(value), "-")
	lengths := []int{8, 4, 4, 4, 12}
	if len(parts) != len(lengths) {
		return "", errors.New("that is not a UUID: a UUID looks like 3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f")
	}
	for i, part := range parts {
		if len(part) != lengths[i] {
			return "", errors.New("that is not a UUID: a UUID looks like 3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f")
		}
		for _, r := range part {
			isDigit := r >= '0' && r <= '9'
			isLower := r >= 'a' && r <= 'f'
			isUpper := r >= 'A' && r <= 'F'
			if !isDigit && !isLower && !isUpper {
				return "", errors.New("that is not a UUID: a UUID uses only the digits 0-9 and letters a-f")
			}
		}
	}
	return strings.ToLower(strings.Join(parts, "-")), nil
}
`
}
