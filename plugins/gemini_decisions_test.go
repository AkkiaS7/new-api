package plugins_test

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/pkg/jsplugin"
	builtinplugins "github.com/QuantumNous/new-api/plugins"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadGeminiDecisionsPlugin(t *testing.T) *jsplugin.LoadedPlugin {
	t.Helper()
	source, err := builtinplugins.Source("gemini-decisions")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "gemini-decisions"})
	require.NoError(t, err)
	return plugin
}

// The request AkkiaBot's anti-spam classifier sends.
func geminiDecisionRequest() map[string]any {
	return map[string]any{
		"model": "gemini-decision-2",
		"input": "加群领取免费福利，私聊我",
		"questions": map[string]any{
			"spam_category": map[string]any{
				"type":         "choice",
				"instructions": "Classify the message.",
				"criteria": map[string]any{
					"ad":       "Advertising.",
					"gambling": "Gambling.",
					"fraud":    "Fraud.",
					"other":    "Other spam.",
					"none":     "Not spam.",
				},
			},
		},
	}
}

func TestGeminiDecisionsRoutesAndChannel(t *testing.T) {
	generation := jsplugin.DefaultRegistry.Generation()
	require.NotNil(t, generation)
	_, active := generation.Get("gemini-decisions")
	require.True(t, active, "factory plugin was excluded from the active generation")

	for _, tc := range []struct {
		path   string
		pinned bool
	}{
		{"/v1beta/decisions", false},
		{"/gemini-decisions/v1beta/decisions", true},
	} {
		binding, found := generation.LookupDeclaredRoute("POST", tc.path)
		require.True(t, found, tc.path)
		assert.Equal(t, "gemini-decisions", binding.Plugin.Meta.Key, tc.path)
		assert.Equal(t, jsplugin.RouteTypeSubmit, binding.Route.Type, tc.path)
		assert.Equal(t, "decided", binding.Route.Render, tc.path)
		assert.Equal(t, tc.pinned, binding.Pinned, tc.path)
		require.NotNil(t, binding.Route.RetainResult, tc.path)
		assert.False(t, *binding.Route.RetainResult, tc.path)
		assert.Equal(t, "structured", string(binding.Route.UpstreamError), tc.path)
	}

	// Gemini channels serve both the Veo plugin and this one, each for its own models.
	var keys []string
	for _, plugin := range generation.PluginsByChannelType(24) {
		keys = append(keys, plugin.Meta.Key)
	}
	assert.ElementsMatch(t, []string{"gemini-decisions", "google"}, keys)
}

