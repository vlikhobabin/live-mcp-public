package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"live-mcp-for-1c/internal/aidata"
	"live-mcp-for-1c/internal/config"
)

func mustArguments(t *testing.T, tool string, raw string) map[string]any {
	t.Helper()
	arguments, localError := validateArguments(
		toolsByName[tool].schema,
		json.RawMessage(raw),
	)
	if localError != nil {
		t.Fatalf("validateArguments(%s): %s", tool, localError.Message)
	}
	return arguments
}

func mustBody(t *testing.T, tool string, raw string) []byte {
	t.Helper()
	body, err := buildBody(tool, mustArguments(t, tool, raw))
	if err != nil {
		t.Fatalf("buildBody(%s): %v", tool, err)
	}
	return body
}

func mustValidationError(t *testing.T, tool string, raw string) *aidata.LocalError {
	t.Helper()
	_, localError := validateArguments(
		toolsByName[tool].schema,
		json.RawMessage(raw),
	)
	if localError == nil {
		t.Fatalf("validateArguments(%s) accepted locally invalid arguments", tool)
	}
	return localError
}

func TestBuildQueryBodyNormalizesEscapedParametersAndLimits(t *testing.T) {
	const count = 50000
	const bigNumber = "12345678901234567890"
	rawAmp := strings.Repeat("&", count)
	// A Go MCP client can send the same string with an escaped ampersand.
	// The arguments decoder normalizes both forms before the HTTP body is
	// encoded, so an equivalent request cannot inflate past maxRequestBytes.
	escapedAmp := strings.Repeat(`\u0026`, count)

	rawArguments := `{"query_text":"ВЫБРАТЬ 1","parameters":[` +
		`{"name":"K","value":"` + rawAmp + `"},` +
		`{"name":"N","value":` + bigNumber + `}],` +
		`"limits":{"note":"` + rawAmp + `"}}`
	escapedArguments := `{"query_text":"ВЫБРАТЬ 1","parameters":[` +
		`{"name":"K","value":"` + escapedAmp + `"},` +
		`{"name":"N","value":` + bigNumber + `}],` +
		`"limits":{"note":"` + escapedAmp + `"}}`

	rawBody := mustBody(t, ToolValidate, rawArguments)
	escapedBody := mustBody(t, ToolValidate, escapedArguments)

	t.Logf(
		"request body bytes: raw=%d escaped=%d (limit 262144)",
		len(rawBody),
		len(escapedBody),
	)
	if len(escapedBody) >= 262144 {
		t.Fatalf("request body is %d bytes, at or above maxRequestBytes", len(escapedBody))
	}
	if !bytes.Equal(rawBody, escapedBody) {
		t.Fatalf(
			"equal JSON payloads produced different bodies: raw=%d escaped=%d",
			len(rawBody),
			len(escapedBody),
		)
	}
	if bytes.Contains(escapedBody, []byte(`\u0026`)) {
		t.Fatal("request body still contains escaped ampersands")
	}
	if got := bytes.Count(escapedBody, []byte("&")); got != 2*count {
		t.Fatalf("raw ampersand count = %d, want %d", got, 2*count)
	}
	if !bytes.Contains(escapedBody, []byte(bigNumber)) {
		t.Fatal("exact JSON number was not preserved")
	}
}

func TestBuildQueryBodyPreservesEmptyAndAbsentOptionalValues(t *testing.T) {
	body := mustBody(
		t,
		ToolValidate,
		`{"query_text":"ВЫБРАТЬ 1","parameters":[],"limits":{}}`,
	)
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("request body is not valid JSON: %v", err)
	}
	if string(decoded["parameters"]) != "[]" {
		t.Fatalf("parameters = %s, want []", decoded["parameters"])
	}
	if string(decoded["limits"]) != "{}" {
		t.Fatalf("limits = %s, want {}", decoded["limits"])
	}

	absent := mustBody(t, ToolValidate, `{"query_text":"ВЫБРАТЬ 1"}`)
	var absentDecoded map[string]json.RawMessage
	if err := json.Unmarshal(absent, &absentDecoded); err != nil {
		t.Fatalf("absent request body is not valid JSON: %v", err)
	}
	for _, field := range []string{"parameters", "limits", "correlationId", "requestedUser"} {
		if _, ok := absentDecoded[field]; ok {
			t.Fatalf("absent optional field %q was emitted", field)
		}
	}
}

