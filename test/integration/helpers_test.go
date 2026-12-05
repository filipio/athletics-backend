package controllers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/filipio/athletics-backend/pkg/httpio"
)

func executeHttp[T any](method string, path string, body any) (*http.Response, *T, error) {
	url := host + path
	var jsonPayload io.Reader = nil
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, nil, fmt.Errorf("cannot marshal into json: %w", err)
		}
		jsonPayload = bytes.NewBuffer(jsonBody)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		method,
		url,
		jsonPayload,
	)

	req.Header.Add("Content-Type", "application/json")
	req.Header.Add("Authorization", "Bearer "+adminToken)

	if err != nil {
		return nil, nil, fmt.Errorf("failed to create request: %w", err)
	}

	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to do request: %w", err)
	}

	var result T
	err = json.NewDecoder(response.Body).Decode(&result)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return response, &result, nil
}

func Get[T any](path string) (*http.Response, *T, error) {
	return executeHttp[T]("GET", path, nil)
}

func Post[T any](path string, body any) (*http.Response, *T, error) {
	return executeHttp[T]("POST", path, body)
}

func Put[T any](path string, body any) (*http.Response, *T, error) {
	return executeHttp[T]("PUT", path, body)
}

func Delete[T any](path string) (*http.Response, *T, error) {
	return executeHttp[T]("DELETE", path, nil)
}

func testCase(test func(t *testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		test(t)
	}
}

// cleanTables deletes all rows of the given models before a test
func cleanTables(records ...any) {
	for _, record := range records {
		dbInstance.Where("1 = 1").Delete(record)
	}
}

// executeHttpAnonymous sends a request without the Authorization header
func executeHttpAnonymous[T any](method string, path string, body any) (*http.Response, *T, error) {
	return executeHttpWithToken[T](method, path, body, "")
}

// loginAs returns an access token for the given credentials
func loginAs(t *testing.T, email, password string) string {
	t.Helper()
	response, result, err := Post[map[string]any]("/api/v1/login", httpio.AnyMap{"email": email, "password": password})
	if err != nil {
		t.Fatalf("login request failed: %v", err)
	}
	token, ok := (*result)["access_token"].(string)
	if response.StatusCode != http.StatusOK || !ok {
		t.Fatalf("login failed with status %d: %v", response.StatusCode, *result)
	}
	return token
}

func ToStruct[T any](obj any) T {
	jsonData, _ := json.Marshal(obj)
	var destinationStruct T
	json.Unmarshal(jsonData, &destinationStruct)

	return destinationStruct
}

func executeHttpWithToken[T any](method string, path string, body any, token string) (*http.Response, *T, error) {
	url := host + path

	var jsonPayload io.Reader = nil
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, nil, fmt.Errorf("cannot marshal into json: %w", err)
		}
		jsonPayload = bytes.NewBuffer(jsonBody)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		method,
		url,
		jsonPayload,
	)

	req.Header.Add("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	if err != nil {
		return nil, nil, fmt.Errorf("failed to create request: %w", err)
	}

	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to do request: %w", err)
	}

	var result T
	err = json.NewDecoder(response.Body).Decode(&result)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return response, &result, nil
}

func executeLogout(path string, token string) (*http.Response, *map[string]any, error) {
	return executeHttpWithToken[map[string]any]("POST", path, nil, token)
}
