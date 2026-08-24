package payments_test

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"testing"

	"github.com/maoni/backend-takehome/internal/payments"
)

func TestVerifyWebhookSignature_Valid(t *testing.T) {
	client := &payments.PaystackClient{SecretKey: "test-secret"}
	body := []byte(`{"event":"charge.success"}`)

	mac := hmac.New(sha512.New, []byte("test-secret"))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	if err := client.VerifyWebhookSignature(body, sig); err != nil {
		t.Fatalf("expected valid signature, got error: %v", err)
	}
}

func TestVerifyWebhookSignature_Invalid(t *testing.T) {
	client := &payments.PaystackClient{SecretKey: "test-secret"}
	body := []byte(`{"event":"charge.success"}`)

	err := client.VerifyWebhookSignature(body, "totally-wrong-signature")
	if err != payments.ErrInvalidSignature {
		t.Fatalf("expected ErrInvalidSignature, got: %v", err)
	}
}