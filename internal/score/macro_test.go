package score

import (
	"reflect"
	"strings"
	"testing"
)

// TestMacro checks each song with macros against the same song written
// out by hand.
func TestMacro(t *testing.T) {
	const voices = "voice arp saw adsr 0 0 1 0\nvoice basso saw adsr 0 0 1 0\n"
	tests := []struct {
		name   string
		macros string
		plain  string
	}{
		{
			name: "parameters, comments and blank lines",
			macros: `
macro accordo(nome, r, t, q)   # un arpeggio
  pattern $nome  $r $t $q $t  $r $t $q $t

  pattern b-$nome  $r - $r -  $r - $r -   # $altro: nei commenti non conta
end
accordo(am, a3, c4, e4)
accordo( fa ,f3,a3,c4 )
track arp am fa
`,
			plain: `
pattern am  a3 c4 e4 c4  a3 c4 e4 c4
pattern b-am  a3 - a3 -  a3 - a3 -
pattern fa  f3 a3 c4 a3  f3 a3 c4 a3
pattern b-fa  f3 - f3 -  f3 - f3 -
track arp am fa
`,
		},
		{
			name: "an argument with spaces and transformations",
			macros: `
macro p(nome, passi)
  pattern $nome $passi
end
macro due(voce, a, b)
  track $voce $a $b
end
p(x, c4 - - -  e4 - - -)
due(arp, x, x(+2,rev)*2)
`,
			plain: `
pattern x c4 - - - e4 - - -
track arp x x(+2,rev)*2
`,
		},
		{
			name: "no parameters, a macro calling another, a call in a section",
			macros: `
macro ritmo()
  pattern r c3 - c3 - c3 - c3 -
end
macro tracce(v)
  track $v r*2
end
ritmo()
section a
  tracce(arp)
  tracce(basso)
end
arrangement a
`,
			plain: `
pattern r c3 - c3 - c3 - c3 -
section a
  track arp r*2
  track basso r*2
end
arrangement a
`,
		},
		{
			name: "a macro that makes sections and an instrument",
			macros: `
macro strofa(nome, nota)
  pattern p-$nome $nota - - - - - - -
  section $nome
    track arp p-$nome
  end
end
macro strumento(nome)
  instrument $nome
    partial sine
    adsr 0 0 1 0
  end
end
strofa(s1, c4)
strofa(s2, d4)
strumento(campana)
arrangement s1 s2*2
`,
			plain: `
pattern p-s1 c4 - - - - - - -
section s1
  track arp p-s1
end
pattern p-s2 d4 - - - - - - -
section s2
  track arp p-s2
end
instrument campana
  partial sine
  adsr 0 0 1 0
end
arrangement s1 s2*2
`,
		},
	}
	for _, tt := range tests {
		got, err := Parse("test.mus", strings.NewReader(voices+tt.macros))
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		want, err := Parse("test.mus", strings.NewReader(voices+tt.plain))
		if err != nil {
			t.Fatalf("%s, written out: %v", tt.name, err)
		}
		got.Origins, want.Origins = nil, nil // the lines differ
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got  %+v\n want %+v", tt.name, got, want)
		}
	}
}

func TestMacroInLibrary(t *testing.T) {
	files := map[string]string{
		"brano.mus": voice("arp") +
			"use lib.mus as l\n" +
			"l.accordo(am, a3)\n" +
			"track arp am l.uno\n",
		"lib.mus": "macro accordo(nome, r)\n  pattern $nome $r - - - - - - -\nend\n" +
			"accordo(uno, c4)\n", // a library calls its own macros without prefix
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := s.Tracks[0].Patterns, []string{"am", "l.uno"}; !reflect.DeepEqual(got, want) {
		t.Errorf("track patterns %v, want %v", got, want)
	}
}

func TestMacroErrors(t *testing.T) {
	const voice = "voice arp saw adsr 0 0 1 0\n"
	const m = "macro p(nome, nota)\n  pattern $nome $nota - - - - - - -\nend\n" // lines 1-3
	tests := []struct {
		input string
		want  string
	}{
		{"macro", "test.mus:1: usage: macro NAME(param, ...)"},
		{"macro p", "test.mus:1: usage: macro NAME(param, ...)"},
		{"macro p(a", "test.mus:1: usage: macro NAME(param, ...)"},
		{"macro (a)\nend", `test.mus:1: invalid macro name ""`},
		{"macro a.b(x)\nend", `test.mus:1: invalid macro name "a.b"`},
		{"macro track(x)\nend", `test.mus:1: invalid macro name "track": it is a keyword`},
		{"macro p(a-b)\nend", `test.mus:1: invalid parameter "a-b"`},
		{"macro p(a, a)\nend", `test.mus:1: parameter "a" repeated`},
		{"macro p(a,)\nend", `test.mus:1: usage: macro NAME(param, ...)`},
		{"macro p(a)\nend", `test.mus:2: macro "p" is empty`},
		{"macro p(a)\n  pattern $b\nend", `test.mus:2: unknown parameter $b in macro "p"`},
		{"macro p(a)\n  pattern $ x\nend", `test.mus:2: unknown parameter $ in macro "p"`},
		{"macro p(a)\n  macro q(b)\nend", `test.mus:2: macro inside macro "p": missing end`},
		{"macro p(a)\n  pattern $a\nend x", "test.mus:3: usage: end"},
		{"\nmacro p(a)\n  pattern $a\n", `test.mus:2: macro "p" without end`},
		{"macro p(a)\n  section $a\n  end\n", `test.mus:1: macro "p" without end`},
		{m + m, `test.mus:4: macro "p" already defined`},
		{m + "q(a, b)", `test.mus:4: unknown macro "q"`},
		{m + "p(a)", `test.mus:4: macro "p" takes 2 arguments, got 1`},
		{m + "p(a, b, c)", `test.mus:4: macro "p" takes 2 arguments, got 3`},
		{m + "p(a, )", `test.mus:4: empty argument in "p(a, )"`},
		{m + "p(a, b", `test.mus:4: invalid macro call "p(a, b"`},
		{m + "p(a, h4)", `test.mus:2: invalid note "h4" (in macro p called at test.mus:4)`},
		{"macro a()\n  b()\nend\nmacro b()\n  a()\nend\na()",
			`test.mus:5: macro "a" calls itself (in macro b called at test.mus:2) (in macro a called at test.mus:7)`},
		{voice + "pattern r" + rests + "section s\n  macro q(a)\n",
			"test.mus:4: macro not allowed inside a section"},
		{"instrument i\n  macro q(a)\n", "test.mus:2: macro not allowed inside an instrument"},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil {
			t.Errorf("%q: want error %q, got none", tt.input, tt.want)
			continue
		}
		if !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %q\n want %q", tt.input, err, tt.want)
		}
	}

	// An error in a library macro says where the macro is and where the
	// call is.
	files := map[string]string{
		"brano.mus": "use lib as l\nl.p(x)\n",
		"lib.mus":   "macro p(n)\n  pattern $n h4\nend\n",
	}
	_, err := Load("brano.mus", memory(files), nil)
	want := `lib.mus:2: invalid note "h4" (in macro l.p called at brano.mus:2)`
	if err == nil || err.Error() != want {
		t.Errorf("library macro:\n got  %v\n want %q", err, want)
	}
}