func TestGeminiDecisionsRequests(t *testing.T) {
	plugin := loadGeminiDecisionsPlugin(t)

	decode := func(t *testing.T, body map[string]any) (map[string]any, error) {
		t.Helper()
		value, err := plugin.Engine.CallMember(t.Context(), "native", "decisions", map[string]any{
			"body": map[string]any{"kind": "json", "value": body},
		})
		if err != nil {
			return nil, err
		}
		return decodePluginValue(t, value), nil
	}

	t.Run("decodes text and builds vendor and gateway requests", func(t *testing.T) {
		body := geminiDecisionRequest()
		body["model"] = "decision-alias"
		intent, err := decode(t, body)
		require.NoError(t, err)
		assert.Equal(t, "submit", intent["kind"])
		assert.Equal(t, "decision-alias", intent["model"])
		assert.Equal(t, "decisions", intent["action"])

		for _, tc := range []struct {
			name     string
			baseURL  string
			upstream string
			url      string
			headers  map[string]any
		}{
			{"vendor", "https://generativelanguage.googleapis.com", "vendor", "https://generativelanguage.googleapis.com/v1beta/decisions",
				map[string]any{"x-goog-api-key": "channel-key", "Content-Type": "application/json", "Accept": "application/json"}},
			{"vendor with v1beta base", "https://proxy.example/v1beta/", "vendor", "https://proxy.example/v1beta/decisions",
				map[string]any{"x-goog-api-key": "channel-key", "Content-Type": "application/json", "Accept": "application/json"}},
			{"new_api gateway", "https://gateway.example", "new_api", "https://gateway.example/gemini-decisions/v1beta/decisions",
				map[string]any{"Authorization": "Bearer channel-key", "Content-Type": "application/json", "Accept": "application/json"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
					"requestBody":   body,
					"model":         "decision-alias",
					"upstreamModel": "gemini-decision-2",
					"action":        "decisions",
					"baseUrl":       tc.baseURL,
					"apiKey":        "channel-key",
					"upstream":      map[string]any{"kind": tc.upstream},
				})
				require.NoError(t, err)
				sent := decodePluginValue(t, value)
				assert.Equal(t, tc.url, sent["url"])
				assert.Equal(t, "POST", sent["method"])
				assert.Equal(t, tc.headers, sent["headers"])
				sentBody := sent["body"].(map[string]any)
				assert.Equal(t, "gemini-decision-2", sentBody["model"])
				assert.Equal(t, body["input"], sentBody["input"])
				assert.Equal(t, decodePluginValue(t, body["questions"]), sentBody["questions"])
			})
		}

		_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"requestBody": body, "model": "decision-alias", "upstreamModel": "gemini-2.5-flash",
			"baseUrl": "https://generativelanguage.googleapis.com", "apiKey": "channel-key",
		})
		require.ErrorContains(t, err, "unsupported Gemini Decisions model")
	})

	t.Run("accepts only text input", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			mutate  func(map[string]any)
			wantErr string
		}{
			{"text block list", func(b map[string]any) {
				b["input"] = []any{map[string]any{"type": "text", "text": "hello "}, map[string]any{"type": "text", "text": "world"}}
			}, ""},
			{"single text block", func(b map[string]any) { b["input"] = map[string]any{"type": "text", "text": "hello"} }, ""},
			{"empty string", func(b map[string]any) { b["input"] = "" }, "input cannot be empty"},
			{"empty block list", func(b map[string]any) { b["input"] = []any{} }, "input cannot be empty"},
			{"inline image", func(b map[string]any) {
				b["input"] = []any{map[string]any{"type": "image", "data": "AA==", "mime_type": "image/png"}}
			}, "input[0].type must be text"},
			{"Files API document", func(b map[string]any) {
				b["input"] = map[string]any{"type": "document", "uri": "https://generativelanguage.googleapis.com/v1beta/files/abc", "mime_type": "application/pdf"}
			}, "input.type must be text"},
			{"external video URL", func(b map[string]any) {
				b["input"] = []any{map[string]any{"type": "text", "text": "see"}, map[string]any{"type": "video", "uri": "https://www.youtube.com/watch?v=x"}}
			}, "input[1].type must be text"},
			{"uri on a text block", func(b map[string]any) {
				b["input"] = map[string]any{"type": "text", "text": "x", "uri": "https://example.com/a"}
			}, "input.uri is not supported"},
			{"file_uri on a text block", func(b map[string]any) {
				b["input"] = []any{map[string]any{"type": "text", "text": "x", "file_uri": "files/abc"}}
			}, "input[0].file_uri is not supported"},
			{"media in instructions", func(b map[string]any) {
				b["questions"].(map[string]any)["spam_category"].(map[string]any)["instructions"] = map[string]any{"type": "image", "uri": "https://example.com/a.png", "mime_type": "image/png"}
			}, "questions.spam_category.instructions.type must be text"},
			{"unknown top-level field", func(b map[string]any) { b["stream"] = true }, "request.stream is not supported"},
			{"no questions", func(b map[string]any) { b["questions"] = map[string]any{} }, "between 1 and 1000"},
			{"one choice option", func(b map[string]any) {
				b["questions"].(map[string]any)["spam_category"].(map[string]any)["criteria"] = map[string]any{"none": "Not spam."}
			}, "between 2 and 255 options"},
			{"bad question key", func(b map[string]any) {
				b["questions"] = map[string]any{"spam category": map[string]any{"type": "noul", "instructions": "Spam?"}}
			}, "question keys must be"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				body := geminiDecisionRequest()
				tc.mutate(body)
				_, err := decode(t, body)
				if tc.wantErr == "" {
					require.NoError(t, err)
					return
				}
				require.ErrorContains(t, err, tc.wantErr)
			})
		}
	})
}

