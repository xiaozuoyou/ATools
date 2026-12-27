package updates

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/egoist/mygo"
)

type transport func(*http.Request) (*http.Response, error)

func (send transport) RoundTrip(req *http.Request) (*http.Response, error) { return send(req) }

func TestReleaseFeed(t *testing.T) {
	if os.Getenv("ATOOLS_TEST_FEED") == "" {
		t.Skip("requires make test app fixture")
	}
	if !mygo.Updater.Enabled() {
		t.Fatal("fixture cannot check updates")
	}
	mygo.App.SetVersion("26.1227.9")
	defer mygo.Updater.SetHTTPClient(nil)
	for _, tc := range []struct {
		channel, remote, want string
		missingSignature      bool
	}{
		{"beta", "26.1227.10", "26.1227.10", false},
		{"stable", "26.1227.9", "", false},
		{"stable", "26.1226.10", "", false},
		{"stable", "27.0101.1", "27.0101.1", false},
		{"beta", "26.1228.1", "", true},
	} {
		t.Run(tc.channel+tc.remote, func(t *testing.T) {
			configureChannel(tc.channel)
			manifestURL := "https://github.com/xiaozuoyou/ATools/releases/latest/download/update-darwin-arm64.json"
			if tc.channel == "beta" {
				manifestURL = "https://github.com/xiaozuoyou/ATools/releases/download/v" + tc.remote + "/update-darwin-arm64.json"
			}
			mygo.Updater.SetHTTPClient(&http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				response := httptest.NewRecorder()
				switch {
				case req.URL.Host == "api.github.com" && tc.channel == "beta":
					fmt.Fprintf(response, "[{\"tag_name\":\"v%s\",\"prerelease\":true},{\"tag_name\":\"v26.1227.1\"}]", tc.remote)
				case req.URL.String() == manifestURL:
					signature := "fixture"
					if tc.missingSignature {
						signature = ""
					}
					fmt.Fprintf(response, "{\"version\":%q,\"url\":\"https://example.org/archive\",\"signature2\":%q}", tc.remote, signature)
				default:
					t.Errorf("unexpected URL %s", req.URL)
					response.WriteHeader(404)
				}
				return response.Result(), nil
			})})
			update, err := mygo.Updater.Check(t.Context())
			if (err != nil) != tc.missingSignature {
				t.Fatalf("check: %v", err)
			}
			if err != nil && errorDetail(err) == "" {
				t.Fatal("missing error detail")
			}
			if update == nil && tc.want != "" || update != nil && update.Version != tc.want {
				t.Fatalf("update=%v want %q", update, tc.want)
			}
		})
	}
}
