package validation_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/errs"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/validation"
)

type testPayload struct {
	Name string `json:"name" form:"name" validate:"required"`
	ID   string `uri:"id"`
}

func (p testPayload) Validate() error {
	return validator.New().Struct(p)
}

type customValidationPayload struct{}

func (customValidationPayload) Validate() error {
	return validation.CustomValidationErrors{{Field: "name", Message: "is not allowed"}}
}

type unknownValidationPayload struct{}

func (unknownValidationPayload) Validate() error {
	return errors.New("domain validation failed")
}

type optionalValidationPayload struct{}

func (optionalValidationPayload) Validate() error { return nil }

func TestBindAndValidateBindsJSONQueryAndPath(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		target   string
		body     string
		params   []gin.Param
		wantName string
		wantID   string
	}{
		{name: "JSON", method: http.MethodPost, target: "/", body: `{"name":"json"}`, wantName: "json"},
		{name: "query", method: http.MethodGet, target: "/?name=query", wantName: "query"},
		{
			name: "path and JSON", method: http.MethodPost, target: "/users/42", body: `{"name":"path"}`,
			params: []gin.Param{{Key: "id", Value: "42"}}, wantName: "path", wantID: "42",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestContext(tt.method, tt.target, tt.body, tt.params)
			payload := &testPayload{}

			if err := validation.BindAndValidate(c, payload); err != nil {
				t.Fatalf("BindAndValidate() error = %v", err)
			}
			if payload.Name != tt.wantName || payload.ID != tt.wantID {
				t.Fatalf("payload = %+v, want name %q and id %q", payload, tt.wantName, tt.wantID)
			}
		})
	}
}

func TestBindAndValidateRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		payload    validation.Validatable
		wantFields []errs.FieldError
	}{
		{name: "malformed JSON", body: `{"name":`, payload: &testPayload{}},
		{name: "validator errors", body: `{}`, payload: &testPayload{}, wantFields: []errs.FieldError{{Field: "name", Error: "is required"}}},
		{name: "custom validation errors", body: `{}`, payload: &customValidationPayload{}, wantFields: []errs.FieldError{{Field: "name", Error: "is not allowed"}}},
		{name: "unknown validation error", body: `{}`, payload: &unknownValidationPayload{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestContext(http.MethodPost, "/", tt.body, nil)

			err := validation.BindAndValidate(c, tt.payload)
			var httpErr *errs.HTTPError
			if !errors.As(err, &httpErr) {
				t.Fatalf("BindAndValidate() error = %v, want *errs.HTTPError", err)
			}
			if httpErr.Status != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", httpErr.Status, http.StatusBadRequest)
			}
			if !reflect.DeepEqual(httpErr.Errors, tt.wantFields) {
				t.Fatalf("field errors = %#v, want %#v", httpErr.Errors, tt.wantFields)
			}
		})
	}
}

func TestBindAndValidateBindsDeleteQueryWithEmptyBody(t *testing.T) {
	c := newTestContext(http.MethodDelete, "/?name=query", "", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	payload := &testPayload{}

	if err := validation.BindAndValidate(c, payload); err != nil {
		t.Fatalf("BindAndValidate() error = %v", err)
	}
	if payload.Name != "query" {
		t.Fatalf("name = %q, want query", payload.Name)
	}
}

func TestBindAndValidateSkipsEmptyBody(t *testing.T) {
	c := newTestContext(http.MethodPost, "/", "", nil)
	c.Request.Header.Set("Content-Type", "application/json")

	if err := validation.BindAndValidate(c, &optionalValidationPayload{}); err != nil {
		t.Fatalf("BindAndValidate() error = %v", err)
	}
}

func TestBindAndValidateRejectsUnsupportedMediaType(t *testing.T) {
	c := newTestContext(http.MethodPost, "/", "plain text", nil)
	c.Request.Header.Set("Content-Type", "text/plain")

	err := validation.BindAndValidate(c, &optionalValidationPayload{})
	var httpErr *errs.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("BindAndValidate() error = %v, want *errs.HTTPError", err)
	}
	if httpErr.Status != http.StatusUnsupportedMediaType || httpErr.Code != "UNSUPPORTED_MEDIA_TYPE" {
		t.Fatalf("error = %+v, want 415 UNSUPPORTED_MEDIA_TYPE", httpErr)
	}
}

func newTestContext(method, target, body string, params []gin.Param) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		c.Request.Header.Set("Content-Type", "application/json")
	}
	c.Params = params
	return c
}
