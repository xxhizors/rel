package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	"rel/contracts/gen/go/rel/gateway/v1/gatewayv1connect"
	"rel/gateway/service"
)

// recordingScreens returns a fixed screen and remembers what it was asked.
type recordingScreens struct {
	client service.Client
	name   string
	params map[string]string
}

func (r *recordingScreens) GetScreen(_ context.Context, client service.Client, name string, params map[string]string) (*pb.Screen, error) {
	r.client, r.name, r.params = client, name, params
	if name == "missing" {
		return nil, connect.NewError(connect.CodeNotFound, nil)
	}
	return &pb.Screen{Name: name}, nil
}

type recordingQuestions struct{ got *pb.RecordQuestionRequest }

func (r *recordingQuestions) RecordQuestion(_ context.Context, req *pb.RecordQuestionRequest) error {
	r.got = req
	return nil
}

func newServer(t *testing.T) (*httptest.Server, *recordingScreens) {
	t.Helper()
	screens := &recordingScreens{}
	srv := httptest.NewServer(NewHTTPHandler(NewReaderHandler(screens, &recordingQuestions{}), []string{"http://localhost:3000"}))
	t.Cleanup(srv.Close)
	return srv, screens
}

func TestGetScreenOverConnect(t *testing.T) {
	srv, screens := newServer(t)
	client := gatewayv1connect.NewReaderServiceClient(srv.Client(), srv.URL)

	req := connect.NewRequest(&pb.GetScreenRequest{Name: "deck", Params: map[string]string{"deck_id": "d1"}})
	req.Header().Set(service.ClientHeader, "catalogue=2; app=web@0.1.0")
	res, err := client.GetScreen(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetScreen().GetName() != "deck" || screens.params["deck_id"] != "d1" {
		t.Fatalf("screen %v, params %v", res.Msg.GetScreen(), screens.params)
	}
	if screens.client.Catalogue != 2 || screens.client.App != "web@0.1.0" {
		t.Fatalf("client = %+v", screens.client)
	}

	_, err = client.GetScreen(context.Background(), connect.NewRequest(&pb.GetScreenRequest{Name: "missing"}))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("code = %v", connect.CodeOf(err))
	}
}

func TestCORS(t *testing.T) {
	srv, _ := newServer(t)
	preflight := func(origin string) *http.Response {
		req, _ := http.NewRequest(http.MethodOptions, srv.URL+gatewayv1connect.ReaderServiceGetScreenProcedure, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", "POST")
		req.Header.Set("Access-Control-Request-Headers", "content-type, x-rel-client")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res
	}
	ok := preflight("http://localhost:3000")
	if ok.StatusCode != http.StatusNoContent || ok.Header.Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatalf("allowed origin: %d %v", ok.StatusCode, ok.Header)
	}
	if other := preflight("https://evil.example"); other.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("other origins get no CORS headers: %v", other.Header)
	}
}
