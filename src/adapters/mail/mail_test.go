package mail

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
)

func TestSendNewRegistrationNotification_SendsCorrectEmailContent(t *testing.T) {
	var capturedEmail, capturedName, capturedSubject, capturedContent string
	mockClient := &fakes.MockMailClient{
		SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
			capturedEmail = recipientEmail
			capturedName = recipientName
			capturedSubject = subject
			capturedContent = plainContent
			return nil
		},
	}

	err := SendNewRegistrationNotification(context.Background(), mockClient, "admin@test.com", "Admin", "newuser", "new@test.com", "http://example.com/approve")

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if capturedEmail != "admin@test.com" {
		t.Errorf("expected recipient email 'admin@test.com', got '%s'", capturedEmail)
	}

	if capturedName != "Admin" {
		t.Errorf("expected recipient name 'Admin', got '%s'", capturedName)
	}

	if capturedSubject != "New Registration Request - Recipe Book" {
		t.Errorf("expected subject 'New Registration Request - Recipe Book', got '%s'", capturedSubject)
	}

	if !strings.Contains(capturedContent, "newuser") {
		t.Error("expected content to contain username 'newuser'")
	}

	if !strings.Contains(capturedContent, "new@test.com") {
		t.Error("expected content to contain user email 'new@test.com'")
	}

	if !strings.Contains(capturedContent, "http://example.com/approve") {
		t.Error("expected content to contain approval URL")
	}
}

func TestSendNewRegistrationNotification_ReturnsErrorWhenSendFails(t *testing.T) {
	mockClient := &fakes.MockMailClient{
		SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
			return errors.New("send failed")
		},
	}

	err := SendNewRegistrationNotification(context.Background(), mockClient, "admin@test.com", "Admin", "newuser", "new@test.com", "http://example.com/approve")

	if err == nil {
		t.Error("expected error, got nil")
	}
}

func TestSendRegistrationApprovedNotification_SendsCorrectEmailContent(t *testing.T) {
	var capturedEmail, capturedName, capturedSubject, capturedContent string
	mockClient := &fakes.MockMailClient{
		SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
			capturedEmail = recipientEmail
			capturedName = recipientName
			capturedSubject = subject
			capturedContent = plainContent
			return nil
		},
	}

	err := SendRegistrationApprovedNotification(context.Background(), mockClient, "user@test.com", "testuser", "http://example.com/login")

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if capturedEmail != "user@test.com" {
		t.Errorf("expected recipient email 'user@test.com', got '%s'", capturedEmail)
	}

	if capturedName != "testuser" {
		t.Errorf("expected recipient name 'testuser', got '%s'", capturedName)
	}

	if capturedSubject != "Registration Approved - Recipe Book" {
		t.Errorf("expected subject 'Registration Approved - Recipe Book', got '%s'", capturedSubject)
	}

	if !strings.Contains(capturedContent, "testuser") {
		t.Error("expected content to contain username 'testuser'")
	}

	if !strings.Contains(capturedContent, "approved") {
		t.Error("expected content to mention approval")
	}

	if !strings.Contains(capturedContent, "http://example.com/login") {
		t.Error("expected content to contain login URL")
	}
}

func TestSendRegistrationApprovedNotification_ReturnsErrorWhenSendFails(t *testing.T) {
	mockClient := &fakes.MockMailClient{
		SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
			return errors.New("send failed")
		},
	}

	err := SendRegistrationApprovedNotification(context.Background(), mockClient, "user@test.com", "testuser", "http://example.com/login")

	if err == nil {
		t.Error("expected error, got nil")
	}
}

func TestSendPasswordResetEmail_SendsCorrectEmailContent(t *testing.T) {
	var capturedEmail, capturedName, capturedSubject, capturedContent string
	mockClient := &fakes.MockMailClient{
		SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
			capturedEmail = recipientEmail
			capturedName = recipientName
			capturedSubject = subject
			capturedContent = plainContent
			return nil
		},
	}

	err := SendPasswordResetEmail(context.Background(), mockClient, "user@test.com", "testuser", "http://example.com/reset?token=abc123")

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if capturedEmail != "user@test.com" {
		t.Errorf("expected recipient email 'user@test.com', got '%s'", capturedEmail)
	}

	if capturedName != "testuser" {
		t.Errorf("expected recipient name 'testuser', got '%s'", capturedName)
	}

	if capturedSubject != "Password Reset Request - Recipe Book" {
		t.Errorf("expected subject 'Password Reset Request - Recipe Book', got '%s'", capturedSubject)
	}

	if !strings.Contains(capturedContent, "testuser") {
		t.Error("expected content to contain username 'testuser'")
	}

	if !strings.Contains(capturedContent, "http://example.com/reset?token=abc123") {
		t.Error("expected content to contain reset URL")
	}

	if !strings.Contains(capturedContent, "24 hours") {
		t.Error("expected content to mention expiration time")
	}
}

func TestSendPasswordResetEmail_ReturnsErrorWhenSendFails(t *testing.T) {
	mockClient := &fakes.MockMailClient{
		SendEmailFunc: func(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
			return errors.New("send failed")
		},
	}

	err := SendPasswordResetEmail(context.Background(), mockClient, "user@test.com", "testuser", "http://example.com/reset")

	if err == nil {
		t.Error("expected error, got nil")
	}
}
