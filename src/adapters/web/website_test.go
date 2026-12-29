package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/extraction"
)

func TestIsPublicAddress_RejectsInternalRanges(t *testing.T) {
	tests := map[string]bool{
		"93.184.215.14":        true,
		"2606:4700:4700::1111": true,
		"127.0.0.1":            false,
		"::1":                  false,
		"::ffff:127.0.0.1":     false,
		"0.0.0.0":              false,
		"10.1.2.3":             false,
		"172.16.0.1":           false,
		"192.168.1.1":          false,
		"169.254.169.254":      false,
		"100.64.0.1":           false,
		"fd12:3456::1":         false,
		"fe80::1":              false,
		"64:ff9b::a9fe:a9fe":   false,
		"2002:7f00:1::":        false,
		"255.255.255.255":      false,
		"224.0.0.1":            false,
	}
	for address, want := range tests {
		if got := isPublicAddress(netip.MustParseAddr(address)); got != want {
			t.Errorf("isPublicAddress(%s) = %v, want %v", address, got, want)
		}
	}
}

func TestFetchWebsiteContent_BlocksInternalServer(t *testing.T) {
	requested := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = true
	}))
	defer server.Close()

	for _, address := range []string{server.URL, strings.Replace(server.URL, "127.0.0.1", "localhost", 1)} {
		_, err := NewFetcher().Fetch(context.Background(), address)
		if !errors.Is(err, extraction.ErrBlockedAddress) {
			t.Errorf("%s: expected ErrBlockedAddress, got %v", address, err)
		}
		if !extraction.IsPermanent(err) {
			t.Errorf("%s: blocked address should not be retried", address)
		}
	}
	if requested {
		t.Error("internal server received a request")
	}
}

func TestFetchWebsiteContent_BlocksRedirectToInternalServer(t *testing.T) {
	requested := false
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = true
	}))
	defer internal.Close()
	redirecting := httptest.NewServer(http.RedirectHandler(internal.URL, http.StatusFound))
	defer redirecting.Close()

	// Only the first connection counts as public.
	connections := 0
	fetcher := newFetcher(func(netip.Addr) bool {
		connections++
		return connections == 1
	})

	_, err := fetcher.Fetch(context.Background(), redirecting.URL)
	if !errors.Is(err, extraction.ErrBlockedAddress) {
		t.Errorf("expected ErrBlockedAddress, got %v", err)
	}
	if requested {
		t.Error("internal server received a request")
	}
}