func TestBuildQueryBodyPreservesRawParameterNumbers(t *testing.T) {
	body := mustBody(
		t,
		ToolValidate,
		`{"query_text":"ВЫБРАТЬ 1","parameters":[{"name":"K","value":12345678901234567890}]}`,
	)
	if !bytes.Contains(body, []byte(`12345678901234567890`)) {
		t.Fatalf("raw parameter number was changed: %s", body)
	}
}

func TestBuildExecuteAndDCSBodiesPreservePresence(t *testing.T) {
	execute := mustBody(
		t,
		ToolExecute,
		`{"query_text":"ВЫБРАТЬ 1","output_format":"csv"}`,
	)
	var executeDecoded map[string]json.RawMessage
	if err := json.Unmarshal(execute, &executeDecoded); err != nil {
		t.Fatalf("execute body is not valid JSON: %v", err)
	}
	if string(executeDecoded["output"]) != `{"format":"csv"}` {
		t.Fatalf("execute output = %s", executeDecoded["output"])
	}
	absent := mustBody(t, ToolExecute, `{"query_text":"ВЫБРАТЬ 1"}`)
	var absentDecoded map[string]json.RawMessage
	if err := json.Unmarshal(absent, &absentDecoded); err != nil {
		t.Fatalf("execute body without output is not valid JSON: %v", err)
	}
	if _, ok := absentDecoded["output"]; ok {
		t.Fatal("absent output_format emitted an output object")
	}

	dcs := mustBody(
		t,
		ToolDCSExecute,
		`{"schema_xml":"<schema/>","parameters":[],"limits":{}}`,
	)
	var dcsDecoded map[string]json.RawMessage
	if err := json.Unmarshal(dcs, &dcsDecoded); err != nil {
		t.Fatalf("dcs body is not valid JSON: %v", err)
	}
	if string(dcsDecoded["schemaVersion"]) != "1" {
		t.Fatalf("schemaVersion = %s", dcsDecoded["schemaVersion"])
	}
	if string(dcsDecoded["parameters"]) != "[]" {
		t.Fatalf("dcs parameters = %s", dcsDecoded["parameters"])
	}
	if string(dcsDecoded["limits"]) != "{}" {
		t.Fatalf("dcs limits = %s", dcsDecoded["limits"])
	}
	var schema map[string]string
	if err := json.Unmarshal(dcsDecoded["schema"], &schema); err != nil {
		t.Fatalf("dcs schema is not an object: %v", err)
	}
	if schema["format"] != "DataCompositionSchemaXml" || schema["xml"] != "<schema/>" {
		t.Fatalf("dcs schema = %v", schema)
	}

	render := mustBody(
		t,
		ToolRender,
		`{"report_id":"","schema_xml":"<schema/>","output":{"format":"json","artifacts":["xlsx"]}}`,
	)
	var renderDecoded map[string]json.RawMessage
	if err := json.Unmarshal(render, &renderDecoded); err != nil {
		t.Fatalf("render body is not valid JSON: %v", err)
	}
	if string(renderDecoded["reportId"]) != `""` {
		t.Fatalf("explicit empty reportId was not preserved: %s", renderDecoded["reportId"])
	}
	var output map[string]any
	if err := json.Unmarshal(renderDecoded["output"], &output); err != nil {
		t.Fatalf("render output is not an object: %v", err)
	}
	if output["format"] != "json" {
		t.Fatalf("render output format = %v", output["format"])
	}
}

