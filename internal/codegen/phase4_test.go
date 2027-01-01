package codegen

import (
	"strings"
	"testing"
)

const phase4Program = `a User has
    Id number
    Name text
    Email text
    IsAdmin = no

to User.describe
    give "[Name] ([Email])"

to User.rename new_name text
    Name = new_name

to total_of first number, second number returns number
    give first + second

to divide a decimal, b decimal
    if b = 0 then fail "Cannot divide by zero"
    give a / b

ali = User Id 1, Name "Ali", Email "ali@example.com"
say ali.describe
ali.rename "Zain"
total = total_of 10, 25
expect total = 35
try
    answer = divide 10.0, 0.0
    say answer
catch problem
    say "Caught: [problem]"
safe = divide 10.0, 2.0 or else 0.0
say safe
age = number from ask "Age? " or else 0
say age
`

func TestGenerateTasksGroupsAndMethods(t *testing.T) {
	out := generate(t, phase4Program)
	for _, want := range []string{
		"type User struct {",
		"`json:\"id\"`",
		"`json:\"is_admin\"`",
		"func (user User) describe() string {",
		"return user.Name",
		"func (user *User) rename(new_name string) {",
		"user.Name = new_name",
		"func total_of(first int, second int) int {",
		`ali := User{Id: 1, Name: "Ali", Email: "ali@example.com", IsAdmin: false}`,
		"ali.rename(\"Zain\")",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateFailuresTryAndOrElse(t *testing.T) {
	out := generate(t, phase4Program)
	for _, want := range []string{
		"func divide(a float64, b float64) (float64, error) {",
		`return 0, errors.New("Cannot divide by zero")`,
		"goto _tricksCatch",
		"problem := _tricksProblem",
		"func() (float64, error) {",
		"expectation failed in main.trx on line",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateAskAndConversions(t *testing.T) {
	out := generate(t, phase4Program)
	for _, want := range []string{
		`"bufio"`,
		"var tricksInput = bufio.NewReader(os.Stdin)",
		`tricksAsk("Age? ")`,
		"tricksNumberFromText(",
		"strconv.Atoi",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateHoistedGlobal(t *testing.T) {
	out := generate(t, "count = 0\n\nto bump\n    add 1 to count\n\nbump\nsay count\n")
	for _, want := range []string{
		"var count int",
		"func bump() {",
		"count += 1",
		"\tcount = 0\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "count := 0") {
		t.Errorf("hoisted global declared again in main:\n%s", out)
	}
}

func TestGenerateListOfGroupsAndElementMethod(t *testing.T) {
	source := `a User has
    Name text
    Score = 0

to User.award points number
    add points to Score

users = [User Name "Ali", User Name "Zain"]
users[2].award 10
say users[2].Score
`
	out := generate(t, source)
	for _, want := range []string{
		`[]User{User{Name: "Ali", Score: 0}, User{Name: "Zain", Score: 0}}`,
		"tricksSetAt(users, 2,",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateRuntimeFailureOrElse(t *testing.T) {
	out := generate(t, "capitals = [\"France\" = \"Paris\"]\nsay capitals[\"Spain\"] or else \"unknown\"\n")
	if !strings.Contains(out, "tricksMapAtErr(capitals, \"Spain\")") {
		t.Errorf("generated Go:\n%s", out)
	}
}
