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
