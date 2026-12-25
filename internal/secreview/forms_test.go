package secreview

import (
	"slices"
	"strings"
	"testing"
)

// The common ways a project takes something from outside are entries.
func TestTake_CommonForms(t *testing.T) {
	goFile := func(imports, body string) map[string]string {
		return map[string]string{"go.mod": "module ex.com/m\n", "a.go": "package m\n\nimport (\n" + imports + ")\n\n" + body}
	}
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"go: a server with one function": {goFile("\t\"net/http\"\n", `func Main() {
	http.ListenAndServe(":1", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv := &http.Server{Handler: http.HandlerFunc(all)}
	srv.ListenAndServe()
}

func all(w http.ResponseWriter, r *http.Request) {}
`), []string{"http / | a.go:8 | ex.com/m.Main", "http / | a.go:9 | ex.com/m.all"}},
		"go: messages": {goFile("\t\"github.com/aws/aws-lambda-go/lambda\"\n\t\"github.com/nats-io/nats.go\"\n", `func Main(nc *nats.Conn) {
	lambda.Start(handle)
	nc.Subscribe("orders.new", func(m *nats.Msg) {})
}

func handle(x string) error { return nil }
`), []string{"message lambda | a.go:9 | ex.com/m.handle", "message orders.new | a.go:10 | ex.com/m.Main"}},
		"go: arguments": {goFile("\t\"github.com/spf13/pflag\"\n", "func Main() { pflag.Parse() }\n"), []string{"command main | a.go:7 | ex.com/m.Main"}},
		"node's own server": {map[string]string{"a.js": "const http = require('http')\nhttp.createServer((req, res) => {})\nhttp.createServer(all)\nhttp.createServer(app)\nfunction all(req, res) {}\n"},
			[]string{"http / | a.js:2 | ", "http / | a.js:3 | a.js::all"}},
		"handlers by their export": {map[string]string{"a.ts": "export const handler = async (event) => {}\n", "b.ts": "export default {\n  fetch(req) {}\n}\n", "c.ts": "Bun.serve({ fetch: (req) => {} })\n",
			"api/d.ts": "export default function run(req, res) {}\n", "api/client.ts": "export default function call(id) {}\n"},
			[]string{"message handler | a.ts:1 | a.ts::handler", "http /d | api/d.ts:1 | api/d.ts::run", "http / | b.ts:2 | b.ts::fetch", "http / | c.ts:1 | "}},
		"routes as values": {map[string]string{"a.ts": "const app = fastify()\napp.route({ method: 'POST', url: '/x', preHandler: check, handler: async (r) => {} })\nconst api = new Hono()\napi.on('PUT', '/y', (c) => {})\napi.on(['GET', 'POST'], '/' + part, (c) => {})\napi.on('GET', ['/a', '/b'], (c) => {})\nbus.on('READY', one, two)\nconst part = 'z'\nfunction check(r) {}\n"},
			[]string{"http POST /x | a.ts:2 | ", "http PUT /y | a.ts:4 | ", "http (several) /z | a.ts:5 | ", "message READY | a.ts:7 | "}},
		"nest": {map[string]string{"a.ts": `import { Controller, Get, Post, UseGuards } from '@nestjs/common'
import { AuthGuard } from './guard'
@Controller('orders')
@UseGuards(AuthGuard)
export class Orders {
  @Get()
  list() {}

  @Post(':id/pay')
  @Roles('admin')
  async pay(@Body() b: Pay) { return pay(b) }

  helper() {}

  @MessagePattern('order.new')
  onNew(m) {}
}
function pay(b) {}
`, "guard.ts": "@Injectable()\nexport class AuthGuard {\n  canActivate(c) { return true }\n}\n"},
			[]string{"http GET /orders | a.ts:6 | a.ts::Orders.list", "http POST /orders/:id/pay | a.ts:9 | a.ts::Orders.pay", "message order.new | a.ts:15 | a.ts::Orders.onNew"}},
		"actions of a server": {map[string]string{"a.ts": "'use server'\nexport async function save(x) {}\nexport const drop = async (x) => {}\nfunction own() {}\n",
			"b.tsx": "export function Page() {\n  async function send(f) {\n    'use server'\n    f()\n  }\n  return <form action={send} />\n}\n", "app/routes/orders.tsx": "export async function action({ request }) {}\nexport const loader = () => {}\n"},
			[]string{"rpc save | a.ts:2 | a.ts::save", "rpc drop | a.ts:3 | a.ts::drop", "http action /orders | app/routes/orders.tsx:1 | app/routes/orders.tsx::action", "http loader /orders | app/routes/orders.tsx:2 | app/routes/orders.tsx::loader",
				"rpc send | b.tsx:3 | b.tsx::send"}},
		"procedures and resolvers": {map[string]string{"a.ts": "export const r = router({\n  list: publicProcedure.input(z).query(({ ctx }) => {}),\n  drop: adminProcedure.mutation(drop),\n})\nfunction drop() {}\nconst resolvers = {\n  Query: { orders: () => {},\n    me() {} },\n  Date: other,\n}\n"},
			[]string{"rpc list | a.ts:2 | ", "rpc drop | a.ts:3 | a.ts::drop", "rpc Query.orders | a.ts:7 | ", "rpc Query.me | a.ts:8 | a.ts::me"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			wantLines(t, entryLines(take(t, factsOf(t, c.files))), c.want)
		})
	}
}