func TestValidateArgumentsRejectsLocallyInvalidForms(t *testing.T) {
	tests := []struct {
		name       string
		tool       string
		arguments  string
		wantField  string
		wantDetail string
		wantValue  any
	}{
		{
			name:       "parameters map",
			tool:       ToolValidate,
			arguments:  `{"query_text":"ВЫБРАТЬ 1","parameters":{"K":2}}`,
			wantField:  "parameters",
			wantDetail: "expected",
			wantValue:  "array",
		},
		{
			name:       "parameters non object items",
			tool:       ToolValidate,
			arguments:  `{"query_text":"ВЫБРАТЬ 1","parameters":[1]}`,
			wantField:  "parameters",
			wantDetail: "expected",
			wantValue:  "array of objects",
		},
		{
			name:       "limits array",
			tool:       ToolValidate,
			arguments:  `{"query_text":"ВЫБРАТЬ 1","limits":[]}`,
			wantField:  "limits",
			wantDetail: "expected",
			wantValue:  "object",
		},
		{
			name:       "unsupported output format",
			tool:       ToolExecute,
			arguments:  `{"query_text":"ВЫБРАТЬ 1","output_format":"xml"}`,
			wantField:  "output_format",
			wantDetail: "allowed",
		},
		{
			name:       "query too long",
			tool:       ToolValidate,
			arguments:  `{"query_text":"` + strings.Repeat("x", MaxQueryTextChars+1) + `"}`,
			wantField:  "query_text",
			wantDetail: "maxLength",
			wantValue:  MaxQueryTextChars,
		},
		{
			name:       "schema too large",
			tool:       ToolDCSExecute,
			arguments:  `{"schema_xml":"` + strings.Repeat("x", MaxSchemaXMLBytes+1) + `"}`,
			wantField:  "schema_xml",
			wantDetail: "maxBytes",
			wantValue:  MaxSchemaXMLBytes,
		},
		{
			name:       "missing render report id",
			tool:       ToolRender,
			arguments:  `{"schema_xml":"<schema/>"}`,
			wantField:  "report_id",
			wantDetail: "field",
			wantValue:  "report_id",
		},
		{
			name:       "unknown field",
			tool:       ToolPing,
			arguments:  `{"bogus":true}`,
			wantDetail: "unknown_fields",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			localError := mustValidationError(t, test.tool, test.arguments)
			if localError.ErrorKind != "invalid_argument" {
				t.Fatalf("error_kind = %q", localError.ErrorKind)
			}
			if localError.HTTPStatus != nil {
				t.Fatalf("http_status = %v, want nil", *localError.HTTPStatus)
			}
			if test.wantField != "" {
				if got := localError.Details["field"]; got != test.wantField {
					t.Fatalf("field = %v, want %q", got, test.wantField)
				}
			}
			if test.wantDetail != "" {
				if _, ok := localError.Details[test.wantDetail]; !ok {
					t.Fatalf(
						"details missing %q: %v",
						test.wantDetail,
						localError.Details,
					)
				}
				if test.wantValue != nil &&
					localError.Details[test.wantDetail] != test.wantValue {
					t.Fatalf(
						"%s = %v, want %v",
						test.wantDetail,
						localError.Details[test.wantDetail],
						test.wantValue,
					)
				}
			}
		})
	}

	localError := mustValidationError(t, ToolValidate, `[]`)
	if localError.Message != "Tool arguments must be a JSON object." {
		t.Fatalf("non-object arguments message = %q", localError.Message)
	}
}

func TestEveryToolSchemaValidatesMinimalArguments(t *testing.T) {
	// Every published schema, including the no-argument ping/info schemas
	// without a "required" key, must be accepted by the shared validator.
	arguments := map[string]string{
		ToolValidate:       `{"query_text":"ВЫБРАТЬ 1"}`,
		ToolExecute:        `{"query_text":"ВЫБРАТЬ 1"}`,
		ToolDCSExecute:     `{"schema_xml":"<schema/>"}`,
		ToolRender:         `{"report_id":"report","schema_xml":"<schema/>"}`,
		ToolPing:           `{}`,
		ToolInfo:           `{}`,
		ToolReportList:     `{}`,
		ToolReportDescribe: `{"report":"ОстаткиТоваровНаСкладах"}`,
		ToolReportRun:      `{"report":"ОстаткиТоваровНаСкладах","variant":"Основной"}`,
	}
	for _, spec := range toolSpecs {
		raw, ok := arguments[spec.name]
		if !ok {
			t.Fatalf("no minimal argument fixture for %s", spec.name)
		}
		if _, localError := validateArguments(
			spec.schema,
			json.RawMessage(raw),
		); localError != nil {
			t.Fatalf("%s rejected minimal arguments: %s", spec.name, localError.Message)
		}
	}
}

