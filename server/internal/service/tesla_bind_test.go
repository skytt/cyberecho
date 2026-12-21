package service

import (
	"context"
	"testing"
	"time"

	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

func TestCreateTeslaBindSessionRequiresBaseURL(t *testing.T) {
	t.Parallel()

	svc := &AuthService{}
	_, err := svc.CreateTeslaBindSession(context.Background(), 1, "cn")
	if err == nil || err.Error() != "tesla oauth base_url 未配置" {
		t.Fatalf("error = %v, want missing base_url", err)
	}
}

func TestNormalizeTeslaRegion(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"":         "cn",
		" CN ":     "cn",
		"global":   "global",
		" Global ": "global",
	}
	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			if got := normalizeTeslaRegion(input); got != want {
				t.Fatalf("normalizeTeslaRegion(%q) = %q, want %q", input, got, want)
			}
		})
	}
}

func TestBindBaseURLUsesFleetRegionConfig(t *testing.T) {
	t.Parallel()

	svc := &AuthService{
		baseURL: "https://legacy.example.com",
		fleet: tesla.FleetConfig{
			Global: tesla.FleetRegionConfig{BaseURL: "https://fleet-global.example.com"},
		},
	}

	if got, want := svc.bindBaseURL("global"), "https://fleet-global.example.com"; got != want {
		t.Fatalf("bindBaseURL(global) = %q, want %q", got, want)
	}
	if got, want := svc.bindBaseURL("cn"), "https://legacy.example.com"; got != want {
		t.Fatalf("bindBaseURL(cn) = %q, want %q", got, want)
	}
}

func TestBindSessionIsFinal(t *testing.T) {
	t.Parallel()

	finalStatuses := []string{
		model.TeslaBindSessionStatusSucceeded,
		model.TeslaBindSessionStatusFailed,
		model.TeslaBindSessionStatusExpired,
	}
	for _, status := range finalStatuses {
		t.Run("final_"+status, func(t *testing.T) {
			t.Parallel()
			s := &model.TeslaBindSession{Status: status}
			if !s.IsFinal() {
				t.Fatalf("status %q should be final", status)
			}
		})
	}

	nonFinalStatuses := []string{
		model.TeslaBindSessionStatusCreated,
		model.TeslaBindSessionStatusAuthorizing,
		model.TeslaBindSessionStatusBinding,
	}
	for _, status := range nonFinalStatuses {
		t.Run("non_final_"+status, func(t *testing.T) {
			t.Parallel()
			s := &model.TeslaBindSession{Status: status}
			if s.IsFinal() {
				t.Fatalf("status %q should not be final", status)
			}
		})
	}
}

func TestCallbackResultForSession(t *testing.T) {
	t.Parallel()

	completedAt := time.Now()
	failedMessage := "Tesla 返回授权失败"

	t.Run("succeeded", func(t *testing.T) {
		t.Parallel()
		result := callbackResultForSession(&model.TeslaBindSession{
			Status:      model.TeslaBindSessionStatusSucceeded,
			CarsCount:   2,
			CompletedAt: &completedAt,
		})
		if !result.Success || result.HTTPStatus != 200 {
			t.Fatalf("unexpected success result: %+v", result)
		}
	})

	t.Run("failed", func(t *testing.T) {
		t.Parallel()
		result := callbackResultForSession(&model.TeslaBindSession{
			Status:       model.TeslaBindSessionStatusFailed,
			ErrorMessage: &failedMessage,
		})
		if result.Success || result.HTTPStatus != 400 {
			t.Fatalf("unexpected failed result: %+v", result)
		}
		if result.Message != failedMessage {
			t.Fatalf("message = %q, want %q", result.Message, failedMessage)
		}
	})

	t.Run("expired", func(t *testing.T) {
		t.Parallel()
		result := callbackResultForSession(&model.TeslaBindSession{Status: model.TeslaBindSessionStatusExpired})
		if result.Title != "绑定链接已过期" {
			t.Fatalf("title = %q, want expired title", result.Title)
		}
	})
}