// The guards of a class are before all its methods.
func TestPack_GuardsOfAClass(t *testing.T) {
	files := map[string]string{"package.json": `{"dependencies": {"@nestjs/common": "1"}}`,
		"a.ts":     "import { Controller, Get, UseGuards } from '@nestjs/common'\nimport { AuthGuard } from './guard'\n@Controller('orders')\n@UseGuards(AuthGuard)\nexport class Orders {\n  @Get('x')\n  list() {}\n}\n",
		"guard.ts": "export class AuthGuard {\n  canActivate(c) { return true }\n}\n"}
	p := packOf(t, factsOf(t, files), "GET /orders/x", 4000)
	wantLines(t, partNames(p), []string{"a.ts:6 Orders.list", "a.ts:3 Orders", "guard.ts:1 AuthGuard"})
	if !p.Whole() {
		t.Errorf("unsure %v", p.Unsure)
	}
	files["main.ts"] = "app.useGlobalGuards(new Other())\n"
	if p = packOf(t, factsOf(t, files), "GET /orders/x", 4000); p.Whole() {
		t.Error("a guard of the whole application is not told")
	}
}

// What nothing here has rules for is told: the framework by its name, and what
// can do harm and no entry leads to by its place.
func TestTake_WhatIsNotReadIsTold(t *testing.T) {
	inv := take(t, factsOf(t, map[string]string{
		"go.mod":  "module ex.com/m\n",
		"a.go":    "package m\n\nimport (\n\t\"os/exec\"\n\n\t\"github.com/graphql-go/graphql\"\n)\n\nvar schema graphql.Schema\n\nfunc run(s string) {\n\texec.Command(s).Run()\n\texec.Command(s).Start()\n}\n",
		"jobs.ts": "import { exec } from 'child_process'\nimport { Worker } from 'bullmq'\nimport type { Request } from 'express'\nnew Worker('q', async (job) => { exec(job.data) })\n",
		"cron.ts": "@Injectable()\nexport class Jobs {\n  @Cron('* * *')\n  clean() {}\n}\n",
		// A controller an entry leads to is read.
		"ctl.js":    "const express = require('express')\nexports.list = function (req, res) { new Function(req.body)() }\n",
		"routes.js": "const express = require('express')\nconst ctl = require('./ctl')\nconst app = express()\napp.get('/x', ctl.list)\n",
	}))
	want := map[string]int{"graphql-go": 1, "bullmq": 1, "@Cron": 1}
	if len(inv.Unread) != len(want) || inv.Unread["graphql-go"] != 1 || inv.Unread["bullmq"] != 1 || inv.Unread["@Cron"] != 1 {
		t.Errorf("unread %v, want %v", inv.Unread, want)
	}
	if want := []Place{{"a.go", 12, 12}, {"jobs.ts", 4, 4}}; !slices.Equal(inv.Loose, want) {
		t.Errorf("loose %v, want %v", inv.Loose, want)
	}
	if !slices.ContainsFunc(inv.Sinks, func(s Sink) bool { return s.Kind == "run" && s.At.File == "ctl.js" }) {
		t.Errorf("sinks %v", inv.Sinks)
	}
}

func TestTake_StrangersWordsInUnreadEnd(t *testing.T) {
	var b strings.Builder
	for i := range 200 {
		b.WriteString("class C { @Made" + strings.Repeat("x", i) + "() m() {} }\n")
	}
	inv := take(t, factsOf(t, map[string]string{"a.ts": b.String()}))
	if len(inv.Unread) > maxNamedForms+1 || inv.Unread["@other"] == 0 {
		t.Errorf("%d names", len(inv.Unread))
	}
}

// What only looks like an entry costs a review, and is none.
func TestTake_NoEntries(t *testing.T) {
	inv := take(t, factsOf(t, map[string]string{
		"go.mod": "module ex.com/m\n",
		"a.go":   "package m\n\nimport \"net/http\"\n\ntype helper struct{}\n\nfunc writeErr(w http.ResponseWriter, r *http.Request) {}\n\nfunc (helper) send(w http.ResponseWriter, r *http.Request) {}\n\nfunc other(w http.ResponseWriter, r *http.Request, n int) {\n\twriteErr(w, r)\n\thelper{}.send(w, r)\n}\n",
		"b.go":   "package m\n\nimport (\n\t\"github.com/gin-gonic/gin\"\n\t\"gorm.io/gorm\"\n)\n\nvar db *gorm.DB\n\nfunc read(c *gin.Context, n int) { c.Query(\"c\") }\n",
		"a.tsx":  "api.get('/users', (res) => res.data)\nhttp.get('/x', (res) => {})\nconst routes = { home: HomePage }\nfunction HomePage() {}\n",
	}))
	if len(inv.Entries) != 0 || slices.ContainsFunc(inv.Sinks, func(s Sink) bool { return s.Kind == "db" }) {
		t.Errorf("%v, sinks %v", entryLines(inv), inv.Sinks)
	}
}