func TestServerAdvertisesNineToolsInFixedOrder(t *testing.T) {
	names := make([]string, 0, len(toolSpecs))
	for _, spec := range toolSpecs {
		names = append(names, spec.name)
		if spec.schema["additionalProperties"] != false {
			t.Fatalf("%s must reject additional properties", spec.name)
		}
	}
	want := []string{
		ToolValidate,
		ToolExecute,
		ToolDCSExecute,
		ToolRender,
		ToolPing,
		ToolInfo,
		ToolReportList,
		ToolReportDescribe,
		ToolReportRun,
	}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("tool order = %v, want %v", names, want)
	}
}

func TestBuiltinReportToolsUseFixedPathsAndTypedBodies(t *testing.T) {
	if path, ok := fixedPostPath(ToolReportDescribe); !ok ||
		path != aidata.ReportDescribePath {
		t.Fatalf("describe path = %q, %v", path, ok)
	}
	if path, ok := fixedPostPath(ToolReportRun); !ok ||
		path != aidata.ReportExecutePath {
		t.Fatalf("run path = %q, %v", path, ok)
	}
	if _, ok := fixedPostPath(ToolReportList); ok {
		t.Fatal("report list must use a GET route, not a fixed POST path")
	}

	describe := mustBody(
		t,
		ToolReportDescribe,
		`{"report":"ОтчетПоВзаиморасчетам","correlation_id":"describe-1"}`,
	)
	var describeBody map[string]any
	if err := json.Unmarshal(describe, &describeBody); err != nil {
		t.Fatalf("decode describe body: %v", err)
	}
	if describeBody["schemaVersion"] != float64(1) {
		t.Fatalf("describe schemaVersion = %v", describeBody["schemaVersion"])
	}
	if describeBody["report"] != "ОтчетПоВзаиморасчетам" {
		t.Fatalf("describe report = %v", describeBody["report"])
	}
	if describeBody["correlationId"] != "describe-1" {
		t.Fatalf("describe correlationId = %v", describeBody["correlationId"])
	}

	run := mustBody(
		t,
		ToolReportRun,
		`{"report":"ДинамикаПродаж","variant":"ЖелаемыеУровниПродаж","parameters":[{"name":"Период","valueType":"standardPeriod","start":"2022-12-01T00:00:00","end":"2026-12-07T23:59:59"}],"filters":[{"field":"Покупатель","comparison":"Equal","valueType":"reference","typeName":"Справочник.Контрагенты","uuid":"d1cb82a7-8e8b-11db-a9b0-00055d49b45e"}],"correlation_id":"run-1"}`,
	)
	var runBody map[string]any
	if err := json.Unmarshal(run, &runBody); err != nil {
		t.Fatalf("decode run body: %v", err)
	}
	for field, want := range map[string]any{
		"schemaVersion": float64(1),
		"report":        "ДинамикаПродаж",
		"variant":       "ЖелаемыеУровниПродаж",
		"correlationId": "run-1",
	} {
		if runBody[field] != want {
			t.Fatalf("run %s = %v, want %v", field, runBody[field], want)
		}
	}
	if _, ok := runBody["parameters"].([]any); !ok {
		t.Fatalf("run parameters missing: %v", runBody["parameters"])
	}
	if _, ok := runBody["filters"].([]any); !ok {
		t.Fatalf("run filters missing: %v", runBody["filters"])
	}
}

