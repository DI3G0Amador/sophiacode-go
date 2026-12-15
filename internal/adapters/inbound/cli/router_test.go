package cli

import (
	"testing"
)

func TestExNoArgs(t *testing.T) {
	cases := []struct {
		name, want string
		args       []string
		wantErr    bool
	}{
		{"Valid init command", "200", []string{"init"}, false},
		{"Valid comand init with two parameters", "200", []string{"init", "-- force"}, false},
		{"Empty argument list", "", []string{}, true},
		{"Unknown command", "", []string{"potato"}, true},
		{"Empty argument", "", []string{""}, true},
	}
	for _, c := range cases {

		t.Run(c.name, func(t *testing.T) {
			got, err := Execute(c.args)
			if c.wantErr {
				if err == nil {
					t.Error("Esperava erro, veio vazio")
				}
				if got != c.want {
					t.Errorf("Esperava %s, veio %s", c.want, got)
				}
			}
		})
	}
}
