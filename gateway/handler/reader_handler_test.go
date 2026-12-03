package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	"rel/contracts/gen/go/rel/gateway/v1/gatewayv1connect"
	lpb "rel/contracts/gen/go/rel/learning/v1"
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

// recordingLearning is Learning as the gateway sees it: it remembers the
// learner each call carried.
type recordingLearning struct {
	service.BaseLearning
	learner string
	got     *lpb.RecordProgressRequest
}

func (r *recordingLearning) RecordProgress(ctx context.Context, in *lpb.RecordProgressRequest, _ ...grpc.CallOption) (*lpb.RecordProgressResponse, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	if v := md.Get("x-learner-id"); len(v) > 0 {
		r.learner = v[0]
	}
	r.got = in
	return &lpb.RecordProgressResponse{}, nil
}

var learning = &recordingLearning{}

func newServer(t *testing.T) (*httptest.Server, *recordingScreens) {
	t.Helper()
	screens := &recordingScreens{}
	srv := httptest.NewServer(NewHTTPHandler(NewReaderHandler(screens, &recordingQuestions{}, service.NewProgressService(learning)), []string{"http://localhost:3000"}))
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

func TestRecordProgressCarriesTheReader(t *testing.T) {
	srv, _ := newServer(t)
	client := gatewayv1connect.NewReaderServiceClient(srv.Client(), srv.URL)
	msg := &pb.RecordProgressRequest{DeckId: "d1", DeckVersion: 2, CardIds: []string{"c1", "c2"}, CardId: "c2", SecondsOnCard: 12}

	req := connect.NewRequest(msg)
	req.Header().Set(service.LearnerHeader, "0b8f6c1e-5a2d-4f7b-9c3e-2d1a6b8e4f90")
	if _, err := client.RecordProgress(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if learning.learner != "0b8f6c1e-5a2d-4f7b-9c3e-2d1a6b8e4f90" || learning.got.GetCardId() != "c2" || learning.got.GetSecondsOnCard() != 12 {
		t.Fatalf("learning got %q %+v", learning.learner, learning.got)
	}

	for name, header := range map[string]string{"no reader": "", "not an id": "../../x"} {
		req := connect.NewRequest(msg)
		req.Header().Set(service.LearnerHeader, header)
		if _, err := client.RecordProgress(context.Background(), req); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: %v", name, err)
		}
	}
}
