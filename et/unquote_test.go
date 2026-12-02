package et

import "testing"

func TestUnquoteEscapesSingleQuote(t *testing.T) {
	got := Unquote(`1' or '1'='1`)
	want := `'1'' or ''1''=''1'`
	if got != want {
		t.Errorf("Unquote = %v; se esperaba %s", got, want)
	}
}

func TestUnquotePlainString(t *testing.T) {
	got := Unquote("cesar")
	want := `'cesar'`
	if got != want {
		t.Errorf("Unquote = %v; se esperaba %s", got, want)
	}
}

func TestUnquoteDoesNotTouchInt(t *testing.T) {
	if got := Unquote(30); got != 30 {
		t.Errorf("Unquote(30) = %v; se esperaba 30", got)
	}
}

func TestUnquoteEscapesSingleQuoteInJson(t *testing.T) {
	got := Unquote(Json{"name": "x'y"})
	want := `'{"name":"x''y"}'`
	if got != want {
		t.Errorf("Unquote(Json) = %v; se esperaba %s", got, want)
	}
}

func TestUnquoteEscapesSingleQuoteInMap(t *testing.T) {
	got := Unquote(map[string]interface{}{"name": "x'y"})
	want := `'{"name":"x''y"}'`
	if got != want {
		t.Errorf("Unquote(map) = %v; se esperaba %s", got, want)
	}
}

func TestUnquoteJsonWithoutQuoteUnchanged(t *testing.T) {
	got := Unquote(Json{"name": "cesar"})
	want := `'{"name":"cesar"}'`
	if got != want {
		t.Errorf("Unquote(Json) sin comilla = %v; se esperaba %s", got, want)
	}
}

func TestToQuoteEscapesSingleQuote(t *testing.T) {
	got := Json{"name": "x'y"}.ToQuote()
	want := `{"name":"x''y"}`
	if got != want {
		t.Errorf("Json.ToQuote() = %v; se esperaba %s", got, want)
	}
}