func TestBuiltinReportSchemaHasNoLocalReportAllowlist(t *testing.T) {
	for _, tool := range []string{ToolReportDescribe, ToolReportRun} {
		properties := toolsByName[tool].schema["properties"].(map[string]any)
		report := properties["report"].(map[string]any)
		if _, ok := report["enum"]; ok {
			t.Fatalf("%s must not hardcode a report allowlist in the Go schema", tool)
		}
		if report["maxLength"] != 128 {
			t.Fatalf("%s report maxLength = %v", tool, report["maxLength"])
		}
	}

	// Admission is decided by the trusted 1C policy, not by a local enum: a
	// name unknown to this build must still reach the service and be rejected
	// there, without a hidden fallback.
	arguments := mustArguments(
		t,
		ToolReportRun,
		`{"report":"ОтчетКоторогоНетВЭтойСборке","variant":"Основной"}`,
	)
	if arguments["report"] != "ОтчетКоторогоНетВЭтойСборке" {
		t.Fatalf("report argument = %v", arguments["report"])
	}
}

func TestBuiltinReportRunRequiresVariantLocally(t *testing.T) {
	localError := mustValidationError(
		t,
		ToolReportRun,
		`{"report":"ОстаткиТоваровНаСкладах"}`,
	)
	if localError.ErrorKind != "invalid_argument" {
		t.Fatalf("error_kind = %q", localError.ErrorKind)
	}
	if localError.Details["field"] != "variant" {
		t.Fatalf("field = %v", localError.Details["field"])
	}
}

func TestUnknownToolAndLocalErrorsAreContractToolResults(t *testing.T) {
	settings := config.Settings{
		BaseURL:   "http://127.0.0.1:1",
		Username:  "read_user",
		Password:  "secret",
		VerifyTLS: true,
		Timeout:   time.Second,
		CacheRoot: t.TempDir(),
	}
	server := New(settings, "test")
	client := mcp.NewClient(
		&mcp.Implementation{Name: "test-client", Version: "1"},
		nil,
	)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server Connect: %v", err)
	}
	defer func() { _ = serverSession.Close() }()
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client Connect: %v", err)
	}
	defer func() { _ = session.Close() }()

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := make([]string, 0, len(tools.Tools))
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	if strings.Join(names, ",") != strings.Join([]string{
		ToolValidate,
		ToolExecute,
		ToolDCSExecute,
		ToolRender,
		ToolPing,
		ToolInfo,
		ToolReportList,
		ToolReportDescribe,
		ToolReportRun,
	}, ",") {
		t.Fatalf("advertised tools = %v", names)
	}

	unknown, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "not_a_tool",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("unknown tool returned a protocol error: %v", err)
	}
	assertLocalErrorPayload(t, unknown, "invalid_argument", map[string]any{
		"tool": "not_a_tool",
	})

	localInvalid, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: ToolValidate,
		Arguments: map[string]any{
			"query_text": "ВЫБРАТЬ 1",
			"parameters": map[string]any{"K": 2},
		},
	})
	if err != nil {
		t.Fatalf("local invalid arguments returned a protocol error: %v", err)
	}
	assertLocalErrorPayload(t, localInvalid, "invalid_argument", map[string]any{
		"field":    "parameters",
		"expected": "array",
	})
}

func assertLocalErrorPayload(
	t *testing.T,
	result *mcp.CallToolResult,
	wantKind string,
	wantDetails map[string]any,
) {
	t.Helper()
	if result.IsError {
		t.Fatal("local contract error must not set isError")
	}
	payload, ok := result.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("structuredContent = %T, want object", result.StructuredContent)
	}
	if payload["ok"] != false {
		t.Fatalf("ok = %v, want false", payload["ok"])
	}
	if payload["error_kind"] != wantKind {
		t.Fatalf("error_kind = %v, want %q", payload["error_kind"], wantKind)
	}
	if payload["http_status"] != nil {
		t.Fatalf("http_status = %v, want nil", payload["http_status"])
	}
	details, ok := payload["details"].(map[string]any)
	if !ok {
		t.Fatalf("details = %T", payload["details"])
	}
	for key, want := range wantDetails {
		if got := details[key]; got != want {
			t.Fatalf("details[%q] = %v, want %v", key, got, want)
		}
	}
}
