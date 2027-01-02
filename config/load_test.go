package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

type level string

func (l *level) UnmarshalText(text []byte) error {
	if string(text) != "info" {
		return errors.New(`unknown level "` + string(text) + `": use info`)
	}

	*l = level(text)

	return nil
}

func check(t *testing.T, err error, want ...string) {
	t.Helper()

	if len(want) == 0 {
		if err != nil {
			t.Errorf("got %v", err)
		}

		return
	}

	if err == nil {
		t.Errorf("no error, want %q", want)

		return
	}

	_, got, _ := strings.Cut(err.Error(), ":\n")
	if got != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

type web struct {
	Host string   `toml:"host"`
	Port Env[int] `toml:"port" config:"default=8080"`
	Cert string   `toml:"cert" config:"optional"`
	Key  string   `toml:"key"  config:"optional"`
}

func (w web) Validate() error {
	return Join(
		Check(w.Port.Get() <= 65535, "port", "must be 65535 or less"),
		Check(w.Cert == "" || w.Key != "", "key", "required when cert is set"),
	)
}

type discord struct {
	ID string `toml:"id"`
}

type app struct {
	Token   Secret    `toml:"token"`
	Debug   Env[bool] `toml:"debug"   config:"optional"`
	Web     web       `toml:"web"`
	Discord *discord  `toml:"discord" config:"optional"`
}

func TestLoads(t *testing.T) {
	t.Setenv("TEST_TOKEN", "secret")
	t.Setenv("TEST_PORT", "9000")

	var cfg app

	check(
		t, ParseTOML(
			[]byte(`
		token = "${TEST_TOKEN}"
		web.host = "localhost"
		web.port = "${TEST_PORT}"
		[discord]
		id = "42"
	`), &cfg,
		),
	)

	if cfg.Token.Get() != "secret" || cfg.Web.Host != "localhost" || cfg.Web.Port.Get() != 9000 ||
		cfg.Discord.ID != "42" {
		t.Errorf("got %v", cfg)
	}

	cfg = app{}

	check(t, ParseTOML([]byte("token = 'x'\nDebug = true\nweb = { host = 'h' }"), &cfg))

	if cfg.Web.Port.Get() != 8080 || !cfg.Debug.Get() || cfg.Discord != nil {
		t.Errorf("got %v", cfg)
	}
}

func TestReportsEveryProblem(t *testing.T) {
	check(
		t, ParseTOML(
			[]byte(strings.Join(
				[]string{
					`token = "${TEST_NOT_SET}"`,
					`debug = "maybe"`,
					`tokn = "hunter2"`,
					`[web]`,
					`port = 70000`,
					`cert = "a.pem"`,
					`[discord]`,
					`[databse]`,
					`url = "x"`,
				}, "\n",
			)), new(app),
		),
		"line 1: token: required, but ${TEST_NOT_SET} is not set",
		"line 2: debug: not true or false",
		"line 3: tokn: unknown setting",
		"line 5: web.port: must be 65535 or less",
		"line 8: databse: unknown setting",
		"web.host: required",
		"discord.id: required",
		"web.key: required when cert is set",
	)
}

func TestValuesOfEveryType(t *testing.T) {
	type name string

	type all struct {
		Text     string            `toml:"text"`
		Name     name              `toml:"name"`
		Bool     bool              `toml:"bool"`
		Int      int               `toml:"int"`
		Small    uint8             `toml:"small"`
		Float    float64           `toml:"float"`
		Pointer  *int              `toml:"pointer"`
		List     []string          `toml:"list"`
		Pair     [2]int            `toml:"pair"`
		Map      map[string]string `toml:"map"`
		Any      any               `toml:"any"`
		Time     time.Time         `toml:"time"`
		Level    level             `toml:"level"`
		Duration Duration          `toml:"duration"`
		Size     ByteSize          `toml:"size"`
		NoTag    int
		Number   float64 `                config:"optional"`
		Hidden   func()  `toml:"-"`
		private  int
	}

	t.Setenv("TEST_VALUE", "v")

	var got all

	check(
		t, ParseTOML(
			[]byte(`
		text = "a ${TEST_VALUE} b"
		name = "n"
		bool = false
		int = 0
		small = 0x1F
		float = 1
		pointer = 5
		list = ["${TEST_VALUE}", ""]
		pair = [1, 2]
		map = { key = "${TEST_VALUE}" }
		any = { list = ["${TEST_VALUE}"] }
		time = 2026-12-31T12:00:00Z
		level = "info"
		duration = "1h30m"
		size = "10MiB"
		notag = 3
	`), &got,
		),
	)

	five := 5
	want := all{
		Text:     "a v b",
		Name:     "n",
		Small:    31,
		Float:    1,
		Pointer:  &five,
		List:     []string{"v", ""},
		Pair:     [2]int{1, 2},
		Map:      map[string]string{"key": "v"},
		Any:      map[string]any{"list": []any{"v"}},
		Time:     time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC),
		Level:    "info",
		Duration: Duration(90 * time.Minute),
		Size:     10 * MiB,
		NoTag:    3,
		private:  0,
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	check(
		t, ParseTOML(
			[]byte(strings.Join(
				[]string{
					`text = 1`,
					`name = true`,
					`bool = 1`,
					`int = "${TEST_VALUE}"`,
					`small = 256`,
					`float = "1.5"`,
					`pointer = 1.5`,
					`list = ["${TEST_NOT_SET}"]`,
					`pair = [1]`,
					`map = 1`,
					`any = "${TEST_NOT_SET}"`,
					`time = "now"`,
					`level = "loud"`,
					`duration = 30`,
					`size = "big"`,
					`notag = 2026-12-31`,
					`number = nan`,
				}, "\n",
			)), new(all),
		),
		"line 1: text: not text",
		"line 2: name: not text",
		"line 3: bool: not true or false",
		"line 4: int: not a whole number: use config.Env for a variable here",
		"line 5: small: too large or too small",
		"line 6: float: not a number",
		"line 7: pointer: not a whole number",
		"line 8: list[0]: ${TEST_NOT_SET} is not set",
		"line 9: pair: must have 2 values",
		"line 10: map: not a section",
		"line 11: any: ${TEST_NOT_SET} is not set",
		"line 12: time: not a date and time",
		"line 13: level: unknown level [hidden]: use info",
		"line 14: duration: not a duration, such as 30s or 1h30m",
		"line 15: size: not a size, such as 10MB or 512KiB",
		"line 16: notag: not a whole number",
		"line 17: number: not a number",
	)
}

func TestVariables(t *testing.T) {
	t.Setenv("TEST_VALUE", "${TEST_OTHER}$$")
	t.Setenv("TEST_EMPTY", "")

	for text, want := range map[string]string{
		"pa$$word":                    "pa$$word",
		"$HOME":                       "$HOME",
		"$${TEST_VALUE}":              "${TEST_VALUE}",
		"${TEST_VALUE}":               "${TEST_OTHER}$$", // a variable's own text is left alone
		"${TEST_EMPTY}-${TEST_VALUE}": "-${TEST_OTHER}$$",
	} {
		var cfg struct {
			Text string `toml:"text"`
		}

		check(t, ParseTOML([]byte("text = '"+text+"'"), &cfg))

		if cfg.Text != want {
			t.Errorf("%s: got %q, want %q", text, cfg.Text, want)
		}
	}

	for text, want := range map[string]string{
		"":                "required",
		"${TEST_EMPTY}":   "required",
		"a${TEST_NOPE}":   "required, but ${TEST_NOPE} is not set",
		"${TEST_VALUE":    "has a ${ without a variable name and }: for a real ${, write $${",
		"${TEST:-other}":  "has a ${ without a variable name and }: for a real ${, write $${",
		"${}":             "has a ${ without a variable name and }: for a real ${, write $${",
		"${1TEST} secret": "has a ${ without a variable name and }: for a real ${, write $${",
	} {
		var cfg struct {
			Text string `toml:"text"`
		}

		check(t, ParseTOML([]byte("text = '"+text+"'"), &cfg), "line 1: text: "+want)
	}
}

func TestDefaults(t *testing.T) {
	type config struct {
		Port  Env[int]  `toml:"port"  config:"default=8080"`
		Greet string    `toml:"greet" config:"default=hello, world"`
		Wait  *Duration `toml:"wait"  config:"default=5s"`
		Title string    `toml:"title" config:"optional"`
		Zero  Env[int]  `toml:"zero"`
		Tags  []string  `toml:"tags"`
	}

	for name, file := range map[string]string{
		"left out": "",
		"no value": "port = '${TEST_NOT_SET}'\ngreet = ''\ntitle = ''\nzero = '${TEST_NOT_SET}'",
	} {
		cfg := config{Zero: Value(0), Tags: []string{"a"}, Title: "mine"}
		check(t, ParseTOML([]byte(file), &cfg))

		if cfg.Port.Get() != 8080 || cfg.Greet != "hello, world" || cfg.Wait.Get() != 5*time.Second ||
			cfg.Title != "mine" || cfg.Tags[0] != "a" {
			t.Errorf("%s: got %v", name, cfg)
		}
	}

	cfg := config{Port: Value(1), Zero: Value(1), Tags: []string{"a"}}
	check(t, ParseTOML(nil, &cfg))

	if cfg.Port.Get() != 1 {
		t.Errorf("the tag beat the code: got %v", cfg.Port)
	}

	check(t, ParseTOML([]byte("port = 0\ntags = []"), &cfg))

	if cfg.Port.Get() != 0 || len(cfg.Tags) != 0 {
		t.Errorf("the file didn't beat the defaults: got %v", cfg)
	}
}

type server struct {
	Host string   `toml:"host"`
	Port Env[int] `toml:"port" config:"default=80"`
}

func (s *server) Validate() error {
	return Check(s.Port.Get() > 0, "port", "must be more than 0")
}

func TestListsAndNamedSections(t *testing.T) {
	type config struct {
		Servers []server           `toml:"servers"`
		Regions map[string]*server `toml:"regions"`
	}

	var cfg config

	check(
		t, ParseTOML(
			[]byte(`
		[[servers]]
		host = "a"
		[[servers]]
		host = "b"
		port = 81
		[regions.eu]
		host = "c"
	`), &cfg,
		),
	)

	if len(cfg.Servers) != 2 || cfg.Servers[0].Port.Get() != 80 || cfg.Servers[1].Port.Get() != 81 ||
		cfg.Regions["eu"].Port.Get() != 80 {
		t.Errorf("got %v", cfg)
	}

	check(
		t, ParseTOML(
			[]byte(`
			[[servers]]
			prot = 1
			[[servers]]
			host = "b"
			port = -1
			[regions.eu]
			port = 0
			[regions.us]
			host = "d"
			port = "${TEST_NOT_SET}"
		`), new(config),
		),
		"line 3: servers[0].prot: unknown setting",
		"line 6: servers[1].port: must be more than 0",
		"line 8: regions.eu.port: must be more than 0",
		"servers[0].host: required",
		"regions.eu.host: required",
	)

	check(t, ParseTOML(nil, new(config)), "servers: required", "regions: required")
}

func TestPointerToList(t *testing.T) {
	type server struct {
		Host string
	}

	type config struct {
		List *[]server
		Map  *map[string]server
	}

	check(t, ParseTOML(nil, new(config)), "list: required", "map: required")
	check(t, ParseTOML(nil, &config{List: new([]server), Map: new(map[string]server)}))
}

func TestSecrets(t *testing.T) {
	type config struct {
		Keys Secrets `toml:"keys"`
	}

	t.Setenv("TEST_KEY", "new")

	var cfg config

	check(t, ParseTOML([]byte("keys = ['${TEST_KEY}', 'old']"), &cfg))

	if got := cfg.Keys.Get(); !slices.Equal(got, []string{"new", "old"}) {
		t.Errorf("got %q", got)
	}

	cfg = config{Keys: Secrets{NewSecret("default")}}
	check(t, ParseTOML(nil, &cfg))

	if got := cfg.Keys.Get(); !slices.Equal(got, []string{"default"}) {
		t.Errorf("got %q, want the default", got)
	}

	check(t, ParseTOML(nil, new(config)), "keys: required")
	check(t, ParseTOML([]byte("keys = 'hunter2'"), new(config)), "line 1: keys: not a list")
	check(
		t, ParseTOML([]byte("keys = [\n'hunter2',\n'${TEST_NOT_SET}',\n]"), new(config)),
		"line 3: keys[1]: ${TEST_NOT_SET} is not set",
	)
}

func TestEmptyItems(t *testing.T) {
	cfg := struct {
		Text    map[string]string
		Numbers []int
		Ports   []Env[int]
	}{Text: map[string]string{"a": "default"}}

	check(
		t, ParseTOML([]byte("text.a = ''\nnumbers = [1, '']\nports = ['']"), &cfg),
		"line 2: numbers[1]: not a whole number",
		"line 3: ports[0]: not a whole number",
	)

	if cfg.Text["a"] != "" {
		t.Errorf("got %q, want the file's empty text", cfg.Text["a"])
	}
}

func TestListInsteadOfSingleValue(t *testing.T) {
	check(
		t, ParseTOML(
			[]byte("token = ['${TEST_NOT_SET}']\nname = { a = 'x' }"), new(
				struct {
					Token Secret
					Name  Env[string]
				},
			),
		),
		"line 1: token: not a single value",
		"line 2: name: not a single value",
	)
}

func TestSections(t *testing.T) {
	type inner struct {
		Name  string `toml:"name"`
		Count int    `toml:"count" config:"default=3"`
	}

	type easy struct {
		Count int `toml:"count" config:"default=3"`
	}

	var cfg struct {
		Easy     easy   `toml:"easy"`
		Pointer  *easy  `toml:"pointer"`
		Optional inner  `toml:"optional" config:"optional"`
		Nil      *inner `toml:"nil"      config:"optional"`
	}

	check(t, ParseTOML(nil, &cfg))

	if cfg.Easy.Count != 3 || cfg.Pointer.Count != 3 || cfg.Optional.Count != 3 || cfg.Nil != nil {
		t.Errorf("got %+v", cfg)
	}

	check(t, ParseTOML([]byte("[optional]\n[nil]"), &cfg), "optional.name: required", "nil.name: required")
	check(t, ParseTOML([]byte("easy = 1"), &cfg), "line 1: easy: not a section")

	var required struct {
		Pointer *inner `toml:"pointer"`
	}

	check(t, ParseTOML(nil, &required), "pointer.name: required")
}

type Common struct {
	Name string `toml:"name"`
}

func (c Common) Validate() error {
	return Check(c.Name != "bad", "name", "is bad")
}

func TestEmbedded(t *testing.T) {
	type config struct {
		Common

		Port int `toml:"port"`
	}

	var cfg config

	check(t, ParseTOML([]byte("name = 'a'\nport = 1"), &cfg))

	if cfg.Name != "a" {
		t.Errorf("got %v", cfg)
	}

	check(t, ParseTOML([]byte("name = 'bad'\nport = 1"), new(config)), "line 1: name: is bad")
	check(t, ParseTOML([]byte("port = 1"), new(config)), "name: required")
}

// These stand in for structs from another package.
type cache struct {
	Host     string `config:"not one of ours"`
	MaxConns int
	OnError  func()
	Inner    struct{ Size int }
}

func (c cache) Validate() error {
	return Check(c.MaxConns < 100, "maxconns", "too many")
}

type otherForm struct {
	Host string
}

func (otherForm) Validate(bool) bool { return false }

func TestExternal(t *testing.T) {
	type config struct {
		Cache cache      `toml:"cache" config:"external"`
		Other *otherForm `toml:"other" config:"external"`
	}

	cfg := config{Cache: cache{Host: "default", MaxConns: 500}}
	check(t, ParseTOML(nil, &cfg))

	if cfg.Cache.Host != "default" || cfg.Other != nil {
		t.Errorf("got %v", cfg)
	}

	check(t, ParseTOML([]byte("[cache]\nMAXCONNS = 5\n[other]\nhost = 'a'"), &cfg))

	if cfg.Cache.Host != "default" || cfg.Cache.MaxConns != 5 || cfg.Other.Host != "a" {
		t.Errorf("got %v", cfg)
	}

	check(
		t, ParseTOML([]byte("[cache]\nmaxconns = 500\nhots = 'a'\nonerror = 1"), &cfg),
		"line 2: cache.maxconns: too many",
		"line 3: cache.hots: unknown setting",
		"line 4: cache.onerror: func() can't be a setting",
	)
}

type endlessParent struct {
	Parent *endlessChild
}

type endlessChild struct {
	Child endlessParent `config:"optional"`
}

type loop struct {
	Next *loop `toml:"next"`
}

type wrongForm struct {
	Name string `toml:"name" config:"optional"`
}

func (wrongForm) Validate() bool { return true }

func TestTagMistakes(t *testing.T) {
	for name, test := range map[string]struct {
		cfg  any
		want string
	}{
		"misspelled rule": {
			new(
				struct {
					Name string `config:"optinal"`
				},
			),
			`Name: unknown rule "optinal": use optional, external, or default=value`,
		},
		"wrong default": {
			new(
				struct {
					Port Env[int] `config:"default=ten"`
				},
			),
			`port: default "ten" is not a whole number`,
		},
		"empty default": {
			new(
				struct {
					Name string `config:"default="`
				},
			),
			"Name: empty default: use optional instead",
		},
		"default list": {
			new(
				struct {
					Tags []string `config:"default=a"`
				},
			),
			"tags: a default only works on a single value: set it in code before loading",
		},
		"external value": {
			new(
				struct {
					Name string `config:"external"`
				},
			),
			"name: external only works on a struct",
		},
		"inside a list": {
			new(
				struct {
					Servers []struct {
						Name string `config:"optinal"`
					}
				},
			),
			`servers.Name: unknown rule "optinal": use optional, external, or default=value`,
		},
		"unsupported type": {
			new(struct{ OnError func() }),
			`onerror: func() can't be a setting: tag it toml:"-"`,
		},
		"embedded with a rule": {
			new(
				struct {
					Common `config:"optional"`
				},
			),
			"Common: an embedded struct needs a toml name to have a config tag",
		},
		"embedded pointer": {
			new(struct{ *Common }),
			"Common: an embedded pointer needs a toml name",
		},
		"endless section": {new(loop), "next: a section inside itself must be an optional pointer"},
		"endless optional section": {
			new(endlessParent), "parent.child: a section inside itself must be an optional pointer",
		},
		"wrong Validate": {
			new(
				struct {
					Web wrongForm `config:"optional"`
				},
			),
			"web: Validate must be func() error, not func() bool",
		},
	} {
		t.Run(name, func(t *testing.T) { check(t, ParseTOML(nil, test.cfg), test.want) })
	}

	for _, cfg := range []any{nil, app{}, (*app)(nil), new(string)} {
		if err := ParseTOML(nil, cfg); err == nil {
			t.Errorf("%T: no error", cfg)
		}
	}
}

func TestErrorsHideSecrets(t *testing.T) {
	t.Setenv("TEST_TOKEN", "hunter2")

	for _, file := range []string{
		"token = 'hunter2'\ntoken = 'hunter2'",
		"token = 'hunter2\nweb = 1",
		"token = hunter2",
		"token = 'hunter2'\ntokn = 'hunter2'",
		"debug = '${TEST_TOKEN}'\ntoken = '${TEST_TOKEN}'",
		"web.port = '${TEST_TOKEN}'\ntoken = ['${TEST_TOKEN}']",
	} {
		err := ParseTOML([]byte(file), new(app))
		if err == nil || strings.Contains(err.Error(), "hunter") || !strings.Contains(err.Error(), "line ") {
			t.Errorf("%q: got %v", file, err)
		}
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	other := filepath.Join(dir, "app.conf")
	missing := filepath.Join(dir, "missing.toml")

	for _, name := range []string{path, other} {
		if err := os.WriteFile(name, []byte("name = 'a'"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	type config struct {
		Name string `toml:"name"`
	}

	check(t, Load(path, new(config)))
	check(t, LoadTOML(other, new(config)))

	if err := Load(other, new(config)); err == nil {
		t.Error("unknown extension: no error")
	}

	if err := Load(missing, new(config)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: got %v", err)
	}

	check(t, Load(missing, &config{Name: "a"}, WithDefaultsIfMissing()))
	check(t, Load(missing, new(config), WithDefaultsIfMissing()), "name: required")
}

func TestValidators(t *testing.T) {
	broken := errors.New("broken")

	cfg := app{Token: NewSecret("x"), Web: web{Host: "h"}}

	err := ParseTOML(
		nil, &cfg,
		WithValidator(func() error { return Required("web.cert", cfg.Web.Cert) }),
		WithValidator(func() error { return Join(Field("web", Join(Field("key", broken), nil)), broken) }),
		WithValidator(func() error { return nil }),
	)

	check(t, err, "web.cert: required", "web.key: broken", "broken")

	if !errors.Is(err, broken) {
		t.Errorf("%v doesn't have the app's own error", err)
	}
}

func TestWrongKindIsReportedOnce(t *testing.T) {
	type config struct {
		Web     web               `toml:"web"`
		Pointer *web              `toml:"pointer"`
		Servers []server          `toml:"servers"`
		Names   map[string]string `toml:"names"`
	}

	cfg := config{Servers: []server{{Port: Value(-1)}}}
	check(
		t, ParseTOML([]byte("web = 1\npointer = 1\nservers = 1\nnames = 1"), &cfg),
		"line 1: web: not a section",
		"line 2: pointer: not a section",
		"line 3: servers: not a list",
		"line 4: names: not a section",
	)
}

func TestNamesInAnyCase(t *testing.T) {
	check(
		t, ParseTOML([]byte("TOKEN = 'x'\n[Web]\nHost = 'h'\nPort = 70000\nCert = 1"), new(app)),
		"line 4: web.port: must be 65535 or less",
		"line 5: web.cert: not text",
	)
}

func TestErrorWithItsOwnText(t *testing.T) {
	broken := errors.New("broken")
	err := ParseTOML(
		nil,
		new(struct{}),
		WithValidator(func() error { return fmt.Errorf("cache: %w", Field("host", broken)) }),
	)

	check(t, err, "cache: host: broken")

	if !errors.Is(err, broken) {
		t.Errorf("%v doesn't have the app's own error", err)
	}
}

func TestLines(t *testing.T) {
	lines := findLines(
		[]byte(`# comment
"a b" = 1
grid = [
  # comment
  [1,
   2],
]
points = [
  {x = 1},
  {x = 2, y.z = 3},
]
[[servers]]
[[servers.ports]]
name = "a"
[[servers]]
[[servers.ports]]
name = "b"
[web.tls]
cert = "c"
`),
	)

	for path, want := range map[string]int{
		"a b": 2, "grid": 3, "grid[0]": 3, "grid[0][1]": 6, "points[1]": 10, "points[1].y.z": 10,
		"servers": 12, "servers[0].ports[0].name": 14, "servers[1]": 15, "servers[1].ports[0].name": 17,
		"web": 18, "web.tls.cert": 19, "missing": 0,
	} {
		if got := lines[path]; got != want {
			t.Errorf("%s: got line %d, want %d", path, got, want)
		}
	}
}