func TestGeminiDecisionsBilling(t *testing.T) {
	plugin := loadGeminiDecisionsPlugin(t)
	schema, _ := plugin.Meta.UsageForModel("gemini-decision-2")
	require.Len(t, schema, 1)
	assert.Equal(t, "token", schema["input_tokens"].Unit)

	reserve := func(t *testing.T, body map[string]any, purpose string) any {
		t.Helper()
		value, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{
			"requestBody": body, "model": "gemini-decision-2", "upstreamModel": "gemini-decision-2", "action": "decisions", "usagePurpose": purpose,
		})
		require.NoError(t, err)
		return value
	}

	t.Run("reserves the UTF-8 request size plus a margin per question", func(t *testing.T) {
		body := geminiDecisionRequest()
		reserved := decodePluginValue(t, reserve(t, body, "facts"))["input_tokens"].(float64)
		// The serialized input and questions plus 512 and 128 per question,
		// far below the 262144-token context window.
		assert.Greater(t, reserved, float64(640))
		assert.Less(t, reserved, float64(1200))

		// Three-byte Chinese characters count three times.
		longer := geminiDecisionRequest()
		longer["input"] = longer["input"].(string) + strings.Repeat("垃", 100)
		assert.Equal(t, reserved+300, decodePluginValue(t, reserve(t, longer, "facts"))["input_tokens"].(float64))

		huge := geminiDecisionRequest()
		huge["input"] = strings.Repeat("a", 300000)
		assert.Equal(t, float64(262144), decodePluginValue(t, reserve(t, huge, "facts"))["input_tokens"].(float64))

		assert.Nil(t, reserve(t, body, "billing_ratios"))
	})

	reply := map[string]any{
		"answers": map[string]any{
			"spam_category": map[string]any{
				"type":   "choice",
				"choice": "ad",
				"probabilities": map[string]any{
					"ad": 0.91, "gambling": 0.02, "fraud": 0.04, "other": 0.02, "none": 0.01,
				},
				"confidence": 0.91,
			},
		},
		"usage": map[string]any{
			"total_input_tokens":       223,
			"input_tokens_by_modality": []any{map[string]any{"modality": "text", "tokens": 223}},
			"total_output_tokens":      0,
			"total_tokens":             223,
		},
		"prompt_feedback": map[string]any{"block_reason": "BLOCK_REASON_UNSPECIFIED"},
	}

	t.Run("completes immediately and passes the reply through", func(t *testing.T) {
		parsed, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse",
			map[string]any{"requestBody": geminiDecisionRequest(), "upstreamModel": "gemini-decision-2", "action": "decisions", "publicTaskId": "task_1"},
			map[string]any{"statusCode": 200, "body": reply},
		)
		require.NoError(t, err)
		result := decodePluginValue(t, parsed)
		assert.Equal(t, "task_1", result["taskId"])
		assert.Equal(t, map[string]any{"status": "SUCCESS", "progress": "100%"}, result["immediate"])

		rendered, err := plugin.Engine.CallMember(t.Context(), "native", "decided", map[string]any{}, map[string]any{"task_id": "task_1", "status": "SUCCESS", "data": reply})
		require.NoError(t, err)
		assert.Equal(t, decodePluginValue(t, reply), decodePluginValue(t, rendered))

		_, err = plugin.Engine.Call(t.Context(), "parseSubmitResponse",
			map[string]any{"publicTaskId": "task_1"}, map[string]any{"statusCode": 200, "body": "not json"},
		)
		require.ErrorContains(t, err, "not a JSON object")
	})

	t.Run("settles on total_input_tokens and keeps the reservation otherwise", func(t *testing.T) {
		settle := func(body any) (any, error) {
			return plugin.Engine.Call(t.Context(), "extractUsageOnComplete",
				map[string]any{"upstreamModel": "gemini-decision-2", "action": "decisions"}, map[string]any{}, body)
		}
		settled, err := settle(reply)
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"input_tokens": float64(223)}, decodePluginValue(t, settled))

		zero, err := settle(map[string]any{"usage": map[string]any{"total_input_tokens": 0}})
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"input_tokens": float64(0)}, decodePluginValue(t, zero))

		for _, tc := range []struct {
			name    string
			body    any
			wantErr string
		}{
			{"usage missing", map[string]any{"answers": reply["answers"]}, "token usage is missing"},
			{"count missing", map[string]any{"usage": map[string]any{"total_tokens": 10}}, "input token usage is invalid"},
			{"negative", map[string]any{"usage": map[string]any{"total_input_tokens": -1}}, "input token usage is invalid"},
			{"fractional", map[string]any{"usage": map[string]any{"total_input_tokens": 1.5}}, "input token usage is invalid"},
			{"beyond the context window", map[string]any{"usage": map[string]any{"total_input_tokens": 262145}}, "input token usage is invalid"},
			{"string", map[string]any{"usage": map[string]any{"total_input_tokens": "223"}}, "input token usage is invalid"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := settle(tc.body)
				require.ErrorContains(t, err, tc.wantErr)
			})
		}
	})
}

