package secreview

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// What nothing here has rules for must not look as if it were not there. A
// project may take its requests through a library of its own making: the
// dangerous places no entry leads to say so, and the libraries known to take
// something in are told by name where no entry was found beside them.

type framework struct {
	name string
	from *regexp.Regexp
}

var goFrameworks = frameworks(`chi=github.com/go-chi/chi gin=github.com/gin-gonic/gin echo=github.com/labstack/echo fiber=github.com/gofiber/fiber gorilla=github.com/gorilla/(mux|rpc|websocket)
	httprouter=github.com/julienschmidt/httprouter fasthttp=github.com/valyala/fasthttp hertz=github.com/cloudwego/hertz beego=github.com/beego/beego iris=github.com/kataras/iris
	go-restful=github.com/emicklei/go-restful huma=github.com/danielgtaylor/huma go-zero=github.com/zeromicro/go-zero kratos=github.com/go-kratos/kratos buffalo=github.com/gobuffalo/buffalo
	grpc=google.golang.org/grpc connect=connectrpc.com/connect twirp=github.com/twitchtv/twirp lambda=github.com/aws/aws-lambda-go functions=github.com/GoogleCloudPlatform/functions-framework-go
	gqlgen=github.com/99designs/gqlgen graphql-go=github.com/(graphql-go|graph-gophers) nats=github.com/nats-io amqp=github.com/(streadway|rabbitmq)/amqp kafka=github.com/(segmentio/kafka-go|IBM/sarama|Shopify/sarama|confluentinc/confluent-kafka-go)
	asynq=github.com/hibiken/asynq temporal=go.temporal.io/sdk mqtt=github.com/eclipse/paho.mqtt.golang websocket=(github.com/coder|nhooyr.io)/websocket`)

var webFrameworks = frameworks(`express=express fastify=fastify koa=(koa|@koa/router|koa-router) hono=hono nestjs=@nestjs/(common|core|microservices|websockets|graphql) hapi=@hapi/hapi restify=restify polka=polka h3=(h3|nitropack)
	elysia=elysia trpc=@trpc/server graphql=(@apollo/server|apollo-server[\w-]*|graphql-yoga|type-graphql|@graphql-tools/schema|mercurius) remix=(@remix-run/(node|server-runtime|cloudflare)|@react-router/node)
	sveltekit=@sveltejs/kit next=next/server socket.io=socket.io ws=ws grpc=@grpc/grpc-js lambda=(aws-lambda|@middy/core) functions=(@azure/functions|firebase-functions|@google-cloud/functions-framework)
	kafka=kafkajs amqp=amqplib bullmq=(bull|bullmq) routing-controllers=routing-controllers tsoa=tsoa feathers=@feathersjs/feathers adonis=@adonisjs/core loopback=@loopback/rest moleculer=moleculer`)

func frameworks(list string) (out []framework) {
	for _, f := range strings.Fields(list) {
		name, from, _ := strings.Cut(f, "=")
		out = append(out, framework{name, regexp.MustCompile(`^` + from + `(/|$)`)})
	}
	return out
}

// noteFramework keeps that a file imports a library that takes something in.
func (c *collector) noteFramework(list []framework, file, from string) {
	if len(from) > 200 {
		return
	}
	for _, f := range list {
		if tick(); f.from.MatchString(from) && !slices.Contains(c.frameworks[file], f.name) {
			c.frameworks[file] = append(c.frameworks[file], f.name)
		}
	}
}

// untold adds what no entry leads to: the dangerous places to Loose, one for a
// function, and the libraries to Unread. How far away an entry is does not
// matter here.
func (c *collector) untold() error {
	var starts []piece
	files := map[string]bool{}
	for _, e := range c.entries {
		starts = append(append(starts, e.handler...), e.through...)
		files[e.At.File] = true
	}
	steps, _, err := c.index.reach(c.ctx, outermost(starts), reached{steps: 1 << 30})
	if err != nil {
		return err
	}
	seen := lineSet{}
	for _, s := range steps {
		seen.add(s.piece)
		files[s.file] = true
	}
	seen.sort()
	had := map[bodyKey]bool{}
	for _, s := range c.inv.Sinks {
		tick()
		switch s.Kind {
		case "run", "write", "delete", "db", "model":
		default:
			continue
		}
		if key := (bodyKey{s.Func, s.At.File}); !seen.has(s.At) && (s.Func == "" || !had[key]) {
			had[key] = true
			c.inv.Loose = append(c.inv.Loose, s.At)
		}
	}
	for file, names := range c.frameworks {
		if files[file] {
			continue
		}
		for _, name := range names {
			c.inv.Unread[name]++
		}
	}
	return nil
}

func sortSinks(sinks []Sink) []Sink {
	slices.SortStableFunc(sinks, func(a, b Sink) int {
		return cmp.Or(comparePlaces(a.At, b.At), strings.Compare(a.Kind, b.Kind))
	})
	return slices.Compact(sinks)
}
