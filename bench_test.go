package jinja_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/ardanlabs/jinja"
)

// =============================================================================
// Simple benchmarks – basic variable substitution
// =============================================================================

func BenchmarkCompile_Simple(b *testing.B) {
	const source = "Hello {{ name }}!"
	for b.Loop() {
		if _, err := jinja.Compile(source); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRender_Simple(b *testing.B) {
	tmpl, err := jinja.Compile("Hello {{ name }}!")
	if err != nil {
		b.Fatal(err)
	}

	data := map[string]any{"name": "World"}

	b.ResetTimer()
	for b.Loop() {
		if _, err := tmpl.Render(data); err != nil {
			b.Fatal(err)
		}
	}
}

// =============================================================================
// Unique benchmarks measure the filter without converting or printing the list.
// =============================================================================

func BenchmarkRender_Unique(b *testing.B) {
	const size = 1024
	distinct := make([]string, size)
	repeated := make([]string, size)
	mixed := make([]any, size)
	rows := make([]map[string]any, size)
	for i := range size {
		distinct[i] = "key" + strconv.Itoa(i)
		repeated[i] = distinct[i%8]
		mixed[i] = i / 2
		if i%2 == 1 {
			mixed[i] = float64(i / 2)
		}
		rows[i] = map[string]any{"id": i % 256}
	}
	for _, tc := range []struct {
		name   string
		items  any
		source string
		want   string
	}{
		{"small", []string{"IMS", "ims", "iot", "Internet"}, `{{ items|unique|length }}`, "3"},
		{"distinct", distinct, `{{ items|unique|length }}`, "1024"},
		{"repeated", repeated, `{{ items|unique|length }}`, "8"},
		{"mixedNumbers", mixed, `{{ items|unique|length }}`, "512"},
		{"attribute", rows, `{{ items|unique(attribute='id')|length }}`, "256"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				b.Fatal(err)
			}
			data := map[string]jinja.Value{"items": jinja.FromGoValue(tc.items)}
			for b.Loop() {
				got, err := tmpl.RenderValues(data)
				if err != nil {
					b.Fatal(err)
				}
				if got != tc.want {
					b.Fatalf("unique count: got %q, want %q", got, tc.want)
				}
			}
		})
	}
}

// =============================================================================
// Loop benchmarks use pre-converted input to isolate iteration costs.
// =============================================================================

func BenchmarkRender_Loop(b *testing.B) {
	items := make([]int, 100)
	for i := range items {
		items[i] = i
	}
	data := map[string]jinja.Value{"items": jinja.FromGoValue(items)}
	for _, tc := range []struct {
		name   string
		source string
	}{
		{"plain", `{% for x in items %}{{ x }}{% endfor %}`},
		{"metadata", `{% for x in items %}{{ loop.index }}:{{ x }}{% if not loop.last %},{% endif %}{% endfor %}`},
		{"filtered", `{% for x in items if x is odd %}{{ x }}{% endfor %}`},
		{"cycle", `{% for x in items %}{{ loop.cycle('a', 'b') }}{% endfor %}`},
	} {
		b.Run(tc.name, func(b *testing.B) {
			tmpl, err := jinja.Compile(tc.source)
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				if _, err := tmpl.RenderValues(data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// =============================================================================
// Long messages exercise the string checks used by Qwen chat templates.

func BenchmarkRender_LongMessage(b *testing.B) {
	data := map[string]any{"content": strings.Repeat("x", 64<<10)}
	for _, method := range []string{"startswith", "endswith", "find", "count"} {
		b.Run(method, func(b *testing.B) {
			tmpl, err := jinja.Compile("{{ content." + method + "('<tool_response>') }}")
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				if _, err := tmpl.Render(data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// =============================================================================
// Chat template benchmarks – Qwen3 with tool calling (real-world)
// =============================================================================

var chatBenchData = map[string]any{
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

func BenchmarkCompile_Qwen3(b *testing.B) {
	source := chatTemplates["Qwen3-8B-Q8_0"]
	for b.Loop() {
		if _, err := jinja.Compile(source); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRender_Qwen3(b *testing.B) {
	tmpl, err := jinja.Compile(chatTemplates["Qwen3-8B-Q8_0"])
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		if _, err := tmpl.Render(chatBenchData); err != nil {
			b.Fatal(err)
		}
	}
}

// =============================================================================
// Chat template benchmarks – Qwen3.6 (hybrid model used by kronk benchmarks)
// =============================================================================

func BenchmarkCompile_Qwen36(b *testing.B) {
	source := chatTemplates["Qwen3.6-35B-A3B-UD-Q4_K_M"]
	for b.Loop() {
		if _, err := jinja.Compile(source); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRender_Qwen36(b *testing.B) {
	tmpl, err := jinja.Compile(chatTemplates["Qwen3.6-35B-A3B-UD-Q4_K_M"])
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		if _, err := tmpl.Render(chatBenchData); err != nil {
			b.Fatal(err)
		}
	}
}

// =============================================================================
// Complex template benchmarks – Gemma4 multi-turn tool calling (heaviest)
// =============================================================================

var gemmaMultiTurnData = map[string]any{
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

func BenchmarkCompile_Gemma4(b *testing.B) {
	source := chatTemplates["gemma-4-26B-A4B-it-UD-Q8_K_XL"]
	for b.Loop() {
		if _, err := jinja.Compile(source); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRender_Gemma4(b *testing.B) {
	tmpl, err := jinja.Compile(chatTemplates["gemma-4-26B-A4B-it-UD-Q8_K_XL"])
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		if _, err := tmpl.Render(gemmaMultiTurnData); err != nil {
			b.Fatal(err)
		}
	}
}
