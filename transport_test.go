package vrpc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	ws "github.com/gorilla/websocket"
	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/vedadiyan/protolizer/benchmarks/staticcodec"
	"github.com/vedadiyan/vapor"
	vaporgrpc "github.com/vedadiyan/vapor/grpc"
	vaporhttp "github.com/vedadiyan/vapor/http"
	vapornats "github.com/vedadiyan/vapor/nats"
	vaporws "github.com/vedadiyan/vapor/websocket"
	"github.com/vedadiyan/vedio"
	"github.com/vedadiyan/vrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type rawCodec struct{}

func (rawCodec) Marshal(v any) ([]byte, error)      { return *v.(*[]byte), nil }
func (rawCodec) Unmarshal(data []byte, v any) error { *v.(*[]byte) = bytes.Clone(data); return nil }
func (rawCodec) Name() string                       { return "proto" }

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func TestTransports(t *testing.T) {
	type service = func(context.Context, *staticcodec.SimplePerson) (*staticcodec.SimplePerson, error)
	if err := vedio.RegisterAnnonymous[service](vedio.WithName("birthday"), vedio.WithGenerator(func() (service, error) {
		return func(ctx context.Context, in *staticcodec.SimplePerson) (*staticcodec.SimplePerson, error) {
			in.Age++
			return in, ctx.Err()
		}, nil
	})); err != nil {
		t.Fatal(err)
	}
	if err := vrpc.RegisterHandler[staticcodec.SimplePerson, staticcodec.SimplePerson]("birthday", "/people/birthday"); err != nil {
		t.Fatal(err)
	}

	ns, err := natsserver.NewServer(&natsserver.Options{Host: "127.0.0.1", Port: -1, NoLog: true, NoSigs: true})
	if err != nil {
		t.Fatal(err)
	}
	go ns.Start()
	t.Cleanup(ns.Shutdown)
	if !ns.ReadyForConnections(5 * time.Second) {
		t.Fatal("NATS server did not become ready")
	}
	httpAddr, grpcAddr, wsAddr := freeAddr(t), freeAddr(t), freeAddr(t)
	want := `{"name":"ann","age":42,"id":0}`

	tests := []struct {
		name   string
		server vapor.Server
		addr   string
		call   func() (string, error)
	}{
		{"http", vaporhttp.New(), httpAddr, func() (string, error) {
			res, err := http.Post("http://"+httpAddr+"/people/birthday", "application/json", strings.NewReader(`{"name":"ann","age":41}`))
			if err != nil {
				return "", err
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if got := res.Header.Get("Content-Type"); got != "application/json" {
				return "", fmt.Errorf("content-type = %q", got)
			}
			return string(body), err
		}},
		{"nats", vapornats.New(), ns.ClientURL(), func() (string, error) {
			client, err := nats.Connect(ns.ClientURL())
			if err != nil {
				return "", err
			}
			defer client.Close()
			msg, err := client.Request("people.birthday", []byte(`{"name":"ann","age":41}`), 2*time.Second)
			if err != nil {
				return "", err
			}
			return string(msg.Data), nil
		}},
		{"websocket", vaporws.New(), wsAddr, func() (string, error) {
			client, _, err := ws.DefaultDialer.Dial("ws://"+wsAddr, nil)
			if err != nil {
				return "", err
			}
			defer client.Close()
			if err := client.WriteJSON(vaporws.Request{Subject: "/people/birthday", Content: []byte(`{"name":"ann","age":41}`)}); err != nil {
				return "", err
			}
			res := vaporws.Response{}
			if err := client.ReadJSON(&res); err != nil {
				return "", err
			}
			return string(res.Content), nil
		}},
		{"grpc", vaporgrpc.New(), grpcAddr, func() (string, error) {
			client, err := grpc.NewClient(grpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				return "", err
			}
			defer client.Close()
			in, err := vrpc.Encode(vrpc.MimeTypeApplicationProtobuf, &staticcodec.SimplePerson{Name: "ann", Age: 41})
			if err != nil {
				return "", err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			out := []byte{}
			if err := client.Invoke(ctx, "/people/birthday", &in, &out, grpc.ForceCodec(rawCodec{})); err != nil {
				return "", err
			}
			person := &staticcodec.SimplePerson{}
			if err := vrpc.Decode(vrpc.MimeTypeApplicationProtobuf, out, person); err != nil {
				return "", err
			}
			content, err := json.Marshal(person)
			return string(content), err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := vrpc.Bind(tt.server); err != nil && tt.name != "grpc" {
				t.Logf("some handlers of other tests are not supported: %v", err)
			}
			if err := tt.server.Listen(tt.addr); err != nil {
				t.Fatal(err)
			}
			defer tt.server.Shutdown()
			got, err := tt.call()
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
		})
	}
}

func Example() {
	type GetUserRequest struct {
		ID int `json:"id"`
	}
	type User struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	type GetUser = func(context.Context, GetUserRequest) (*User, error)

	if err := vedio.RegisterAnnonymous[GetUser](vedio.WithName("get-user"), vedio.WithGenerator(func() (GetUser, error) {
		return func(_ context.Context, in GetUserRequest) (*User, error) {
			if in.ID != 42 {
				return nil, vrpc.NewError("not_found", "no such user")
			}
			return &User{ID: in.ID, Name: "Ann"}, nil
		}, nil
	})); err != nil {
		log.Fatal(err)
	}

	if err := vrpc.RegisterHandler[GetUserRequest, User](
		"get-user",
		"POST /users/get",
		vrpc.WithErrorCode("not_found", 404),
	); err != nil {
		log.Fatal(err)
	}

	server := vaporhttp.New()
	if err := vrpc.Bind(server); err != nil {
		log.Fatal(err)
	}
	if err := server.Listen("127.0.0.1:18091"); err != nil {
		log.Fatal(err)
	}
	defer server.Shutdown()

	for _, id := range []int{42, 7} {
		res, err := http.Post("http://127.0.0.1:18091/users/get", "application/json", strings.NewReader(fmt.Sprintf(`{"id":%d}`, id)))
		if err != nil {
			log.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		fmt.Println(res.StatusCode, string(body))
	}

	// Output:
	// 200 {"id":42,"name":"Ann"}
	// 404 no such user
}
