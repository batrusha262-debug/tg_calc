package postgres

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestExpiryAndLimits(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated TEST_DATABASE_URL")
	}
	ctx := t.Context()
	s, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id := time.Now().UnixMicro()
	ticket := fmt.Sprint("expiry-", id)
	if err = s.Pair(ctx, ticket, ticket, "123456"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Claim(ctx, ticket, id); err != nil {
		t.Fatal(err)
	}
	const query string = `UPDATE family.devices SET expires_at = now() - interval '1 minute' WHERE ticket_hash = $1`
	if _, err = s.pool.Exec(ctx, query, digest(ticket)); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Confirm(ctx, ticket, id); err != nil || ok {
		t.Fatalf("expired pairing accepted: %v", err)
	}
	for _, expected := range []bool{true, true, false} {
		if ok, err := s.Allow(ctx, ticket, 2); err != nil || ok != expected {
			t.Fatalf("limit result %v, %v", ok, err)
		}
	}
}
