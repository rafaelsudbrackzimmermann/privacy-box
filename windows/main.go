package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

func diagnostic(w io.Writer) {
	t := time.Now()
	msg := func(m string) { fmt.Fprintln(w, time.Since(t).Round(time.Second), m) }
	if !lab {
		if e := probe(); e != nil {
			msg(e.Error())
			return
		}
		msg("PASS AppContainer - leitura interna OK, escrita, arquivo externo e TCP local bloqueados")
	}
	e := run(context.Background(), demoFiles(), true, msg, func(ctx context.Context, v *vm) error {
		msg("API OK " + v.version)
		ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		code, b, e := v.request(ctx, "GET", "/", "")
		msg(fmt.Sprint("WEB ", code, " ", len(b), " ", e == nil && strings.Contains(string(b), "app_bg.wasm")))
		code, b, e = v.request(ctx, "POST", "/api/session", "{}")
		msg(fmt.Sprint("SESSION ", code, " ", e == nil && strings.Contains(string(b), "ses_")))
		var ses struct {
			Data struct {
				ID       string `json:"id"`
				Location struct{ Directory string } `json:"location"`
			} `json:"data"`
		}
		if json.Unmarshal(b, &ses) == nil {
			msg(fmt.Sprint("WORKSPACE ", ses.Data.Location.Directory, " ", strings.HasPrefix(ses.Data.Location.Directory, "/workspace/p")))
		}
		code, b, e = v.request(ctx, "GET", "/api/model/default", "")
		msg(fmt.Sprint("MODEL_DEFAULT ", code, " ", e == nil && strings.Contains(string(b), "opencode")))
		code, b, e = v.request(ctx, "GET", "/api/provider/opencode", "")
		msg(fmt.Sprint("PROVIDER ", code, " ", e == nil && strings.Contains(string(b), "opencode")))
		code, b, e = v.request(ctx, "GET", "/api/integration", "")
		msg(fmt.Sprint("INTEGRATIONS ", code, " ", e == nil && strings.Contains(string(b), `"kilo"`)))
		return nil
	})
	if e != nil {
		msg(e.Error())
	}
	msg("Fim")
}

func main() {
	child()
	if len(os.Args) == 2 && os.Args[1] == "--diagnostico" {
		diagnostic(os.Stdout)
		return
	}
	if e := gui(); e != nil {
		alert(e.Error())
	}
}
