package ai

import (
	"encoding/json"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"xpense/internal/models"
)

var toolParams = func() map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, d := range toolDefs {
		f := d["function"].(map[string]any)
		out[f["name"].(string)] = f["parameters"].(map[string]any)
	}
	return out
}()

var ambiguousNumber = regexp.MustCompile(`^-?\d{1,3}([.,]\d{3})+$`)

func normalizeArgs(name, raw string) (json.RawMessage, error) {
	schema, ok := toolParams[name]
	if !ok {
		return nil, models.Invalid("неизвестный инструмент %q", name)
	}
	if strings.TrimSpace(raw) == "" {
		raw = "{}"
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return nil, models.Invalid("аргументы — не JSON: %v", err)
	}
	if v == nil {
		v = map[string]any{}
	}
	fixed, err := coerce(schema, v, "аргументы")
	if err != nil {
		return nil, err
	}
	return json.Marshal(fixed)
}

func coerce(schema map[string]any, v any, path string) (any, error) {
	text, isText := v.(string)
	kind, _ := schema["type"].(string)
	if isText && (kind == "object" || kind == "array") {
		var parsed any
		if json.Unmarshal([]byte(text), &parsed) == nil {
			v = parsed
		}
	}
	switch kind {
	case "object":
		return coerceObject(schema, v, path)
	case "array":
		list, ok := v.([]any)
		if !ok {
			list = []any{v}
		}
		item := schema["items"].(map[string]any)
		for i := range list {
			fixed, err := coerce(item, list[i], path+"["+strconv.Itoa(i+1)+"]")
			if err != nil {
				return nil, err
			}
			list[i] = fixed
		}
		return list, nil
	case "number", "integer":
		n, ok := v.(float64)
		if isText {
			n, ok = parseNumber(text)
		}
		if !ok || (kind == "integer" && n != math.Trunc(n)) {
			return nil, models.Invalid("параметр «%s» должен быть числом без разделителей, получено: %v", path, v)
		}
		return n, nil
	case "boolean":
		if isText {
			b, err := strconv.ParseBool(strings.ToLower(strings.TrimSpace(text)))
			if err != nil {
				return nil, models.Invalid("параметр «%s» должен быть true или false", path)
			}
			return b, nil
		}
		if _, ok := v.(bool); !ok {
			return nil, models.Invalid("параметр «%s» должен быть true или false", path)
		}
		return v, nil
	case "string":
		if n, ok := v.(float64); ok {
			text, isText = strconv.FormatFloat(n, 'f', -1, 64), true
		}
		if !isText {
			return nil, models.Invalid("параметр «%s» должен быть строкой", path)
		}
		if enum, ok := schema["enum"].([]string); ok {
			text = strings.ToLower(strings.TrimSpace(text))
			if !slices.Contains(enum, text) {
				return nil, models.Invalid("параметр «%s» может быть только: %s", path, strings.Join(enum, ", "))
			}
		}
		return text, nil
	}
	return v, nil
}

func coerceObject(schema map[string]any, v any, path string) (any, error) {
	in, ok := v.(map[string]any)
	if !ok {
		return nil, models.Invalid("«%s» — ожидался объект", path)
	}
	props := schema["properties"].(map[string]any)
	out := map[string]any{}
	for key, value := range in {
		prop, known := props[key].(map[string]any)
		if len(props) == 0 || value == nil {
			continue
		}
		if !known {
			return nil, models.Invalid("неизвестный параметр «%s», есть только: %s", key, strings.Join(slices.Sorted(maps.Keys(props)), ", "))
		}
		if _, enum := prop["enum"]; value == "" && (enum || prop["type"] != "string") {
			continue
		}
		fixed, err := coerce(prop, value, key)
		if err != nil {
			return nil, err
		}
		out[key] = fixed
	}
	required, _ := schema["required"].([]string)
	for _, key := range required {
		if _, ok := out[key]; !ok {
			return nil, models.Invalid("не хватает параметра «%s»", key)
		}
	}
	return out, nil
}

func parseNumber(s string) (float64, bool) {
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', ' ', ' ', '_':
			return -1
		}
		return r
	}, s)
	if ambiguousNumber.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
	return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}
