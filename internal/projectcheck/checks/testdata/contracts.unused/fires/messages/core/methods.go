package core

type method func(params []byte) (any, error)

const methodStart = "session.start"

var methods = map[string]method{
	methodStart:     func(params []byte) (any, error) { return nil, nil },
	"session.close": func(params []byte) (any, error) { return nil, nil },
}
