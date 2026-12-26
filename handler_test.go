package vrpc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vedadiyan/protolizer"
	"github.com/vedadiyan/protolizer/benchmarks/staticcodec"
	"github.com/vedadiyan/vapor"
	"github.com/vedadiyan/vedio"
)

type (
	fakeRequest struct {
		vapor.Request
		headers vapor.KeyValue
		params  vapor.ParamStore
		content io.Reader
	}

	fakeServer struct {
		vapor.Server
		handlers map[vapor.Pattern]vapor.Handler
		err      error
	}

	tenantKey struct{}

	failingReader struct {
		err error
	}

	userRequest struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}

	userResponse struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}

	domainRequest struct {
		ID   int
		Name string
	}

	domainUser struct {
		ID     int
		Name   string
		Secret string
	}
)

func (r fakeRequest) Content() io.ReadCloser { return io.NopCloser(r.content) }
func (r fakeRequest) Context() context.Context {
	return context.WithValue(context.Background(), tenantKey{}, "acme")
}
func (r fakeRequest) Headers() vapor.KeyValue  { return r.headers }
func (r fakeRequest) Params() vapor.ParamStore { return r.params }
func (r fakeRequest) ID() string               { return "1" }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func (srv *fakeServer) HandleFunc(pattern vapor.Pattern, fn func(vapor.Request) vapor.Response) error {
	srv.handlers[pattern] = fn
	return srv.err
}

func TestMain(m *testing.M) {
	vedio.AllowDuplicateRegistration = true
	os.Exit(m.Run())
}

func registerService[T any](t *testing.T, name string, service T) {
	t.Helper()
	if err := vedio.RegisterAnnonymous[T](vedio.WithName(name), vedio.WithGenerator(func() (T, error) {
		return service, nil
	})); err != nil {
		t.Fatal(err)
	}
}

func bind(t *testing.T) map[vapor.Pattern]vapor.Handler {
	t.Helper()
	srv := &fakeServer{handlers: make(map[vapor.Pattern]vapor.Handler)}
	if err := Bind(srv); err != nil {
		t.Fatal(err)
	}
	return srv.handlers
}

func call(fn vapor.Handler, contentType string, accept string, content string) vapor.Response {
	return fn(fakeRequest{
		headers: vapor.KeyValue{"content-type": {contentType}, "accept": {accept}},
		content: strings.NewReader(content),
	})
}

func TestRegisterHandlerMapsTypes(t *testing.T) {
	registerService(t, "mapped", func(ctx context.Context, in *domainRequest) (*domainUser, error) {
		if ctx.Value(tenantKey{}) != "acme" {
			t.Error("context was not passed to the service")
		}
		return &domainUser{ID: in.ID + 1, Name: strings.ToUpper(in.Name), Secret: "secret"}, nil
	})
	if err := RegisterHandler[userRequest, userResponse]("mapped", "POST /mapped", WithSuccessCode(201)); err != nil {
		t.Fatal(err)
	}

	res := call(bind(t)["POST /mapped"], "application/json", "application/json", `{"id":1,"name":"ann"}`)
	if res.Status() != 201 || string(res.Content()) != `{"id":2,"name":"ANN"}` {
		t.Fatalf("status = %d, content = %s", res.Status(), res.Content())
	}
	if got := res.Headers().Get(HeaderContentType); got != MimeTypeApplicationJson {
		t.Fatalf("content-type = %q", got)
	}
}

func TestRegisterHandlerPointerTypes(t *testing.T) {
	registerService(t, "pointers", func(in userRequest) (userResponse, error) { return userResponse(in), nil })
	if err := RegisterHandler[*userRequest, **userResponse]("pointers", "/pointers"); err != nil {
		t.Fatal(err)
	}
	if res := call(bind(t)["/pointers"], "", "", `{"id":5}`); string(res.Content()) != `{"id":5,"name":""}` {
		t.Fatalf("content = %s", res.Content())
	}
}

func TestSeveralMethodsOfOneService(t *testing.T) {
	registerService(t, "methods", func(in userRequest) (userResponse, error) { return userResponse(in), nil })
	for _, method := range []string{"", "GET", "PUT"} {
		pattern := vapor.Pattern(strings.TrimSpace(method + " /methods"))
		if err := RegisterHandler[userRequest, userResponse]("methods", pattern, WithMethod(method)); err != nil {
			t.Fatal(err)
		}
	}
	vedio.AllowDuplicateRegistration = false
	err := RegisterHandler[userRequest, userResponse]("methods", "/other", WithMethod("get"))
	vedio.AllowDuplicateRegistration = true
	if !errors.Is(err, vedio.ErrDuplicateType) {
		t.Fatalf("error = %v", err)
	}
	handlers := bind(t)
	for _, pattern := range []vapor.Pattern{"/methods", "GET /methods", "PUT /methods"} {
		if handlers[pattern] == nil {
			t.Errorf("%s is missing", pattern)
		}
	}
	if handlers["/other"] != nil {
		t.Error("rejected handler was registered")
	}
}

