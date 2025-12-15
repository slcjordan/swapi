package swapi

//go:generate mockgen -destination=mocks/mock_roundtripper.go -package=mocks net/http RoundTripper
import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/slcjordan/swapi/models"
)

//go:generate mockgen -destination=mocks/mock_filmlistdecoder.go -package=mocks . FilmListDecoder
type FilmListDecoder interface {
	DecodeFilmList(io.Reader) ([]models.Film, error)
}

//go:generate mockgen -destination=mocks/mock_retrypolicy.go -package=mocks . RetryPolicy
type RetryPolicy interface {
	IsRecoverable(err error) bool
	NextDelay(start time.Time, numRetries int) time.Duration
}

type Client struct {
	HTTPClient      *http.Client
	FilmListDecoder FilmListDecoder
	BaseURL         *url.URL
	RetryPolicy     RetryPolicy
}

func (c *Client) withRetry(ctx context.Context, method string, path string, body io.Reader) (*http.Response, error) {
	dest := c.BaseURL.JoinPath(path)
	var resp *http.Response
	var err error
	start := time.Now()

	for i := 0; c.RetryPolicy.IsRecoverable(err); i++ {
		delay := c.RetryPolicy.NextDelay(start, i)
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return nil, context.Cause(ctx)
			}
		}
		var req *http.Request
		req, err = http.NewRequestWithContext(ctx, method, dest.String(), body)
		if err != nil {
			return nil, err
		}
		resp, err = c.HTTPClient.Do(req)
		if err == nil {
			break
		}
	}
	return resp, err
}

func (c *Client) FilmList(ctx context.Context) ([]models.Film, error) {
	resp, err := c.withRetry(ctx, http.MethodGet, "./films", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return c.FilmListDecoder.DecodeFilmList(resp.Body)
}
