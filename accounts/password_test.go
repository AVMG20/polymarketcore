package accounts

import "testing"

// These hashes were made by better-auth (@better-auth/utils/password) in the
// Nuxt hub, the second from a password that NFKC normalisation changes.
func TestPasswordsHashedByBetterAuthVerify(t *testing.T) {
	cases := []struct{ password, hash string }{
		{"correct horse battery staple", "b299931258306a0eb1f160af50d5399f:20bb59dbe4233fafafb2a9b45924422a94ac1f40e317099468b25e22f18c3364c0d3fdd4afcac41d48a2120bc32481aa9c2b771b7c86d782cda6561e659b1a80"},
		{"ﬁancé", "b989958dbbff13a2ced45f550e6eeb7c:2065b08e2e3ee48a6b1d9a9ea446a159b05849434634ce430fcf1fbebb92819194605e1079884edefb693fe65d5073c91119fd47410ee1fc128d67cb2a4ea2cf"},
	}
	for _, c := range cases {
		if !VerifyPassword(c.hash, c.password) {
			t.Errorf("%q does not verify against better-auth's hash", c.password)
		}
		if VerifyPassword(c.hash, c.password+"x") {
			t.Errorf("a wrong password verified")
		}
	}
}

func TestNewHashesUseBetterAuthsFormat(t *testing.T) {
	hash, err := HashPassword("hunter2hunter2")
	if err != nil {
		t.Fatal(err)
	}
	if len(hash) != 161 || hash[32] != ':' {
		t.Fatalf("hash %q is not <32 hex>:<128 hex>", hash)
	}
	if !VerifyPassword(hash, "hunter2hunter2") {
		t.Fatal("new hash does not verify")
	}
}
