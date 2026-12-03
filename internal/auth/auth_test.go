package auth

import "testing"

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("pass12345")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !VerifyPassword(h, "pass12345") {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword(h, "wrong") {
		t.Fatal("wrong password accepted")
	}
	if VerifyPassword("garbage", "x") {
		t.Fatal("malformed hash accepted")
	}
}

func TestTokenDistinctAndHex(t *testing.T) {
	a, _, _ := NewToken()
	b, _, _ := NewToken()
	if a == b {
		t.Fatal("tokens must be distinct")
	}
	if len(a) != 64 {
		t.Fatalf("token hex length: %d", len(a))
	}
}