func TestGeminiDecisionsErrors(t *testing.T) {
	plugin := loadGeminiDecisionsPlugin(t)
	for _, tc := range []struct {
		name  string
		error map[string]any
		want  map[string]any
	}{
		{
			name:  "429 keeps Retry-After",
			error: map[string]any{"code": "rate_limit", "message": "Task request failed", "httpStatus": 429, "upstream": map[string]any{"status": 429, "retryAfter": "7"}},
			want: map[string]any{
				"__status":  float64(429),
				"__headers": map[string]any{"Retry-After": "7"},
				"__body":    map[string]any{"error": map[string]any{"code": float64(429), "message": "Task request failed", "status": "RESOURCE_EXHAUSTED"}},
			},
		},
		{
			name:  "503 without Retry-After",
			error: map[string]any{"message": "Task request failed", "httpStatus": 500, "upstream": map[string]any{"status": 503}},
			want: map[string]any{
				"__status": float64(503),
				"__body":   map[string]any{"error": map[string]any{"code": float64(503), "message": "Task request failed", "status": "UNAVAILABLE"}},
			},
		},
		{
			name:  "500",
			error: map[string]any{"message": "Task request failed", "httpStatus": 500, "upstream": map[string]any{"status": 500}},
			want: map[string]any{
				"__status": float64(500),
				"__body":   map[string]any{"error": map[string]any{"code": float64(500), "message": "Task request failed", "status": "INTERNAL"}},
			},
		},
		{
			name:  "504",
			error: map[string]any{"message": "Task request failed", "httpStatus": 500, "upstream": map[string]any{"status": 504, "retryAfter": "Wed, 21 Oct 2026 07:28:00 GMT"}},
			want: map[string]any{
				"__status":  float64(504),
				"__headers": map[string]any{"Retry-After": "Wed, 21 Oct 2026 07:28:00 GMT"},
				"__body":    map[string]any{"error": map[string]any{"code": float64(504), "message": "Task request failed", "status": "DEADLINE_EXCEEDED"}},
			},
		},
		{
			name:  "403",
			error: map[string]any{"message": "Task request failed", "httpStatus": 403, "upstream": map[string]any{"status": 403}},
			want: map[string]any{
				"__status": float64(403),
				"__body":   map[string]any{"error": map[string]any{"code": float64(403), "message": "Task request failed", "status": "PERMISSION_DENIED"}},
			},
		},
		{
			name:  "local validation failure keeps the host status",
			error: map[string]any{"code": "invalid_request", "message": "input[0].type must be text; media and URI content are not supported", "httpStatus": 400},
			want: map[string]any{"error": map[string]any{
				"code": float64(400), "message": "input[0].type must be text; media and URI content are not supported", "status": "INVALID_ARGUMENT",
			}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, err := plugin.Engine.CallMember(t.Context(), "native", "error", map[string]any{}, tc.error)
			require.NoError(t, err)
			assert.Equal(t, tc.want, decodePluginValue(t, value))
		})
	}
}
