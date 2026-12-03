package middleware

import (
	"net/http"
	"strings"
	"testing"
)

/**
* Vectores fijos de la huella del token. La ingesta de catalog (catalog/api/internal/models/telemetry,
* TestTokenHashVector) prueba los mismos valores con su copia de la función: si cambian aquí, cambian allá.
**/
var tokenHashVectors = map[string]string{
	"Bearer abc.def.ghi": "6559e90b5dd57405",
	"abc.def.ghi":        "6559e90b5dd57405",
	"bearer   xyz ":      "3608bca1e44ea6c4",
	"":                   "",
	"Bearer ":            "",
	"  bearer  ":         "",
}

/**
* TestTokenHash
* @param t *testing.T
**/
func TestTokenHash(t *testing.T) {
	for token, want := range tokenHashVectors {
		if got := TokenHash(token); got != want {
			t.Errorf("TokenHash(%q) = %q, quiero %q", token, got, want)
		}
	}
	if len(TokenHash("x")) != TOKEN_HASH_LEN {
		t.Errorf("largo de la huella distinto de TOKEN_HASH_LEN")
	}
}

/**
* TestMetricsToJsonSinToken: El evento telemetry lleva token_hash y nunca el token.
* @param t *testing.T
**/
func TestMetricsToJsonSinToken(t *testing.T) {
	r, err := http.NewRequest(http.MethodGet, "/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer abc.def.ghi")
	m := &Metrics{TokenHash: TokenHash(r.Header.Get("Authorization"))}
	data := m.ToJson()
	if _, ok := data["token"]; ok {
		t.Errorf("el evento no debe llevar token: %v", data)
	}
	if data.Str("token_hash") != "6559e90b5dd57405" {
		t.Errorf("token_hash = %q", data.Str("token_hash"))
	}
	if strings.Contains(data.ToString(), "abc.def.ghi") {
		t.Errorf("el token aparece en el evento")
	}
}
