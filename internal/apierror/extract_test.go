package apierror

import "testing"

// Every shape a vendor answers an error with reads its own words, and a
// shape that names none (a page, an empty body, a truncated object) reads
// none for a caller to say in its own words.
func TestExtractReadsEveryShape(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       Said
		parseable  bool
	}{
		{
			name:      "openai error.message",
			body:      `{"error":{"message":"Incorrect API key","type":"invalid_request_error","code":"invalid_api_key","param":null}}`,
			want:      Said{Message: "Incorrect API key", Code: "invalid_api_key", Type: "invalid_request_error", Shape: ErrorObject},
			parseable: true,
		},
		{
			name:      "anthropic error.message",
			body:      `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low"}}`,
			want:      Said{Message: "Your credit balance is too low", Type: "invalid_request_error", Shape: ErrorObject},
			parseable: true,
		},
		{
			name:      "error string",
			body:      `{"error":"Model not found"}`,
			want:      Said{Message: "Model not found", Shape: ErrorString},
			parseable: true,
		},
		{
			name:      "top-level message",
			body:      `{"message":"Rate limit reached"}`,
			want:      Said{Message: "Rate limit reached", Shape: Message},
			parseable: true,
		},
		{
			name:      "workbuddy code and msg",
			body:      `{"code":1001,"msg":"quota exhausted"}`,
			want:      Said{Message: "quota exhausted", Code: "1001", Shape: Msg},
			parseable: true,
		},
		{
			name:      "fastapi detail string",
			body:      `{"detail":"Not Found"}`,
			want:      Said{Message: "Not Found", Shape: DetailString},
			parseable: true,
		},
		{
			name:      "fastapi detail array names no single message",
			body:      `{"detail":[{"loc":["body","model"],"msg":"field required"}]}`,
			want:      Said{OpaqueDetail: true},
			parseable: true,
		},
		{
			name:      "cloudflare errors array",
			body:      `{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`,
			want:      Said{Message: "Authentication error", Shape: ErrorsArray},
			parseable: true,
		},
		{
			name:      "modelscope errors object",
			body:      `{"request_id":"7d2b","errors":{"message":"Invalid task id"}}`,
			want:      Said{Message: "Invalid task id", Shape: ErrorsObject},
			parseable: false,
		},
		{
			name:      "html page",
			body:      `<html><head><title>Service Unavailable</title></head></html>`,
			want:      Said{},
			parseable: false,
		},
		{
			name:      "empty body",
			body:      ``,
			want:      Said{},
			parseable: false,
		},
		{
			name:      "non-json text",
			body:      `upstream connect error`,
			want:      Said{},
			parseable: false,
		},
		{
			name:      "truncated json",
			body:      `{"error":{"message":"the model is overloaded`,
			want:      Said{},
			parseable: false,
		},
	} {
		got := Extract([]byte(c.body))
		if got.Message != c.want.Message || got.Code != c.want.Code || got.Type != c.want.Type ||
			got.Param != c.want.Param || got.Shape != c.want.Shape || got.OpaqueDetail != c.want.OpaqueDetail {
			t.Errorf("%s: Extract = %+v, want %+v", c.name, got, c.want)
		}
		if got.Parseable != c.parseable {
			t.Errorf("%s: Parseable = %v, want %v", c.name, got.Parseable, c.parseable)
		}
	}
}
