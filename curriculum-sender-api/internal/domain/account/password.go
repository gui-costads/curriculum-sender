package account

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/domainerr"
)

const (
	minPassword = 12  // characters, not bytes: "ç" counts as one
	maxPassword = 128 // enough for any phrase; hashing huge texts would be a way to overload the server
)

var (
	ErrPasswordShort  = domainerr.New(ErrInvalid, "the password needs at least 12 characters")
	ErrPasswordLong   = domainerr.New(ErrInvalid, "the password can have at most 128 characters")
	ErrPasswordCommon = domainerr.New(ErrInvalid, "the password is too easy to guess: try a phrase with a few unrelated words")
)

// commonWords are the cores of the passwords people pick most, in English
// and Portuguese. Attackers try each one with digits and symbols around it,
// so that is how they are matched too (see core).
var commonWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`
		password passwords passw0rd p@ssword p@ssw0rd passphrase mypassword changeme letmein welcome welcomeback
		administrator admin adminadmin root superuser default secret topsecret trustno1 iloveyou loveyou princess
		sunshine football baseball basketball superman batman spiderman starwars pokemon dragon monkey shadow master
		whatever computer internet google facebook instagram whatsapp linkedin microsoft windows iphone samsung
		qwerty qwertyui qwertyuiop qwertyuiopasdf asdfghjkl asdfghjklzxcvbnm zxcvbnm qazwsx qazwsxedc qazwsxedcrfv
		qweasdzxc qwertyqwerty abcdef abcdefg abcdefgh abcdefghij abcdefghijkl abcdefghijklm abcdefghijklmnopqrstuvwxyz abc
		senha senhas minhasenha senhasegura senhaforte senhasenha senhanova mudar mudarsenha trocarsenha segredo
		administrador usuario teste testes testeteste acesso entrar bemvindo sejabemvindo
		teamo euteamo amor meuamor amorzinho familia minhafamilia jesus jesuscristo jesusteama deusefiel deuseamor
		deusnocomando gracasadeus felicidade esperanca liberdade princesa estrela borboleta chocolate
		brasil brasileiro brasilbrasil flamengo corinthians palmeiras saopaulo santos vasco vascodagama gremio
		internacional cruzeiro botafogo fluminense atleticomineiro futebol
		curriculum curriculumsender curriculum-sender curriculo meucurriculo`) {
		commonWords[w] = true
	}
}

// CheckPassword applies the password rules: length and not being guessable.
// It does not ask for symbols or upper case, which lead to predictable
// passwords ("Senha@123"). The errors never carry the password.
func CheckPassword(password string, e Email) error {
	switch n := utf8.RuneCountInString(password); {
	case n < minPassword:
		return ErrPasswordShort
	case n > maxPassword:
		return ErrPasswordLong
	}
	lower := strings.ToLower(password)
	c := core(lower)
	// An empty core is digits and symbols only, e.g. a date or a phone
	// number; a long random one would be refused too, an accepted cost.
	if c == "" || commonWords[c] || repeats(lower) || lower == e.String() || c == core(e.localPart()) {
		return ErrPasswordCommon
	}
	return nil
}

// core drops digits, symbols and spaces from both ends:
// "!!senha@2026" → "senha".
func core(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
}

// repeats reports a piece of up to 4 characters written over and over
// ("aaaaaaaaaaaa", "abc1abc1abc1").
func repeats(s string) bool {
	r := []rune(s)
	for size := 1; size <= 4; size++ {
		same := true
		for i := size; i < len(r) && same; i++ {
			same = r[i] == r[i-size]
		}
		if same {
			return true
		}
	}
	return false
}