func TestParams(t *testing.T) {
	type request struct {
		Key     string `json:"id"`
		ID      string
		Count   int8
		Size    uint8
		Ratio   *float32
		Enabled bool
		Tags    []string
		hidden  string
	}
	registerService(t, "params", func(in request) (request, error) {
		if in.hidden != "" {
			t.Error("unexported field was set")
		}
		return in, nil
	})
	if err := RegisterHandler[request, request]("params", "/params"); err != nil {
		t.Fatal(err)
	}
	fn := bind(t)["/params"]

	res := fn(fakeRequest{
		params:  vapor.ParamStore{"id": "7", "count": "-3", "size": "4", "ratio": "0.5", "enabled": "true", "hidden": "x", "unknown": "x"},
		content: strings.NewReader(`{"id":"from body","Tags":["a"]}`),
	})
	if want := `{"id":"7","ID":"","Count":-3,"Size":4,"Ratio":0.5,"Enabled":true,"Tags":["a"]}`; string(res.Content()) != want {
		t.Fatalf("content = %s, want %s", res.Content(), want)
	}

	for name, value := range map[string]string{"count": "300", "size": "-1", "ratio": "x", "enabled": "x", "tags": "x"} {
		res := fn(fakeRequest{params: vapor.ParamStore{name: value}, content: strings.NewReader("")})
		if res.Status() != 400 || !strings.Contains(string(res.Content()), name) {
			t.Errorf("%s = %q: status = %d, content = %s", name, value, res.Status(), res.Content())
		}
	}
}

func TestErrors(t *testing.T) {
	registerService(t, "errors", func(in userRequest) (*userResponse, error) {
		switch in.Name {
		case "missing":
			return nil, fmt.Errorf("select from users: %w", NewError("not_found", "no such user"))
		case "unmapped":
			return nil, NewError("other", "secret detail")
		case "internal":
			return nil, errors.New("password=secret")
		case "slow":
			return nil, fmt.Errorf("query: %w", context.DeadlineExceeded)
		case "nil":
			return nil, nil
		}
		return &userResponse{}, nil
	})
	if err := RegisterHandler[userRequest, userResponse]("errors", "/errors", WithErrorCode("not_found", 404)); err != nil {
		t.Fatal(err)
	}
	fn := bind(t)["/errors"]

	tests := []struct {
		name        string
		contentType string
		accept      string
		content     string
		status      int
		want        string
	}{
		{"mapped", "application/json", "", `{"name":"missing"}`, 404, "no such user"},
		{"unmapped", "application/json", "", `{"name":"unmapped"}`, 500, "internal error"},
		{"internal", "application/json", "", `{"name":"internal"}`, 500, "internal error"},
		{"deadline", "application/json", "", `{"name":"slow"}`, 504, "deadline exceeded"},
		{"nil result", "application/json", "", `{"name":"nil"}`, 204, ""},
		{"empty body", "", "", "", 200, ""},
		{"invalid body", "application/json", "", `{`, 400, "cannot decode request"},
		{"unsupported type", "application/xml", "", `<a/>`, 415, "unsupported"},
		{"no protobuf support", "application/protobuf", "", "a", 415, "incompatible"},
		{"not acceptable", "application/json", "image/png", `{}`, 406, "accepted"},
		{"protobuf not acceptable", "application/json", "application/protobuf", `{}`, 406, "incompatible"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := call(fn, tt.contentType, tt.accept, tt.content)
			if res.Status() != tt.status || !strings.Contains(string(res.Content()), tt.want) {
				t.Fatalf("status = %d, content = %q", res.Status(), res.Content())
			}
			if strings.Contains(string(res.Content()), "secret") || strings.Contains(string(res.Content()), "select") {
				t.Fatalf("content leaks details: %q", res.Content())
			}
		})
	}

	for err, want := range map[error]int{&http.MaxBytesError{Limit: 1}: 413, errors.New("reset"): 400} {
		if res := fn(fakeRequest{content: failingReader{err: err}}); res.Status() != want {
			t.Errorf("%v: status = %d, want %d", err, res.Status(), want)
		}
	}
}

