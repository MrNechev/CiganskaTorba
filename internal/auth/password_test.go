package auth

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestArgon2idRoundTrip(t *testing.T) {
	h, err := HashPassword("s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := VerifyHash(h, "s3cret"); !ok || err != nil {
		t.Fatalf("verify failed: %v %v", ok, err)
	}
	if ok, _ := VerifyHash(h, "wrong"); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestBcrypt(t *testing.T) {
	b, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if ok, err := VerifyHash(string(b), "pw"); !ok || err != nil {
		t.Fatalf("bcrypt verify failed: %v %v", ok, err)
	}
	if ok, _ := VerifyHash(string(b), "nope"); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestMalformed(t *testing.T) {
	for _, h := range []string{"plain", "$argon2id$v=19$bad", "$argon2id$v=19$m=1,t=1,p=1$!!$!!"} {
		if ok, err := VerifyHash(h, "x"); ok || err == nil {
			t.Errorf("%q: expected error", h)
		}
	}
}
