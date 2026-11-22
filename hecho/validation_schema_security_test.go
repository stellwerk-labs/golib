package hecho

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime/debug"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

const arrayWithoutItemsSchema = `openapi: 3.1.0
info: {title: Query array, version: '1'}
paths:
  /q:
    get:
      parameters:
        - name: ids
          in: query
          schema: {type: array}
      responses: {'200': {description: OK}}
`

const circularQuerySchema = `openapi: 3.0.0
info: {title: Circular query, version: '1'}
paths:
  /q:
    get:
      parameters:
        - name: data
          in: query
          schema: {$ref: '#/components/schemas/Recursive'}
      responses: {'200': {description: OK}}
components:
  schemas:
    Recursive:
      type: object
      allOf:
        - $ref: '#/components/schemas/Recursive'
      properties:
        name: {type: string}
`

func TestValidationRejectsArrayWithoutItems(t *testing.T) {
	assertUnsafeSchemaRejected(t, arrayWithoutItemsSchema, "/q?ids=private-input-canary&ids=2")
}

func TestValidationRejectsCircularSchema(t *testing.T) {
	if os.Getenv("STELLWERK_CIRCULAR_SCHEMA_TEST_CHILD") != "1" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		binary, err := os.Executable()
		require.NoError(t, err)
		cmd := exec.CommandContext(ctx, binary, "-test.run=^TestValidationRejectsCircularSchema$", "-test.count=1")
		cmd.Env = append(os.Environ(), "STELLWERK_CIRCULAR_SCHEMA_TEST_CHILD=1")
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", output)
		return
	}

	previous := debug.SetMaxStack(1 << 20)
	defer debug.SetMaxStack(previous)
	assertUnsafeSchemaRejected(t, circularQuerySchema, "/q?data=private-input-canary")
}

func assertUnsafeSchemaRejected(t *testing.T, schema, target string) {
	t.Helper()
	core, logs := observer.New(zapcore.DebugLevel)
	router, err := DefaultEchoServerWithValidation(&ValidatedServerConfig{AppName: "unsafe-schema", Logger: zap.New(core), Tracing: TracingOTel, OpenAPIRawSchema: []byte(schema)})
	require.NoError(t, err)
	calls := 0
	router.GET("/q", func(c echo.Context) error {
		calls++
		return c.NoContent(http.StatusOK)
	})
	actualErrorHandler := router.HTTPErrorHandler
	router.HTTPErrorHandler = func(err error, c echo.Context) {
		var httpError *echo.HTTPError
		require.ErrorAs(t, err, &httpError)
		require.Nil(t, httpError.Internal)
		actualErrorHandler(err, c)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
	require.Zero(t, calls)
	require.NotContains(t, response.Body.String(), "private-input-canary")
	require.NotContains(t, response.Body.String(), "Schema:")
	require.NotEmpty(t, logs.All())
	for _, entry := range logs.All() {
		encoded, err := json.Marshal(entry.ContextMap())
		require.NoError(t, err)
		require.NotContains(t, string(encoded), "private-input-canary")
	}
}