func TestErrorPatternWithoutMessage(t *testing.T) {
	type wrapped struct {
		error
		ErrorPattern
	}
	res := ToError(map[string]int{"conflict": 409}, wrapped{errors.New("already exists"), &patternError{pattern: "conflict"}})
	if res.Status() != 409 || string(res.Content()) != "already exists" {
		t.Fatalf("status = %d, content = %q", res.Status(), res.Content())
	}
}

func TestProtobuf(t *testing.T) {
	registerService(t, "protobuf", func(in *staticcodec.SimplePerson) (*staticcodec.SimplePerson, error) {
		in.Age++
		return in, nil
	})
	if err := RegisterHandler[staticcodec.SimplePerson, staticcodec.SimplePerson]("protobuf", "/protobuf"); err != nil {
		t.Fatal(err)
	}
	fn := bind(t)["/protobuf"]
	in, err := protolizer.StaticCodec().Marshal(&staticcodec.SimplePerson{Name: "ann", Age: 41})
	if err != nil {
		t.Fatal(err)
	}

	for _, contentType := range []string{"application/protobuf", "application/x-protobuf", "application/grpc"} {
		res := call(fn, contentType, "", string(in))
		out := &staticcodec.SimplePerson{}
		if err := protolizer.StaticCodec().Unmarshal(res.Content(), out); err != nil {
			t.Fatal(err)
		}
		if out.Name != "ann" || out.Age != 42 || res.Headers().Get(HeaderContentType) != contentType {
			t.Fatalf("%s: out = %+v, headers = %v", contentType, out, res.Headers())
		}
	}
	if res := call(fn, "application/protobuf", "", "\xff"); res.Status() != 400 {
		t.Fatalf("status = %d", res.Status())
	}
	if res := call(fn, "application/protobuf", "", string(in)+"\x98\x06\x01"); res.Status() == 500 {
		t.Fatalf("unknown field: status = %d", res.Status())
	}
}

func TestStreamingIsRejected(t *testing.T) {
	for _, opt := range []HandlerOption{WithClientStreaming(), WithServerStreaming()} {
		if err := RegisterHandler[userRequest, userResponse]("streaming", "/streaming", opt); !errors.Is(err, ErrStreamingUnsupported) {
			t.Fatalf("error = %v", err)
		}
	}
}

func TestBindErrors(t *testing.T) {
	registerService(t, "bind", func(in userRequest) (userResponse, error) { return userResponse(in), nil })
	if err := RegisterHandler[userRequest, userResponse]("bind", "/bind"); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("failure")
	srv := &fakeServer{handlers: make(map[vapor.Pattern]vapor.Handler), err: failure}
	if err := Bind(srv); !errors.Is(err, failure) || !strings.Contains(err.Error(), `"bind"`) {
		t.Fatalf("Bind() = %v", err)
	}

	defer func() {
		if recover() == nil {
			t.Fatal("InitServer() did not panic")
		}
	}()
	InitServer(srv)
}

func TestInitServer(t *testing.T) {
	handlers.Store("invalid", "value")
	defer handlers.Delete("invalid")
	InitServer(&fakeServer{handlers: make(map[vapor.Pattern]vapor.Handler)})
}

func TestHandlerResolutionFailure(t *testing.T) {
	registerService(t, "resolution", func(in userRequest) (userResponse, error) { return userResponse(in), nil })
	if err := RegisterHandler[userRequest, userResponse]("resolution", "/resolution"); err != nil {
		t.Fatal(err)
	}
	fn := bind(t)["/resolution"]

	if err := vedio.Register[HandlerFunc](vedio.WithName("resolution"), vedio.WithGenerator(func() (HandlerFunc, error) {
		return nil, errors.New("secret")
	})); err != nil {
		t.Fatal(err)
	}
	if res := call(fn, "", "", ""); res.Status() != 500 || string(res.Content()) != "internal error" {
		t.Fatalf("status = %d, content = %q", res.Status(), res.Content())
	}
}

func TestConcurrentRequests(t *testing.T) {
	registerService(t, "concurrent", func(in *domainRequest) (*domainUser, error) {
		time.Sleep(time.Microsecond)
		return &domainUser{ID: in.ID, Name: in.Name}, nil
	})
	if err := RegisterHandler[userRequest, userResponse]("concurrent", "/concurrent"); err != nil {
		t.Fatal(err)
	}
	fn := bind(t)["/concurrent"]

	wg := &sync.WaitGroup{}
	for i := range 200 {
		wg.Go(func() {
			want := fmt.Sprintf(`{"id":%d,"name":"user %d"}`, i, i)
			if res := call(fn, "application/json", "", want); string(res.Content()) != want {
				t.Errorf("content = %s, want %s", res.Content(), want)
			}
		})
	}
	wg.Wait()
}
