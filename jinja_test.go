package jinja_test

import (
	"context"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/ardanlabs/jinja"
)

// =============================================================================
// Basic engine tests (no model dependency)
// =============================================================================

func TestBasicRender(t *testing.T) {
	tmpl, err := jinja.Compile("Hello {{ name }}!")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"name": "World",
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	if result != "Hello World!" {
		t.Errorf("expected 'Hello World!', got %q", result)
	}
}

func TestNumericEquality(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   string
	}{
		{"distinct large integers", `{{ 9007199254740992 == 9007199254740993 }}`, "False"},
		{"large integer and rounded float", `{{ 9007199254740993 == 9007199254740992.0 }}`, "False"},
		{"large integer inequality", `{{ 9007199254740992 != 9007199254740993 }}`, "True"},
		{"equal integer and float", `{{ 1 == 1.0 }}`, "True"},
		{"nested numeric equality", `{{ [{'qfi': 1}] == [{'qfi': 1.0}] }}`, "True"},
		{"numeric membership", `{{ 1.0 in [1] }}`, "True"},
		{"boolean numeric equality", `{{ true == 1 }}`, "True"},
		{"equalto numeric equality", `{{ 1 is equalto(1.0) }}`, "True"},
		{"float before integer", `{{ 1.0 == 1 }}`, "True"},
		{"fractional float", `{{ -1 == -1.5 }}`, "False"},
		{"minimum integer and float", `{{ min_int == -9223372036854775808.0 }}`, "True"},
		{"float above integer range", `{{ min_int == 9223372036854775808.0 }}`, "False"},
		{"float below integer range", `{{ min_int == -9223372036854777856.0 }}`, "False"},
		{"maximum integer and rounded float", `{{ 9223372036854775807 == 9223372036854775808.0 }}`, "False"},
		{"integer and nan", `{{ min_int == nan }}`, "False"},
		{"nan and itself", `{{ nan == nan }}`, "False"},
		{"integer and infinity", `{{ min_int == inf }}`, "False"},
		{"float infinity", `{{ inf == inf }}`, "True"},
		{"unique mixed numbers", `{{ [true,1,1.0,0.0,false,0,1.5,1.5,'1']|unique }}`, "[True, 0.0, 1.5, '1']"},
		{"unique large integers", `{{ [9007199254740993,9007199254740992.0,9007199254740992]|unique|length }}`, "2"},
		{"unique integer boundaries", `{{ [min_int,-9223372036854775808.0,9223372036854775808.0,9223372036854775807]|unique|length }}`, "3"},
		{"unique nonfinite floats", `{{ [nan,nan,inf,inf,-inf,-inf]|unique|length }}`, "4"},
		// sameas tests identity, not numeric equality.
		{"integer and float are not identical", `{{ 1 is sameas(1.0) }}`, "False"},
		{"true and integer are not identical", `{{ true is sameas(1) }}`, "False"},
		{"false and float are not identical", `{{ false is sameas(0.0) }}`, "False"},
		{"equal lists are not identical", `{{ [1] is sameas([1.0]) }}`, "False"},
		{"equal dictionaries are not identical", `{{ {'qfi': 1} is sameas({'qfi': 1.0}) }}`, "False"},
		{"list identity", `{% set a = [1] %}{{ a is sameas(a) }}`, "True"},
		{"dictionary identity", `{% set a = {'qfi': 1} %}{{ a is sameas(a) }}`, "True"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got, err := tmpl.Render(map[string]any{
				"min_int": int64(math.MinInt64),
				"nan":     math.NaN(),
				"inf":     math.Inf(1),
			})
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNumericOrdering(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   string
	}{
		{"distinct large integers", `{{ 9007199254740992 < 9007199254740993 }}`, "True"},
		{"large integer and rounded float", `{{ 9007199254740993 > 9007199254740992.0 }}`, "True"},
		{"float before large integer", `{{ 9007199254740992.0 < 9007199254740993 }}`, "True"},
		{"negative large integer", `{{ -9007199254740993 < -9007199254740992.0 }}`, "True"},
		{"non-strict large integer comparisons", `{{ 9007199254740993 <= 9007199254740992 }}|{{ 9007199254740992 >= 9007199254740993 }}`, "False|False"},
		{"fractional comparisons", `{{ -1 > -1.5 }}|{{ -1 < -0.5 }}|{{ 1 < 1.5 }}|{{ 1.5 > 1 }}`, "True|True|True|True"},
		{"integer boundaries", `{{ max_int < 9223372036854775808.0 }}|{{ min_int >= -9223372036854775808.0 }}|{{ min_int > -9223372036854777856.0 }}`, "True|True|True"},
		{"sort large integers", `{{ [9007199254740993, 9007199254740992] | sort }}`, "[9007199254740992, 9007199254740993]"},
		{"reverse sort large integers", `{{ [9007199254740992, 9007199254740993] | sort(reverse=true) }}`, "[9007199254740993, 9007199254740992]"},
		{"minimum large integer", `{{ [9007199254740993, 9007199254740992] | min }}`, "9007199254740992"},
		{"maximum large integer", `{{ [9007199254740992, 9007199254740993] | max }}`, "9007199254740993"},
		{"ordering tests", `{{ 9007199254740993 is gt(9007199254740992) }}|{{ 9007199254740992 is lt(9007199254740993) }}|{{ 9007199254740993 is le(9007199254740992) }}|{{ 9007199254740992 is ge(9007199254740993) }}`, "True|True|False|False"},
		{"nan on right", `{{ 1 < nan }}|{{ 1 > nan }}|{{ 1 <= nan }}|{{ 1 >= nan }}`, "False|False|False|False"},
		{"nan on left", `{{ nan < 1 }}|{{ nan > 1 }}|{{ nan <= 1 }}|{{ nan >= 1 }}`, "False|False|False|False"},
		{"float nan comparisons", `{{ 1.5 < nan }}|{{ nan > 1.5 }}|{{ nan <= nan }}|{{ nan >= nan }}`, "False|False|False|False"},
		{"nan ordering tests", `{{ 1 is gt(nan) }}|{{ nan is lt(1) }}|{{ 1 is le(nan) }}|{{ nan is ge(1) }}`, "False|False|False|False"},
		{"equal numeric values remain ordered", `{{ 1 <= 1.0 }}|{{ 1.0 >= 1 }}|{{ 1 < 1.0 }}|{{ 1.0 > 1 }}`, "True|True|False|False"},
		{"boolean numeric ordering", `{{ false < 0.5 }}|{{ 0.5 < true }}|{{ true >= 1 }}|{{ 0 <= false }}`, "True|True|True|True"},
		{"infinities", `{{ max_int < inf }}|{{ min_int > -inf }}`, "True|True"},
		{"small numeric and string controls", `{{ 2 < 3 }}|{{ 3.5 > 2.5 }}|{{ false < true }}|{{ 'apple' < 'banana' }}`, "True|True|True|True"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got, err := tmpl.Render(map[string]any{
				"min_int": int64(math.MinInt64),
				"max_int": int64(math.MaxInt64),
				"nan":     math.NaN(),
				"inf":     math.Inf(1),
			})
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNumericLiterals(t *testing.T) {
	for _, tc := range []struct {
		name           string
		source         string
		want           string
		wantCompileErr bool
	}{
		{"malformed exponent", `{{ 1.2e+ }}`, "", true},
		{"oversized integer", `{{ 999999999999999999999999 }}`, "", true},
		{"integer above supported range", `{{ 9223372036854775808 }}`, "", true},
		{"integer below supported range", `{{ -9223372036854775809 }}`, "", true},
		{"float overflow", `{{ 1.0e400 }}`, "", true},
		{"minimum integer", `{{ -9223372036854775808 }}`, "-9223372036854775808", false},
		{"minimum integer with filter", `{{ -9223372036854775808 | int }}`, "-9223372036854775808", false},
		{"parenthesized minimum integer with filter", `{{ (-9223372036854775808) | int }}`, "-9223372036854775808", false},
		{"minimum integer with chained filters", `{{ -9223372036854775808 | string | length }}`, "20", false},
		{"maximum integer", `{{ 9223372036854775807 }}`, "9223372036854775807", false},
		{"valid exponent", `{{ 1.25e+2 == 125.0 }}`, "True", false},
		{"small negative integer with filter", `{{ -42 | int }}`, "-42", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tc.source)
			if tc.wantCompileErr {
				if err == nil {
					t.Fatal("compile: got no error, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got, err := tmpl.Render(nil)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSumFilter(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   string
	}{
		{"large positive integers", `{{ [9007199254740993, 2] | sum }}`, "9007199254740995"},
		{"large negative integers", `{{ [-9007199254740993, -2] | sum }}`, "-9007199254740995"},
		{"integer cancellation", `{{ [9007199254740993, -9007199254740992] | sum }}`, "1"},
		{"maximum integer", `{{ [9223372036854775807] | sum }}`, "9223372036854775807"},
		{"minimum integer", `{{ [-9223372036854775808] | sum }}`, "-9223372036854775808"},
		{"ordinary integers", `{{ [2, -3, 8] | sum }}`, "7"},
		{"empty list", `{{ [] | sum }}`, "0"},
		{"floats", `{{ [1.25, 2.5] | sum }}`, "3.75"},
		{"mixed numeric types", `{{ [2, 0.5, 3] | sum }}`, "5.5"},
		{"integer cancellation before float", `{{ [9007199254740993, -9007199254740992, 0.5] | sum }}`, "1.5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got, err := tmpl.Render(nil)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSelectionFilters(t *testing.T) {
	rows := []map[string]any{
		{"id": 1, "enabled": true},
		{"id": 2, "enabled": false},
		{"id": 3},
	}
	for _, tc := range []struct {
		name   string
		source string
		want   string
	}{
		{"select default", `{{ [0, 1, 2] | select | list }}`, "[1, 2]"},
		{"reject default", `{{ [0, 1, 2] | reject | list }}`, "[0]"},
		{"selectattr default", `{{ rows | selectattr('enabled') | map(attribute='id') | list }}`, "[1]"},
		{"rejectattr default", `{{ rows | rejectattr('enabled') | map(attribute='id') | list }}`, "[2, 3]"},
		{"select empty", `{{ [] | select | list }}`, "[]"},
		{"reject empty", `{{ [] | reject | list }}`, "[]"},
		{"selectattr empty", `{{ [] | selectattr('enabled') | list }}`, "[]"},
		{"rejectattr empty", `{{ [] | rejectattr('enabled') | list }}`, "[]"},
		{"select explicit test", `{{ [0, 1, 2] | select('odd') | list }}`, "[1]"},
		{"reject explicit test", `{{ [0, 1, 2] | reject('odd') | list }}`, "[0, 2]"},
		{"selectattr explicit test", `{{ rows | selectattr('enabled', 'defined') | map(attribute='id') | list }}`, "[1, 2]"},
		{"rejectattr explicit test", `{{ rows | rejectattr('enabled', 'defined') | map(attribute='id') | list }}`, "[3]"},
		{"select test argument", `{{ [0, 1, 2] | select('equalto', 2) | list }}`, "[2]"},
		{"reject test argument", `{{ [0, 1, 2] | reject('equalto', 2) | list }}`, "[0, 1]"},
		{"selectattr test argument", `{{ rows | selectattr('enabled', 'equalto', false) | map(attribute='id') | list }}`, "[2]"},
		{"rejectattr test argument", `{{ rows | rejectattr('enabled', 'equalto', false) | map(attribute='id') | list }}`, "[1, 3]"},
		{"unique original spelling", `{{ ['Été','été','A','a','B']|unique|join(',') }}`, "Été,A,B"},
		{"unique nested attribute", `{{ [{'p':{'id':'B'}}, {'p':{'id':'b'}}, {}, {'p':{'id':none}}, {}]|unique(attribute='p.id') }}`, "[{'p': {'id': 'B'}}, {}, {'p': {'id': None}}]"},
		{"unique structural keys", `{{ [[1], [1.0], {'n':true}, {'n':1}, [2]]|unique }}`, "[[1], {'n': True}, [2]]"},
		{"unique callable keys", `{{ [range, range, dict, dict]|unique|length }}`, "4"},
		{"unique result independent", `{% set a = [3,1,2] %}{% set b = a|unique %}{% set _ = b.pop(0) %}{{ a }}:{{ b }}`, "[3, 1, 2]:[1, 2]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("render: unexpected panic: %v", p)
				}
			}()
			got, err := tmpl.Render(map[string]any{"rows": rows})
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSequenceRepetition(t *testing.T) {
	for _, tc := range []struct {
		name    string
		source  string
		want    string
		wantErr bool
	}{
		{"string repetition", `{{ 'ab' * 3 }}`, "ababab", false},
		{"reversed string operands", `{{ 3 * '-' }}`, "---", false},
		{"negative string count", `{{ 'x' * -1 }}`, "", false},
		{"list repetition", `{{ [1, 0] * 2 }}`, "[1, 0, 1, 0]", false},
		{"reversed list operands", `{{ 2 * [1, 0] }}`, "[1, 0, 1, 0]", false},
		{"negative list count", `{{ [1] * -2 }}`, "[]", false},
		{"zero counts", `{{ 'x' * 0 }}|{{ [1] * 0 }}`, "|[]", false},
		{"boolean counts", `{{ 'x' * true }}|{{ false * [1] }}`, "x|[]", false},
		{"unicode repetition", `{{ 3 * 'é' }}`, "ééé", false},
		{"empty list copy independence", `{% set a = [] %}{% set b = a * 3 %}{% set ignored = b.append(1) %}{{ a }}|{{ b }}`, "[]|[1]", false},
		{"nonempty list copy independence", `{% set a = [2] %}{% set b = a * 2 %}{% set ignored = b.append(1) %}{{ a }}|{{ b }}`, "[2]|[2, 2, 1]", false},
		{"zero count copy independence", `{% set a = [2] %}{% set b = a * 0 %}{% set ignored = b.append(1) %}{{ a }}|{{ b }}`, "[2]|[1]", false},
		{"nested elements remain shared", `{% set a = [[]] %}{% set b = a * 2 %}{% set ignored = b[0].append(7) %}{{ a }}|{{ b }}`, "[[7]]|[[7], [7]]", false},
		{"empty string huge count", `{{ '' * 9223372036854775807 }}`, "", false},
		{"empty list huge count", `{{ [] * 9223372036854775807 }}`, "[]", false},
		{"string size overflow", `{{ 'NR' * 9223372036854775807 }}`, "", true},
		{"list size overflow", `{{ 9223372036854775807 * [1, 2] }}`, "", true},
		{"string allocation budget", `{{ 'x' * 67108865 }}`, "", true},
		{"list allocation budget", `{{ [1] * oversized_list_count }}`, "", true},
		{"numeric multiplication unchanged", `{{ 3 * 4 }}|{{ 2.5 * 4 == 10.0 }}`, "12|True", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			// Report a rendering panic as a failure without aborting other cases.
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("render: unexpected panic: %v", p)
				}
			}()
			got, err := tmpl.Render(map[string]any{
				"oversized_list_count": int64((64<<20)/unsafe.Sizeof(jinja.Value{})) + 1,
			})
			if tc.wantErr {
				if err == nil {
					t.Fatal("render: got no error, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRangeIntegerBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   string
	}{
		{"positive overflow", `{{ range(9223372036854775805, 9223372036854775807, 3) | list }}`, "[9223372036854775805]"},
		{"negative overflow", `{{ range(-9223372036854775806, -9223372036854775808, -3) | list }}`, "[-9223372036854775806]"},
		{"maximum positive step", `{{ range(1, 2, 9223372036854775807) | list }}`, "[1]"},
		{"large negative step", `{{ range(-2, -3, -9223372036854775807) | list }}`, "[-2]"},
		{"minimum negative step", `{{ range(9223372036854775807, -9223372036854775808, -9223372036854775808) | list }}`, "[9223372036854775807, -1]"},
		{"positive exact stop", `{{ range(9223372036854775803, 9223372036854775807, 2) | list }}`, "[9223372036854775803, 9223372036854775805]"},
		{"negative exact stop", `{{ range(-9223372036854775804, -9223372036854775808, -2) | list }}`, "[-9223372036854775804, -9223372036854775806]"},
		{"positive empty range", `{{ range(9223372036854775807, 9223372036854775805, 3) | list }}`, "[]"},
		{"negative empty range", `{{ range(-9223372036854775808, -9223372036854775806, -3) | list }}`, "[]"},
		{"ordinary range", `{{ range(2, 9, 3) | list }}`, "[2, 5, 8]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Isolate runaway allocation from a wrapped counter. A goroutine
			// timeout would leave the broken render running in this process.
			if os.Getenv("JINJA_RANGE_WORKER") != "1" {
				executable, err := os.Executable()
				if err != nil {
					t.Fatalf("test executable: %v", err)
				}
				t.Setenv("JINJA_RANGE_WORKER", "1")
				t.Setenv("GOMEMLIMIT", "16MiB")
				ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
				defer cancel()
				pattern := "^TestRangeIntegerBoundaries$/^" + strings.ReplaceAll(tc.name, " ", "_") + "$"
				cmd := exec.CommandContext(ctx, executable, "-test.run="+pattern)
				output, err := cmd.CombinedOutput()
				if ctx.Err() != nil {
					t.Fatalf("render did not finish within 2 seconds; want %q", tc.want)
				}
				if err != nil {
					t.Fatalf("render subprocess: %v\n%s", err, output)
				}
				return
			}

			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got, err := tmpl.Render(nil)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCircularValues(t *testing.T) {
	for _, tc := range []struct {
		name    string
		source  string
		want    string
		wantErr bool
	}{
		{"recursive dictionary", `{% set d = {'name': 'upf'} %}{% set ignored = d.update({'parent': d}) %}{{ d }}`, "{'name': 'upf', 'parent': {...}}", false},
		{"recursive list", `{% set a = [] %}{% set ignored = a.append(a) %}{{ a }}`, "[[...]]", false},
		{"dictionary list cycle", `{% set d = {} %}{% set a = [d] %}{% set ignored = d.update({'items': a}) %}{{ d }}`, "{'items': [{...}]}", false},
		{"dictionary self equality", `{% set d = {} %}{% set ignored = d.update({'self': d}) %}{{ d == d }}`, "True", false},
		{"list self equality", `{% set a = [] %}{% set ignored = a.append(a) %}{{ a == a }}`, "True", false},
		{"equal list cycles", `{% set a = [] %}{% set b = [] %}{% set _ = a.append(a) %}{% set _ = b.append(b) %}{{ a == b }}`, "True", false},
		{"difference after list cycle", `{% set a = [] %}{% set b = [] %}{% set _ = a.append(a) %}{% set _ = b.append(b) %}{% set _ = a.append(1) %}{% set _ = b.append(2) %}{{ a == b }} {{ a < b }}`, "False False", false},
		{"equal dictionary cycles", `{% set a = {} %}{% set b = {} %}{% set _ = a.update({'self': a}) %}{% set _ = b.update({'self': b}) %}{{ a == b }}`, "True", false},
		{"difference after dictionary cycle", `{% set a = {} %}{% set b = {} %}{% set _ = a.update({'self': a, 'n': 1}) %}{% set _ = b.update({'self': b, 'n': 2}) %}{{ a == b }}`, "False", false},
		{"circular dictionary json", `{% set d = {} %}{% set ignored = d.update({'self': d}) %}{{ d | tojson }}`, "", true},
		{"circular list json", `{% set a = [] %}{% set ignored = a.append(a) %}{{ a | tojson }}`, "", true},
		{"mixed cycle json", `{% set d = {} %}{% set a = [d] %}{% set ignored = d.update({'items': a}) %}{{ a | tojson }}`, "", true},
		{"indented circular json", `{% set d = {} %}{% set ignored = d.update({'self': d}) %}{{ d | tojson(indent=2) }}`, "", true},
		{"shared references render", `{% set d = {'n': 1} %}{% set a = [d] %}{{ [a, a, d] }}`, "[[{'n': 1}], [{'n': 1}], {'n': 1}]", false},
		{"shared references json", `{% set d = {'n': 1} %}{% set a = [d] %}{{ [a, a, d] | tojson }}`, `[[{"n": 1}], [{"n": 1}], {"n": 1}]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Stack overflow is fatal, not a recoverable panic. Keep broken
			// renders in child processes with bounded stack growth and runtime.
			if os.Getenv("JINJA_CIRCULAR_WORKER") != "1" {
				executable, err := os.Executable()
				if err != nil {
					t.Fatalf("test executable: %v", err)
				}
				t.Setenv("JINJA_CIRCULAR_WORKER", "1")
				t.Setenv("GOTRACEBACK", "none")
				ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
				defer cancel()
				pattern := "^TestCircularValues$/^" + strings.ReplaceAll(tc.name, " ", "_") + "$"
				cmd := exec.CommandContext(ctx, executable, "-test.run="+pattern)
				output, err := cmd.CombinedOutput()
				if ctx.Err() != nil {
					t.Fatal("render did not finish within 2 seconds")
				}
				if err != nil {
					// Fatal stack overflows print huge traces even with
					// GOTRACEBACK=none. Keep the diagnostic's leading bytes.
					t.Fatalf("render subprocess: %v\n%.512s", err, output)
				}
				return
			}

			previous := debug.SetMaxStack(2 << 20)
			defer debug.SetMaxStack(previous)
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got, err := tmpl.Render(nil)
			if tc.wantErr {
				if err == nil {
					t.Fatal("render: got no error, want error for circular JSON")
				}
				return
			}
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestForLoop(t *testing.T) {
	source := `{% for item in items %}{{ item }}{% if not loop.last %}, {% endif %}{% endfor %}`
	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []any{"a", "b", "c"},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	if result != "a, b, c" {
		t.Errorf("expected 'a, b, c', got %q", result)
	}
}

func TestLoopState(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   string
	}{
		{"neighbors and reverse positions", `{% for x in [1,2,3] %}{{ loop.previtem|default('-') }}{{ loop.nextitem|default('-') }}:{{ loop.revindex }}{{ loop.revindex0 }};{% endfor %}`, "-2:32;13:21;2-:10;"},
		{"dynamic access after changed", `{% for x in [1,1,2] %}{% if loop.first %}{{ loop.changed(x) }}{% else %}{{ loop['changed'](x) }}{% endif %}:{{ loop.index }};{% endfor %}`, "True:1;False:2;True:3;"},
		{"alias across iterations", `{% set ns = namespace() %}{% for x in [1,2] %}{% if loop.first %}{% set ns.outer = loop %}{% endif %}{% for y in [1,2] %}{{ ns.outer.index }}{{ loop.index }};{% endfor %}{% endfor %}`, "11;12;21;22;"},
		{"saved cycle", `{% set ns = namespace() %}{% for x in [1,2] %}{% if loop.first %}{% set ns.pick = loop.cycle %}{% endif %}{{ loop.cycle('a','b') }}{% endfor %}{{ ns.pick('a','b') }}`, "aba"},
		{"nested macro captures both scopes", `{% set ns = namespace() %}{% for x in [1,2] %}{% for y in [3,4] %}{% if x == 1 and y == 3 %}{% macro show() %}{{ x }}{{ y }}{% endmacro %}{% set ns.saved = show %}{% endif %}{% endfor %}{% endfor %}{{ ns.saved() }}`, "13"},
		{"saved caller", `{% set ns = namespace() %}{% macro save() %}{% set ns.saved = caller %}{% endmacro %}{% for x in ['a','b'] %}{% if loop.first %}{% call save() %}{{ x }}{% endcall %}{% endif %}{% endfor %}{{ ns.saved() }}`, "a"},
		{"assignment before continue", `{% set v = 'outer' %}{% for x in [1,2] %}{% if loop.first %}{% set v = 'inner' %}{% continue %}{% endif %}{{ v }}{% endfor %}`, "outer"},
		{"shadowed metadata", `{% for x in [1,2] %}{% if loop.first %}{% set loop = {'index': 9} %}{% endif %}{{ loop.index }}{% endfor %}`, "92"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got, err := tmpl.Render(nil)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIfElse(t *testing.T) {
	source := `{% if x %}yes{% else %}no{% endif %}`
	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"x": true})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if result != "yes" {
		t.Errorf("expected 'yes', got %q", result)
	}

	result, err = tmpl.Render(map[string]any{"x": false})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if result != "no" {
		t.Errorf("expected 'no', got %q", result)
	}
}

func TestTojsonFilter(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{"default separators", `{{ data | tojson }}`, `{"name": "test", "values": [1, 2]}`},
		{"compact separators", `{{ data | tojson(separators=[',', ':']) }}`, `{"name":"test","values":[1,2]}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tt.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}

			result, err := tmpl.Render(map[string]any{
				"data": map[string]any{"name": "test", "values": []int{1, 2}},
			})
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if result != tt.want {
				t.Errorf("result: got %q, want %q", result, tt.want)
			}
		})
	}
}

func TestListFilter(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   string
	}{
		{"dictionary keys in insertion order", `{{ {'z': 9, 'a': 1} | list | tojson }}`, `["z", "a"]`},
		{"empty dictionary", `{{ {} | list | tojson }}`, `[]`},
		{"list unchanged", `{{ [3, 1] | list | tojson }}`, `[3, 1]`},
		{"unicode string", `{{ 'café' | list | tojson }}`, `["c", "a", "f", "é"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got, err := tmpl.Render(nil)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFromJSONFilter(t *testing.T) {
	for _, tc := range []struct {
		name    string
		source  string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:   "from_json alias",
			source: `{% set config = data | from_json %}{{ config.name }}:{{ config.value }}`,
			input:  `{"name":"test","value":42}`,
			want:   "test:42",
		},
		{
			name:   "large integer precision and type",
			source: `{{ (data | fromjson).id }}:{{ (data | fromjson).id is integer }}`,
			input:  `{"id":9007199254740993}`,
			want:   "9007199254740993:True",
		},
		{
			name:   "nested large integer with alias",
			source: `{{ (data | from_json)[0].id }}`,
			input:  `[{"id":9007199254740993}]`,
			want:   "9007199254740993",
		},
		{
			name:   "object key order",
			source: `{% for key in data | fromjson %}{{ key }};{% endfor %}`,
			input:  `{"upf":1,"amf":2}`,
			want:   "upf;amf;",
		},
		{
			name:   "nested object key order",
			source: `{% for key in (data | fromjson)[0] %}{{ key }};{% endfor %}`,
			input:  `[{"z":1,"a":2}]`,
			want:   "z;a;",
		},
		{
			name:   "float type preserved",
			source: `{{ (data | fromjson) is float }}`,
			input:  `1.0`,
			want:   "True",
		},
		{
			name:   "integer boundaries",
			source: `{{ data | fromjson | tojson }}`,
			input:  `[-9223372036854775808,9223372036854775807]`,
			want:   "[-9223372036854775808, 9223372036854775807]",
		},
		{
			name:    "integer above supported range rejected",
			source:  `{{ data | fromjson }}`,
			input:   `9223372036854775808`,
			wantErr: true,
		},
		{
			name:    "integer below supported range rejected",
			source:  `{{ data | fromjson }}`,
			input:   `-9223372036854775809`,
			wantErr: true,
		},
		{
			name:   "duplicate key keeps its first position and last value",
			source: `{% set config = data | fromjson %}{% for key in config %}{{ key }}={{ config[key] }};{% endfor %}`,
			input:  `{"z":1,"a":2,"z":3}`,
			want:   "z=3;a=2;",
		},
		{
			name:   "scalars and empty containers",
			source: `{{ data | fromjson | tojson }}`,
			input:  `[null,true,false,"text",{},[]]`,
			want:   `[null, true, false, "text", {}, []]`,
		},
		{
			name:    "numeric overflow is an error, not a string",
			source:  `{{ data | fromjson | tojson }}`,
			input:   `{"id":1e400}`,
			wantErr: true,
		},
		{
			name:    "trailing data rejected",
			source:  `{{ data | fromjson }}`,
			input:   `{} {}`,
			wantErr: true,
		},
		{
			name:    "malformed JSON rejected",
			source:  `{{ data | fromjson }}`,
			input:   `{"id":[1}`,
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got, err := tmpl.Render(map[string]any{"data": tc.input})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("render: got %q without error, want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUndefinedCallableErrorNamesExpression(t *testing.T) {
	tmpl, err := jinja.Compile(`{{ args.items() }}`)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	_, err = tmpl.Render(nil)
	if err == nil {
		t.Fatal("render: expected error")
	}

	const want = "args.items is not callable: Undefined"
	if err.Error() != want {
		t.Errorf("error: got %q, want %q", err, want)
	}
}

func TestNamespace(t *testing.T) {
	source := `{%- set ns = namespace(found=false) -%}
{%- for item in items -%}
{%- if item == "target" -%}
{%- set ns.found = true -%}
{%- endif -%}
{%- endfor -%}
{{ ns.found }}`

	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []any{"a", "target", "b"},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	result = strings.TrimSpace(result)
	if result != "True" {
		t.Errorf("expected 'True', got %q", result)
	}
}

func TestStringMethods(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{"strip", `{{ "  hello  ".strip() }}`, "hello"},
		{"split", `{{ "a,b,c".split(",") | join("-") }}`, "a-b-c"},
		{"startswith", `{{ "hello".startswith("hel") }}`, "True"},
		{"endswith", `{{ "hello".endswith("llo") }}`, "True"},
		{"unicode find", `{{ '東京NR'.find('NR') }}`, "2"},
		{"unicode empty count", `{{ '東京NR'.count('') }}`, "5"},
		{"negative bounds", `{{ '東京NR'.startswith('京', -3) }} {{ '東京NR'.endswith('京', 0, -2) }}`, "True True"},
		{"empty pattern beyond end", `{{ '東京'.find('', 3) }} {{ '東京'.count('', 3) }}`, "-1 0"},
		{"upper", `{{ "hello".upper() }}`, "HELLO"},
		{"lower", `{{ "HELLO".lower() }}`, "hello"},
		{"replace", `{{ "hello world".replace("world", "jinja") }}`, "hello jinja"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tt.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			result, err := tmpl.Render(nil)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if result != tt.want {
				t.Errorf("expected %q, got %q", tt.want, result)
			}
		})
	}
}

func TestDictMethods(t *testing.T) {
	source := `{%- for key, value in data.items() -%}{{ key }}={{ value }}{% if not loop.last %},{% endif %}{% endfor -%}`
	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	type key string
	for _, data := range []any{map[string]any{"z": 3, "a": 1, "b": 2}, map[key]int{"z": 3, "a": 1, "b": 2}} {
		got, err := tmpl.Render(map[string]any{"data": data})
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if want := "a=1,b=2,z=3"; got != want {
			t.Errorf("%T: got %q, want %q", data, got, want)
		}
	}
}

func TestNegativeListInsert(t *testing.T) {
	tmpl, err := jinja.Compile(`{% set a = [1,2,3] %}{% set _ = a.insert(-1,4) %}{% set _ = a.insert(-99,5) %}{{ a }}`)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	got, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if want := "[5, 1, 2, 4, 3]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestKeywordOrder(t *testing.T) {
	source := `{% macro m(x) %}{{ kwargs.keys()|join(',') }}{% endmacro %}{{ m(z=1, x=2, **{'a': 3, 'b': 4}) }}`
	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for range 50 {
		got, err := tmpl.Render(nil)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if want := "z,a,b"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func TestRenderValuesIsolatesAssignments(t *testing.T) {
	tmpl, err := jinja.Compile(`{{ name }}{% set name = 'changed' %}{% set local = true %}`)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	data := map[string]jinja.Value{"name": jinja.NewString("original")}
	for range 2 {
		got, err := tmpl.RenderValues(data)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if got != "original" || len(data) != 1 {
			t.Fatalf("got %q with data %v, want original with only name", got, data)
		}
	}
}

func TestCallableNamedDict(t *testing.T) {
	tmpl, err := jinja.Compile(`{{ dict(x='ok') }}`)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	fn := jinja.NewCallable("dict", func(args []jinja.Value, kwargs map[string]jinja.Value) (jinja.Value, error) {
		return kwargs["x"], nil
	})
	got, err := tmpl.RenderValues(map[string]jinja.Value{"dict": fn})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if got != "ok" {
		t.Errorf("got %q, want ok", got)
	}
}

func TestFromJSONWithDictItems(t *testing.T) {
	source := `{%- set func = tool['function'] -%}
{%- set args = func['arguments'] -%}
{%- if args is string -%}
  {%- set args = args | from_json -%}
{%- endif -%}
{%- for key, val in args.items() -%}{{ key }}={{ val }}{%- endfor -%}`

	tests := []struct {
		name      string
		arguments any
		want      string
	}{
		{
			name:      "json string",
			arguments: `{"location":"New York City, NY"}`,
			want:      "location=New York City, NY",
		},
		{
			name:      "map",
			arguments: map[string]any{"location": "New York City, NY"},
			want:      "location=New York City, NY",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}

			result, err := tmpl.Render(map[string]any{
				"tool": map[string]any{
					"function": map[string]any{
						"name":      "get_weather",
						"arguments": tt.arguments,
					},
				},
			})
			if err != nil {
				t.Fatalf("render: %v", err)
			}

			if result != tt.want {
				t.Errorf("result: got %q, want %q", result, tt.want)
			}
		})
	}
}

func TestNestedRangePreservesOuterLoop(t *testing.T) {
	source := `{%- for message in messages -%}
{%- if message['role'] == 'assistant' -%}
{%- set ep = namespace(idx=(loop.index0 - 1), done=false) -%}
{%- for _i in range(loop.index0) -%}
{%- if not ep.done and ep.idx >= 0 -%}
{%- set ep.done = true -%}
{%- endif -%}
{%- endfor -%}
{%- for tool in message['tool_calls'] -%}
{%- set args = tool['function']['arguments'] -%}
{%- if args is string -%}{%- set args = args | from_json -%}{%- endif -%}
{%- for key, val in args.items() -%}{{ key }}={{ val }}{%- endfor -%}
{%- endfor -%}
{%- endif -%}
{%- endfor -%}`

	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"messages": []map[string]any{
			{"role": "user", "content": "weather"},
			{
				"role": "assistant",
				"tool_calls": []map[string]any{
					{
						"function": map[string]any{
							"name":      "get_weather",
							"arguments": map[string]any{"location": "New York City, NY"},
						},
					},
				},
			},
			{"role": "tool", "content": `{"temperature":"72°F"}`},
		},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	const want = "location=New York City, NY"
	if result != want {
		t.Errorf("result: got %q, want %q", result, want)
	}
}

func TestInlineIf(t *testing.T) {
	source := `{{ "yes" if x else "no" }}`
	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	result, err := tmpl.Render(map[string]any{"x": true})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if result != "yes" {
		t.Errorf("expected 'yes', got %q", result)
	}
}

func TestIsTests(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{"is defined", `{{ "yes" if x is defined else "no" }}`, "yes"},
		{"is not defined", `{{ "yes" if y is not defined else "no" }}`, "yes"},
		{"is string", `{{ "yes" if x is string else "no" }}`, "yes"},
		{"is none", `{{ "yes" if n is none else "no" }}`, "yes"},
		{"is true", `{{ "yes" if t is true else "no" }}`, "yes"},
		{"is false", `{{ "yes" if f is false else "no" }}`, "yes"},
	}

	data := map[string]any{
		"x": "hello",
		"n": nil,
		"t": true,
		"f": false,
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tt.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			result, err := tmpl.Render(data)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if result != tt.want {
				t.Errorf("expected %q, got %q", tt.want, result)
			}
		})
	}
}

func TestWhitespaceControl(t *testing.T) {
	source := "A\n  {%- if true %}\nB\n  {%- endif %}\nC"
	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	if !strings.Contains(result, "A") && !strings.Contains(result, "B") && !strings.Contains(result, "C") {
		t.Errorf("whitespace control produced unexpected output: %q", result)
	}
}

func TestSlicing(t *testing.T) {
	source := `{{ items[::-1] | join(",") }}`
	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []any{"a", "b", "c"},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	if result != "c,b,a" {
		t.Errorf("expected 'c,b,a', got %q", result)
	}
}

func TestStringConcat(t *testing.T) {
	source := `{{ "Hello" ~ " " ~ "World" }}`
	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	result, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	if result != "Hello World" {
		t.Errorf("expected 'Hello World', got %q", result)
	}
}

func TestLoopVariables(t *testing.T) {
	source := `{%- for item in items -%}{{ loop.index0 }}:{{ item }} {% endfor -%}`
	tmpl, err := jinja.Compile(source)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	result, err := tmpl.Render(map[string]any{
		"items": []any{"x", "y", "z"},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	if result != "0:x 1:y 2:z " {
		t.Errorf("expected '0:x 1:y 2:z ', got %q", result)
	}
}

// =============================================================================
// Chat template render tests with simple messages
// =============================================================================

func TestRender_Qwen3_8B_SimpleChat(t *testing.T) {
	template := chatTemplates["Qwen3-8B-Q8_0"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "Hello!",
			},
		},
		"add_generation_prompt": true,
		"enable_thinking":       true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("Qwen3-8B output:\n%s", result)

	// Verify key structural elements.
	if !strings.Contains(result, "Hello!") {
		t.Error("output missing user message content")
	}
	if !strings.Contains(result, "user") {
		t.Error("output missing user role marker")
	}
	if !strings.Contains(result, "assistant") {
		t.Error("output missing assistant generation prompt")
	}
}

func TestRender_GPT_OSS_20B_SimpleChat(t *testing.T) {
	template := chatTemplates["gpt-oss-20b-Q8_0"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "Hello!",
			},
		},
		"add_generation_prompt": true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("gpt-oss-20b output:\n%s", result)

	if !strings.Contains(result, "Hello!") {
		t.Error("output missing user message content")
	}
}

func TestRender_Qwen35_35B_SimpleChat(t *testing.T) {
	template := chatTemplates["Qwen3.5-35B-A3B-Q8_0"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "Hello!",
			},
		},
		"add_generation_prompt": true,
		"enable_thinking":       true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("Qwen3.5-35B output:\n%s", result)

	if !strings.Contains(result, "Hello!") {
		t.Error("output missing user message content")
	}
}

// =============================================================================
// Tool calling template tests
// =============================================================================

func TestRender_Qwen3_8B_ToolCalling(t *testing.T) {
	template := chatTemplates["Qwen3-8B-Q8_0"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "What is the weather in London?",
			},
		},
		"tools": []any{
			map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        "get_weather",
					"description": "Get the current weather for a location",
					"parameters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"location": map[string]any{
								"type":        "string",
								"description": "The location to get weather for",
							},
						},
						"required": []any{"location"},
					},
				},
			},
		},
		"add_generation_prompt": true,
		"enable_thinking":       true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("Qwen3-8B tool calling output:\n%s", result)

	if !strings.Contains(result, "get_weather") {
		t.Error("output missing tool name")
	}
	if !strings.Contains(result, "London") {
		t.Error("output missing user message")
	}
}

func TestRender_GPT_OSS_20B_ToolCalling(t *testing.T) {
	template := chatTemplates["gpt-oss-20b-Q8_0"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "What is the weather in London?",
			},
		},
		"tools": []any{
			map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        "get_weather",
					"description": "Get the current weather for a location",
					"parameters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"location": map[string]any{
								"type":        "string",
								"description": "The location to get weather for",
							},
						},
						"required": []any{"location"},
					},
				},
			},
		},
		"add_generation_prompt": true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("gpt-oss-20b tool calling output:\n%s", result)

	if !strings.Contains(result, "get_weather") {
		t.Error("output missing tool name")
	}
}

func TestRender_Qwen35_35B_ToolCalling(t *testing.T) {
	template := chatTemplates["Qwen3.5-35B-A3B-Q8_0"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "What is the weather in London?",
			},
		},
		"tools": []any{
			map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        "get_weather",
					"description": "Get the current weather for a location",
					"parameters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"location": map[string]any{
								"type":        "string",
								"description": "The location to get weather for",
							},
						},
						"required": []any{"location"},
					},
				},
			},
		},
		"add_generation_prompt": true,
		"enable_thinking":       true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("Qwen3.5-35B tool calling output:\n%s", result)

	if !strings.Contains(result, "get_weather") {
		t.Error("output missing tool name")
	}
}

// =============================================================================
// Additional model template tests
// =============================================================================

func TestRender_Local_Gemma4_SimpleChat(t *testing.T) {
	template := chatTemplates["gemma-4-26B-A4B-it-UD-Q8_K_XL"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "Hello!",
			},
		},
		"add_generation_prompt": true,
		"enable_thinking":       true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("gemma-4 output:\n%s", result)

	if !strings.Contains(result, "Hello!") {
		t.Error("output missing user message content")
	}
	if !strings.Contains(result, "model") || !strings.Contains(result, "user") {
		t.Error("output missing role markers")
	}
}

func TestRender_Local_Ministral3_SimpleChat(t *testing.T) {
	template := chatTemplates["Ministral-3-14B-Instruct-2512-Q4_0"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "Hello!",
			},
		},
		"add_generation_prompt": true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("Ministral-3 output:\n%s", result)

	if !strings.Contains(result, "Hello!") {
		t.Error("output missing user message content")
	}
}

func TestRender_Local_RNJ1_SimpleChat(t *testing.T) {
	template := chatTemplates["rnj-1-instruct-Q6_K"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "Hello!",
			},
		},
		"add_generation_prompt": true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("rnj-1 output:\n%s", result)

	if !strings.Contains(result, "Hello!") {
		t.Error("output missing user message content")
	}
}

func TestRender_Local_LFM25_SimpleChat(t *testing.T) {
	template := chatTemplates["LFM2.5-VL-1.6B-Q8_0"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "Hello!",
			},
		},
		"add_generation_prompt": true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("LFM2.5-VL output:\n%s", result)

	if !strings.Contains(result, "Hello!") {
		t.Error("output missing user message content")
	}
}

func TestRender_Local_Gemma4_ToolCalling(t *testing.T) {
	template := chatTemplates["gemma-4-26B-A4B-it-UD-Q8_K_XL"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "What is the weather in London?",
			},
		},
		"tools": []any{
			map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        "get_weather",
					"description": "Get the current weather for a location",
					"parameters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"location": map[string]any{
								"type":        "string",
								"description": "The location to get weather for",
							},
						},
						"required": []any{"location"},
					},
				},
			},
		},
		"add_generation_prompt": true,
		"enable_thinking":       true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("gemma-4 tool calling output:\n%s", result)

	if !strings.Contains(result, "get_weather") {
		t.Error("output missing tool name")
	}
	if !strings.Contains(result, "London") {
		t.Error("output missing user message")
	}
}

// TestRender_Local_Gemma4_MultiTurnToolCall exercises the exact scenario that
// fails in gonja: multi-turn conversation with assistant tool_calls followed by
// tool responses. The template uses message.get('reasoning'), message.get('tool_calls'),
// message.get('content'), etc.
func TestRender_Local_Gemma4_MultiTurnToolCall(t *testing.T) {
	template := chatTemplates["gemma-4-26B-A4B-it-UD-Q8_K_XL"]

	tmpl, err := jinja.Compile(template)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := map[string]any{
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": "What is the weather in London?",
			},
			map[string]any{
				"role":    "assistant",
				"content": "",
				"tool_calls": []any{
					map[string]any{
						"id":   "call_1",
						"type": "function",
						"function": map[string]any{
							"name":      "get_weather",
							"arguments": `{"location": "London"}`,
						},
					},
				},
			},
			map[string]any{
				"role":         "tool",
				"tool_call_id": "call_1",
				"name":         "get_weather",
				"content":      `{"temperature": 15, "condition": "cloudy"}`,
			},
			map[string]any{
				"role":    "assistant",
				"content": "The weather in London is 15°C and cloudy.",
			},
			map[string]any{
				"role":    "user",
				"content": "What about Paris?",
			},
		},
		"tools": []any{
			map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        "get_weather",
					"description": "Get the current weather for a location",
					"parameters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"location": map[string]any{
								"type":        "string",
								"description": "The location to get weather for",
							},
						},
						"required": []any{"location"},
					},
				},
			},
		},
		"add_generation_prompt": true,
		"enable_thinking":       true,
	}

	result, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	t.Logf("gemma-4 multi-turn tool call output:\n%s", result)

	if !strings.Contains(result, "get_weather") {
		t.Error("output missing tool name")
	}
	if !strings.Contains(result, "London") {
		t.Error("output missing first user message")
	}
	if !strings.Contains(result, "Paris") {
		t.Error("output missing second user message")
	}
	if !strings.Contains(result, "tool_call") || !strings.Contains(result, "tool_response") {
		t.Error("output missing tool call/response markers")
	}
}

// TestDictGet verifies dict.get() works correctly — the exact method that
// fails in gonja with "unknown method 'get' for ”".
func TestDictGet(t *testing.T) {
	tests := []struct {
		name   string
		source string
		data   map[string]any
		want   string
	}{
		{
			name:   "get existing key",
			source: `{{ d.get('name') }}`,
			data:   map[string]any{"d": map[string]any{"name": "Alice"}},
			want:   "Alice",
		},
		{
			name:   "get missing key returns none",
			source: `{{ d.get('missing') }}`,
			data:   map[string]any{"d": map[string]any{"name": "Alice"}},
			want:   "None",
		},
		{
			name:   "get missing key with default",
			source: `{{ d.get('missing', 'fallback') }}`,
			data:   map[string]any{"d": map[string]any{"name": "Alice"}},
			want:   "fallback",
		},
		{
			name:   "get in or chain",
			source: `{{ d.get('a') or d.get('b') or 'none' }}`,
			data:   map[string]any{"d": map[string]any{"b": "found_b"}},
			want:   "found_b",
		},
		{
			name:   "get in if condition",
			source: `{% if d.get('tool_calls') %}yes{% else %}no{% endif %}`,
			data:   map[string]any{"d": map[string]any{"name": "Alice"}},
			want:   "no",
		},
		{
			name:   "get truthy check",
			source: `{% if d.get('tool_calls') %}yes{% else %}no{% endif %}`,
			data:   map[string]any{"d": map[string]any{"tool_calls": []any{"call1"}}},
			want:   "yes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tt.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			result, err := tmpl.Render(tt.data)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if result != tt.want {
				t.Errorf("expected %q, got %q", tt.want, result)
			}
		})
	}
}

func TestDefaultFilterBoolean(t *testing.T) {
	tests := []struct {
		name   string
		source string
		data   map[string]any
		want   string
	}{
		{name: "falsey value without boolean remains", source: `{{ value | default('fallback') }}`, data: map[string]any{"value": ""}},
		{name: "falsey value with positional boolean uses default", source: `{{ value | default('fallback', true) }}`, data: map[string]any{"value": ""}, want: "fallback"},
		{name: "truthy value with positional boolean remains", source: `{{ value | default('fallback', true) }}`, data: map[string]any{"value": "actual"}, want: "actual"},
		{name: "falsey value with keyword boolean uses default", source: `{{ value | default('fallback', boolean=true) }}`, data: map[string]any{"value": false}, want: "fallback"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tt.source)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}

			got, err := tmpl.Render(tt.data)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got != tt.want {
				t.Errorf("render: got %q, want %q", got, tt.want)
			}
		})
	}
}

// Beam's unmodified template comes from unsloth/Beam-1.0-501B-A23B-GGUF,
// revision 4cc80272381734e2b16b34c1af3362c7268a0ebc, chat_template.jinja.
// TestRequestsAgainstTemplates also compares it against Python Jinja2 for
// every captured request, including the Beam-specific tool round trip.
func TestRender_Beam_ToolRoundTrip(t *testing.T) {
	tmpl, err := jinja.Compile(chatTemplates["Beam-1.0-501B-A23B"])
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	data := buildRenderData(loadRequests(t)["kronk-req-beam"])
	data["allow_missing_thinking"] = false
	got, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	for _, fragment := range []string{
		"<|channel|>analysis<|message|>I can write the note and inspect the directory in parallel.<|end|>",
		"<|start|>assistant to=write_note<|channel|>analysis <|constrain|>xml<|message|>",
		"<rfl:parameter name=\"count\">\n3\n</rfl:parameter>",
		"<rfl:parameter name=\"options\">\n{\"active\": true, \"labels\": [\"café\", \"draft\"]}\n</rfl:parameter>",
		"<rfl:parameter name=\"text\">\n  café & <tag> literal \\n\nnext line  \n</rfl:parameter>",
		"<|end|><|start|>assistant to=bash<|channel|>analysis <|constrain|>xml<|message|>",
		"<rfl:parameter name=\"command\">\npwd\n</rfl:parameter><|call|>",
		"<|start|>write_note to=assistant<|channel|>analysis<|message|>Note saved.<|end|>",
		"<|start|>bash to=assistant<|channel|>analysis<|message|>/workspace<|end|>",
	} {
		if !strings.Contains(got, fragment) {
			t.Errorf("output missing %q", fragment)
		}
	}
	if !strings.HasSuffix(got, "<|start|>assistant") {
		t.Errorf("output missing assistant generation prefix: %q", got)
	}
}

func TestRender_Beam_ReasoningOptions(t *testing.T) {
	tmpl, err := jinja.Compile(chatTemplates["Beam-1.0-501B-A23B"])
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	for _, tc := range []struct {
		name    string
		kwargs  map[string]any
		want    string
		wantErr string
	}{
		{name: "default", want: "Reasoning effort: 512\n\n"},
		{name: "null", kwargs: map[string]any{"reasoning_effort": nil}, want: "Reasoning effort: 512\n\n"},
		{name: "minimal", kwargs: map[string]any{"reasoning_effort": "minimal"}, want: "Reasoning effort: 8\n\n"},
		{name: "low", kwargs: map[string]any{"reasoning_effort": "low"}, want: "Reasoning effort: 32\n\n"},
		{name: "medium", kwargs: map[string]any{"reasoning_effort": "medium"}, want: "Reasoning effort: 64\n\n"},
		{name: "high", kwargs: map[string]any{"reasoning_effort": "high"}, want: "Reasoning effort: 128\n\n"},
		{name: "xhigh", kwargs: map[string]any{"reasoning_effort": "xhigh"}, want: "Reasoning effort: 256\n\n"},
		{name: "max", kwargs: map[string]any{"reasoning_effort": "max"}, want: "Reasoning effort: 512\n\n"},
		{name: "integer", kwargs: map[string]any{"reasoning_effort": 17}, want: "Reasoning effort: 17\n\n"},
		{name: "invalid-none", kwargs: map[string]any{"reasoning_effort": "none"}, wantErr: "reasoning_effort must be an int or one of:"},
		{name: "missing-history-reasoning", kwargs: map[string]any{
			"allow_missing_thinking": false,
			"messages":               []any{map[string]any{"role": "assistant", "content": "Answer."}},
		}, wantErr: "is missing its reasoning"},
		{name: "preserved-history-reasoning", kwargs: map[string]any{
			"allow_missing_thinking": false,
			"messages":               []any{map[string]any{"role": "assistant", "content": "Answer.", "reasoning_content": "Thought."}},
		}, want: "<|channel|>analysis<|message|>Thought.<|end|>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := map[string]any{
				"messages":              []any{map[string]any{"role": "user", "content": "Hello."}},
				"add_generation_prompt": true,
			}
			maps.Copy(data, tc.kwargs)
			got, err := tmpl.Render(data)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("render: got %v, want error containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if !strings.Contains(got, tc.want) {
				t.Errorf("output missing %q: %q", tc.want, got)
			}
		})
	}
}

func TestRender_Beam_BuiltinBash(t *testing.T) {
	tmpl, err := jinja.Compile(chatTemplates["Beam-1.0-501B-A23B"])
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for _, tc := range []struct {
		name        string
		command     map[string]any
		wantBuiltin bool
	}{
		{"unconstrained", map[string]any{"type": "string"}, true},
		{"constrained", map[string]any{"type": "string", "enum": []any{"pwd"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tmpl.Render(map[string]any{
				"messages":              []any{map[string]any{"role": "user", "content": "Check the directory."}},
				"add_generation_prompt": true,
				"tools": []any{map[string]any{"type": "function", "function": map[string]any{
					"name": "bash", "description": "Custom shell description.",
					"parameters": map[string]any{"type": "object", "properties": map[string]any{"command": tc.command}},
				}}},
			})
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			system, rest, ok := strings.Cut(got, "<|end|>")
			if !ok {
				t.Fatal("output missing system message terminator")
			}
			if inSystem := strings.Contains(system, "type bash ="); inSystem != tc.wantBuiltin {
				t.Errorf("bash in system: got %v, want %v", inSystem, tc.wantBuiltin)
			}
			if inDeveloper := strings.Contains(rest, "type bash ="); inDeveloper == tc.wantBuiltin {
				t.Errorf("bash in developer: got %v, want %v", inDeveloper, !tc.wantBuiltin)
			}
			if tc.wantBuiltin && !strings.Contains(system, "Execute a bash command.") {
				t.Error("builtin bash missing trained description")
			}
			if !tc.wantBuiltin && !strings.Contains(rest, "Custom shell description.") {
				t.Error("constrained bash missing supplied description")
			}
		})
	}
}

// TestDeepSeekV41Primitives covers the Jinja operations used by the upstream
// template without coupling their regression coverage to its full prompt.
func TestDeepSeekV41Primitives(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"copy mapping", `{% set a = {'x': 1} %}{% set b = dict(a, x=2) %}{{ a.x }} {{ b.x }}`, "1 2", false},
		{"dynamic keyword", `{% set key = 'x' %}{{ dict({'a': 1}, **{key: 2}).x }}`, "2", false},
		{"macro keyword", `{% macro show(x) %}{{ x }}{% endmacro %}{{ show(**{'x': 3}) }}`, "3", false},
		{"filter keyword", `{{ ['a', 'b'] | join(**{'d': '-'}) }}`, "a-b", false},
		{"invalid expansion", `{{ dict(**[]) }}`, "", true},
		{"duplicate expansion", `{{ dict(x=1, **{'x': 2}) }}`, "", true},
		{"invalid copy", `{{ dict(1) }}`, "", true},
		{"too many copies", `{{ dict({}, {}) }}`, "", true},
		{"stable attribute sort", `{{ [{'n': 2, 's': 'a'}, {'n': 1, 's': 'b'}, {'n': 2, 's': 'c'}] | sort(attribute='n') | join(attribute='s') }}`, "bac", false},
		{"reverse attribute sort", `{{ [{'n': 1, 's': 'a'}, {'n': 2, 's': 'b'}] | sort(attribute='n', reverse=true) | join(attribute='s') }}`, "ba", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := jinja.Compile(tt.input)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			got, err := tmpl.Render(nil)
			if (err != nil) != tt.wantErr {
				t.Fatalf("render: got error %v, want error %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRender_KimiK3LlamaCpp(t *testing.T) {
	tmpl, err := jinja.Compile(chatTemplates["Kimi-K31"])
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for _, tt := range []struct {
		name, effort string
		kwargs       map[string]any
		thinking     bool
		wantErr      bool
	}{
		{name: "defaults", thinking: true, effort: "max"},
		{name: "disabled", kwargs: map[string]any{"thinking": false}},
		{name: "low", kwargs: map[string]any{"thinking_effort": "low"}, thinking: true, effort: "low"},
		{name: "high", kwargs: map[string]any{"thinking_effort": "high"}, thinking: true, effort: "high"},
		{name: "max", kwargs: map[string]any{"thinking_effort": "max"}, thinking: true, effort: "max"},
		{name: "public aliases are not native controls", kwargs: map[string]any{"enable_thinking": false, "reasoning_effort": "low"}, thinking: true, effort: "max"},
		{name: "unsupported effort", kwargs: map[string]any{"thinking_effort": "medium"}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data := map[string]any{
				"messages":              []map[string]any{{"role": "user", "content": "hello"}},
				"add_generation_prompt": true,
			}
			maps.Copy(data, tt.kwargs)
			got, err := tmpl.Render(data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("render: got error %v, want error %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			tag := "response"
			if tt.thinking {
				tag = "think"
			}
			if want := "<|open|>" + tag + "<|sep|>"; !strings.HasSuffix(got, want) {
				t.Errorf("generation prefix: got %q, want suffix %q", got, want)
			}
			if tt.thinking && !strings.Contains(got, "thinking_effort="+tt.effort+"`") {
				t.Errorf("thinking effort: got %q, want %q", got, tt.effort)
			}
			if !tt.thinking && strings.Contains(got, `type="thinking-effort"`) {
				t.Errorf("disabled thinking: got effort instruction in %q", got)
			}
		})
	}

	t.Run("tool message", func(t *testing.T) {
		got, err := tmpl.Render(map[string]any{
			"thinking": false, "add_generation_prompt": false,
			"messages": []map[string]any{{"role": "assistant", "content": "", "tool_calls": []map[string]any{{
				"function": map[string]any{"name": "ping", "arguments": map[string]any{"text": "hello"}},
			}}}},
		})
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		want := `<|open|>message role="assistant"<|sep|><|open|>response<|sep|><|close|>response<|sep|><|open|>tools<|sep|><|open|>call tool="ping" index="1"<|sep|><|open|>argument key="text" type="string"<|sep|>hello<|close|>argument<|sep|><|close|>call<|sep|><|close|>tools<|sep|><|close|>message<|sep|><|end_of_msg|>`
		if got != want {
			t.Errorf("tool message: got %q, want %q", got, want)
		}
	})
}

// The unmodified template is tokenizer.chat_template from
// ggml-org/Inkling-2-Mini-GGUF/Inkling-2-Mini-Q8_0.gguf. The template SHA-256 is
// 53a9035f3255945704b5857657cfb00c1165090c0641c4f782a0cbf268cc16dc.
// TestRequestsAgainstTemplates also compares it against Python Jinja2.
func TestRender_Inkling2_ToolRoundTrip(t *testing.T) {
	tmpl, err := jinja.Compile(chatTemplates["Inkling-2-Mini"])
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	req := loadRequests(t)["kronk-req-inkling"]
	data := buildRenderData(req)
	data["reasoning_effort"] = 0.37
	got, err := tmpl.Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, fragment := range []string{
		`<|message_system|>tool_declare<|content_xml|>[{"description":"Analyze a note.","name":"analyze","parameters":{"properties":{"count":{"type":"integer"},"options":{"type":"object"},"text":{"type":"string"}},"type":"object"},"type":"function"},`,
		`<|message_system|><|content_text|>Keep the original argument values.<|end_message|><|message_system|><|content_text|>Thinking effort level: 0.37<|end_message|><|message_user|>`,
		`<|message_model|><|content_thinking|>I can run both tools.<|end_message|><|message_model|>analyze<|content_invoke_tool_json|>{"name":"analyze","args":{"count":9007199254740993,"options":{"a":[2,1],"z":true},"text":"café & <tag>\nnext line"}}<|end_message|>`,
		`<|message_model|>lookup<|content_invoke_tool_json|>{"name":"lookup","args":{"id":17}}<|end_message|><|content_model_end_sampling|><|message_tool|>lookup<|content_text|>Ready.<|end_message|><|message_tool|>analyze<|content_text|>Analysis complete.<|end_message|>`,
	} {
		if !strings.Contains(got, fragment) {
			t.Errorf("output missing %q", fragment)
		}
	}
	if want := `<|message_model|>reporter<|content_text|>Both finished.<|end_message|><|content_model_end_sampling|>`; !strings.HasSuffix(got, want) {
		t.Errorf("ending: got %q, want suffix %q", got, want)
	}
}

func TestRender_Inkling2_ReasoningEffort(t *testing.T) {
	tmpl, err := jinja.Compile(chatTemplates["Inkling-2-Mini"])
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for _, tt := range []struct {
		name    string
		kwargs  map[string]any
		want    string
		wantErr string
	}{
		{name: "default", want: "0.9"},
		{name: "null", kwargs: map[string]any{"reasoning_effort": nil}, want: "0.9"},
		{name: "none", kwargs: map[string]any{"reasoning_effort": "none"}, want: "0"},
		{name: "minimal", kwargs: map[string]any{"reasoning_effort": "minimal"}, want: "0.1"},
		{name: "low", kwargs: map[string]any{"reasoning_effort": "low"}, want: "0.2"},
		{name: "medium", kwargs: map[string]any{"reasoning_effort": "medium"}, want: "0.7"},
		{name: "high with whitespace", kwargs: map[string]any{"reasoning_effort": " high "}, want: "0.9"},
		{name: "xhigh", kwargs: map[string]any{"reasoning_effort": "xhigh"}, want: "0.99"},
		{name: "max", kwargs: map[string]any{"reasoning_effort": "max"}, want: "0.99"},
		{name: "numeric zero", kwargs: map[string]any{"reasoning_effort": 0.0}, want: "0"},
		{name: "numeric upper bound", kwargs: map[string]any{"reasoning_effort": 0.99}, want: "0.99"},
		{name: "below lower bound", kwargs: map[string]any{"reasoning_effort": -0.01}, wantErr: "reasoning_effort must be in [0.0, 0.99]"},
		{name: "above upper bound", kwargs: map[string]any{"reasoning_effort": 1.0}, wantErr: "reasoning_effort must be in [0.0, 0.99]"},
		{name: "unknown", kwargs: map[string]any{"reasoning_effort": "extreme"}, wantErr: "Unknown reasoning_effort: extreme"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data := map[string]any{
				"messages": []map[string]any{
					{"role": "system", "content": "System."},
					{"role": "user", "content": "Hello."},
				},
				"add_generation_prompt": true,
			}
			maps.Copy(data, tt.kwargs)
			// Reusing the compiled template must not retain effort_emitted.
			for range 2 {
				got, err := tmpl.Render(data)
				if tt.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
						t.Fatalf("render: got %v, want error containing %q", err, tt.wantErr)
					}
					continue
				}
				if err != nil {
					t.Fatalf("render: %v", err)
				}
				want := "<|message_system|><|content_text|>System.<|end_message|><|message_system|><|content_text|>Thinking effort level: " + tt.want + "<|end_message|><|message_user|><|content_text|>Hello.<|end_message|>"
				if got != want {
					t.Errorf("output: got %q, want %q", got, want)
				}
			}
		})
	}
}

func TestRender_Inkling2_Media(t *testing.T) {
	tmpl, err := jinja.Compile(chatTemplates["Inkling-2-Mini"])
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for _, tt := range []struct {
		name, role, part string
		wantErr          string
	}{
		{name: "user image", role: "user", part: "image_url"},
		{name: "tool image", role: "tool", part: "input_image"},
		{name: "assistant image", role: "assistant", part: "image", wantErr: "Image content is only supported for user and tool messages"},
		{name: "audio", role: "user", part: "input_audio", wantErr: "Inkling 2 does not accept audio input"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tmpl.Render(map[string]any{
				"reasoning_effort": "none",
				"messages": []map[string]any{{"role": tt.role, "content": []any{
					map[string]any{"type": "text", "text": "Before."},
					map[string]any{"type": tt.part},
					map[string]any{"type": "input_text", "text": "After."},
				}}},
			})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("render: got %v, want error containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			role := "<|message_" + tt.role + "|>"
			want := "<|message_system|><|content_text|>Thinking effort level: 0<|end_message|>" +
				role + "<|content_text|>Before.<|end_message|>" +
				role + "<|content_image|><|unused_200054|><|end_message|>" +
				role + "<|content_text|>After.<|end_message|>"
			if got != want {
				t.Errorf("output: got %q, want %q", got, want)
			}
		})
	}
}

func TestRegression(t *testing.T) {
	for name, content := range chatTemplates {
		t.Run(name, func(t *testing.T) {
			_, err := jinja.Compile(content)
			if err != nil {
				t.Fatalf("compile - %v", err)
			}
		})
	}
}

var chatTemplates map[string]string

func init() {
	files, err := filepath.Glob("testdata/templates/*.jinja")
	if err != nil {
		panic(fmt.Sprintf("error: can't read testdata/templates - %v", err))
	}

	chatTemplates = make(map[string]string)
	suffixLen := len(".jinja")

	for _, fileName := range files {
		data, err := os.ReadFile(fileName)
		if err != nil {
			panic(fmt.Sprintf("error: %q - read: %v", fileName, err))
		}

		name := filepath.Base(fileName)
		name = name[:len(name)-suffixLen]
		chatTemplates[name] = string(data)
	}
}
