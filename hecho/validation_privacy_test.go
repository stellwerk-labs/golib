package hecho

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

const validationPrivacySchema = `openapi: 3.0.3
info: {title: Validation privacy, version: '1'}
paths:
  /validation:
    get:
      parameters:
        - {name: count, in: query, schema: {type: integer}}
      responses:
        '200': {description: Valid}
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              additionalProperties: false
              properties:
                count: {type: integer}
                secret: {type: string}
                composite:
                  allOf:
                    - {type: string, pattern: '^[0-9]+$'}
                    - {type: string, maxLength: 2}
                selected:
                  oneOf:
                    - $ref: '#/components/schemas/First'
                    - $ref: '#/components/schemas/Second'
                  discriminator: {propertyName: kind, mapping: {first: '#/components/schemas/First', second: '#/components/schemas/Second'}}
      responses:
        '200': {description: Valid}
components:
  schemas:
    First:
      type: object
      required: [kind, count]
      properties:
        kind: {type: string, enum: [first]}
        count: {type: integer}
    Second:
      type: object
      required: [kind, label]
      properties:
        kind: {type: string, enum: [second]}
        label: {type: string}
`

func TestValidationErrorsDoNotRetainSubmittedValues(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
	}{
		{"body_type", http.MethodPost, "/validation", `{"count":"private-input-canary"}`, http.StatusBadRequest},
		{"body_property", http.MethodPost, "/validation", `{"extra":{"API_KEY":"private-input-canary"}}`, http.StatusBadRequest},
		{"body_composite", http.MethodPost, "/validation", `{"composite":"private-input-canary"}`, http.StatusBadRequest},
		{"body_discriminator", http.MethodPost, "/validation", `{"selected":{"kind":"private-input-canary"}}`, http.StatusBadRequest},
		{"body_missing_discriminator", http.MethodPost, "/validation", `{"selected":{"secret":"private-input-canary"}}`, http.StatusBadRequest},
		{"body_malformed", http.MethodPost, "/validation", `{"secret":"private-input-canary",`, http.StatusBadRequest},
		{"query_decode", http.MethodGet, "/validation?count=private-input-canary", "", http.StatusBadRequest},
		{"valid_body", http.MethodPost, "/validation", `{"secret":"private-input-canary","count":1}`, http.StatusOK},
		{"valid_query", http.MethodGet, "/validation?count=1", "", http.StatusOK},
		{"valid_private_query", http.MethodGet, "/validation?count=1&credential=private-input-canary", "", http.StatusOK},
		{"valid_absolute_form", http.MethodGet, "http://private-input-canary@example.com/validation?count=1", "", http.StatusOK},
		{"unknown_route", http.MethodGet, "/not-in-schema", "", http.StatusNotFound},
		{"wrong_method", http.MethodPut, "/validation", "", http.StatusNotFound},
		{"health_skip", http.MethodGet, "/health", "", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core, logs := observer.New(zapcore.DebugLevel)
			router, err := DefaultEchoServerWithValidation(&ValidatedServerConfig{AppName: "validation-privacy", Logger: zap.New(core), Tracing: TracingOTel, OpenAPIRawSchema: []byte(validationPrivacySchema)})
			require.NoError(t, err)
			calls := 0
			ok := func(c echo.Context) error {
				calls++
				return c.JSON(http.StatusOK, map[string]bool{"ok": true})
			}
			actualErrorHandler := router.HTTPErrorHandler
			router.HTTPErrorHandler = func(err error, c echo.Context) {
				var httpError *echo.HTTPError
				require.ErrorAs(t, err, &httpError)
				require.Nil(t, httpError.Internal)
				actualErrorHandler(err, c)
			}
			router.GET("/validation", ok)
			router.POST("/validation", ok)
			router.GET("/not-in-schema", ok)
			router.GET("/health", ok)
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			require.Equal(t, tc.status, response.Code, response.Body.String())
			require.NotContains(t, response.Body.String(), "private-input-canary")
			require.NotContains(t, response.Body.String(), "Schema:")
			if tc.status == http.StatusOK {
				require.Equal(t, 1, calls)
			} else {
				require.Zero(t, calls)
			}
			require.NotEmpty(t, logs.All())
			for _, entry := range logs.All() {
				encoded, err := json.Marshal(entry.ContextMap())
				require.NoError(t, err)
				require.NotContains(t, string(encoded), "private-input-canary")
				require.Equal(t, request.URL.Path, entry.ContextMap()["http"].(map[string]interface{})["url"])
			}
		})
	}
}
